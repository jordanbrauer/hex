package provider

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/auth"
	authprovider "github.com/jordanbrauer/hex/auth/provider"
	"github.com/jordanbrauer/hex/cache"
	configpkg "github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/cron"
	"github.com/jordanbrauer/hex/disk"
	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/mcp"
	"github.com/jordanbrauer/hex/model"
	modelmcp "github.com/jordanbrauer/hex/model/mcp"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/queue/jobs"
	"github.com/jordanbrauer/hex/ratelimit"
	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/web/csrf"
	webratelimit "github.com/jordanbrauer/hex/web/ratelimit"

	"github.com/jordanbrauer/hex/examples/parity/domain/user"
	"github.com/jordanbrauer/hex/examples/parity/domain/work"
	parityweb "github.com/jordanbrauer/hex/examples/parity/web"
)

// Routes wires the fixture's hand-written Echo routes, middleware, views,
// static assets, scheduler job, and model MCP projection.
type Routes struct {
	provider.Base

	kernel  provider.Application
	limiter *webratelimit.Middleware
}

// Register mounts static assets and the hand-written routes.
func (r *Routes) Register(app provider.Application) error {
	r.kernel = app

	store, err := container.Make[*configpkg.Store](app, "config")
	if err != nil {
		return fmt.Errorf("parity: resolve config: %w", err)
	}

	server, err := container.Make[*web.Server](app, "http")
	if err != nil {
		return fmt.Errorf("parity: resolve web server: %w", err)
	}

	public, err := fs.Sub(parityweb.Files, "public")
	if err != nil {
		return err
	}

	if err := server.Static(web.StaticOptions{FS: public, Prefix: "/static/"}); err != nil {
		return fmt.Errorf("parity: mount static: %w", err)
	}

	rps := store.Int("app.rate_limit_rps")
	if rps <= 0 {
		rps = 10
	}

	burst := store.Int("app.rate_limit_burst")
	if burst <= 0 {
		burst = rps
	}

	lm, err := webratelimit.New(webratelimit.Options{
		Limiter: ratelimit.NewKeyed(float64(rps), burst, 1024),
	})
	if err != nil {
		return err
	}

	r.limiter = lm

	e := server.Echo()
	e.GET("/", r.home)
	e.GET("/login", r.loginPage)
	e.POST("/login", r.login)
	e.POST("/logout", r.logout)
	e.GET("/me", r.me)
	e.GET("/api/greeting", r.greeting, r.limiter.Handler())
	e.GET("/api/stats", r.stats)
	e.POST("/api/projects/:id/report", r.report)
	e.POST("/api/uploads", r.upload)
	e.GET("/api/uploads/:name", r.download)

	return nil
}

// Boot installs auth/session/CSRF middleware, the heartbeat cron job, and the
// model MCP projection.
func (r *Routes) Boot(ctx context.Context, app provider.Application) error {
	server, err := container.Make[*web.Server](app, "http")
	if err != nil {
		return err
	}

	services, err := container.Make[*authprovider.Services[user.User]](app, "auth")
	if err != nil {
		return err
	}

	authorizer, err := container.Make[*auth.Authorizer](app, AuthorizerBinding)
	if err != nil {
		return err
	}

	protector, err := csrf.New(csrf.Options{
		Exempt: func(c *echo.Context) bool {
			return strings.HasPrefix(c.Request().URL.Path, "/mcp")
		},
	})
	if err != nil {
		return err
	}

	admin := auth.NewPrincipal("system", auth.KindSystem, []string{"admin"}, nil)

	ctxMiddleware := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			reqCtx := c.Request().Context()

			if strings.HasPrefix(c.Request().URL.Path, "/mcp") {
				reqCtx = auth.WithPrincipal(reqCtx, admin)
			}

			reqCtx = auth.WithAuthorizer(reqCtx, authorizer)
			c.SetRequest(c.Request().WithContext(reqCtx))

			return next(c)
		}
	}

	e := server.Echo()
	e.Use(services.SessionMiddleware.Handler(), services.Optional(), ctxMiddleware, protector.Handler())

	// Mount the model MCP tools.
	catalog, err := container.Make[*model.Catalog](app, "models")
	if err != nil {
		return err
	}

	dispatcher, err := container.Make[*model.Dispatcher](app, DispatcherBinding)
	if err != nil {
		return err
	}

	mcpServer, err := container.Make[*mcp.Server](app, "mcp")
	if err != nil {
		return err
	}

	adapter, err := modelmcp.New(catalog, modelmcp.Options{Dispatcher: dispatcher})
	if err != nil {
		return err
	}

	if err := adapter.Mount(mcpServer); err != nil {
		return err
	}

	// Schedule a once-per-second heartbeat used by the cron parity slice.
	scheduler, err := container.Make[cron.Scheduler](app, "scheduler")
	if err != nil {
		return err
	}

	cacheStore, err := container.Make[cache.Cache](app, CacheBinding)
	if err != nil {
		return err
	}

	return scheduler.Schedule("parity.heartbeat", "* * * * * *", func(jobCtx context.Context) error {
		now := time.Now().UTC()
		if err := cache.Set(jobCtx, cacheStore, "cron:heartbeat", now.Format(time.RFC3339Nano), time.Minute); err != nil {
			return err
		}

		return app.Emit("cron.heartbeat", now)
	})
}

func (r *Routes) home(c *echo.Context) error {
	store, err := container.Make[*configpkg.Store](r.kernel, "config")
	if err != nil {
		return err
	}

	engine, err := container.Make[*view.Engine](r.kernel, "view")
	if err != nil {
		return err
	}

	authState := "anonymous"
	if u, ok := auth.User[user.User](c.Request().Context()); ok {
		authState = u.Email + " (" + u.Role + ")"
	}

	return r.renderPage(c, engine, "pages/home", map[string]any{
		"Title":     "Parity Fixture",
		"Heading":   "Parity Fixture",
		"Greeting":  store.String("app.greeting"),
		"AuthState": authState,
	})
}

func (r *Routes) loginPage(c *echo.Context) error {
	engine, err := container.Make[*view.Engine](r.kernel, "view")
	if err != nil {
		return err
	}

	return r.renderPage(c, engine, "pages/login", map[string]any{
		"Title": "Login",
	})
}

// renderPage buffers template output so csrfField can set the session cookie
// before the response headers are committed.
func (r *Routes) renderPage(c *echo.Context, engine *view.Engine, name string, data map[string]any) error {
	var buf bytes.Buffer

	if err := engine.Render(c, &buf, name, data); err != nil {
		return err
	}

	return c.HTML(200, buf.String())
}

func (r *Routes) login(c *echo.Context) error {
	services, err := container.Make[*authprovider.Services[user.User]](r.kernel, "auth")
	if err != nil {
		return err
	}

	isJSON := strings.HasPrefix(c.Request().Header.Get(echo.HeaderContentType), "application/json")
	identifier := c.FormValue("identifier")
	password := c.FormValue("password")

	if isJSON {
		var body struct {
			Identifier string `json:"identifier"`
			Email      string `json:"email"`
			Password   string `json:"password"`
		}
		if err := json.NewDecoder(c.Request().Body).Decode(&body); err != nil {
			return hexerrors.Invalid("auth.invalid_request", "invalid login request")
		}

		identifier = body.Identifier
		if identifier == "" {
			identifier = body.Email
		}

		password = body.Password
	}

	u, _, err := services.Attempt(c, auth.Credentials{Identifier: identifier, Password: password})
	if err != nil {
		return err
	}

	if isJSON {
		return c.JSON(200, map[string]any{"id": u.ID, "email": u.Email})
	}

	return c.Redirect(303, "/")
}

func (r *Routes) logout(c *echo.Context) error {
	services, err := container.Make[*authprovider.Services[user.User]](r.kernel, "auth")
	if err != nil {
		return err
	}

	if err := services.Logout(c); err != nil {
		return err
	}

	if wantsJSON(c) {
		return c.NoContent(204)
	}

	return c.Redirect(303, "/login")
}

func (r *Routes) me(c *echo.Context) error {
	ctx := c.Request().Context()

	u, ok := auth.User[user.User](ctx)
	if !ok {
		return auth.ErrUnauthorized
	}

	if err := auth.CheckNamed(ctx, "profile.view"); err != nil {
		return err
	}

	return c.JSON(200, map[string]any{"id": u.ID, "email": u.Email, "role": u.Role})
}

func (r *Routes) greeting(c *echo.Context) error {
	store, err := container.Make[*configpkg.Store](r.kernel, "config")
	if err != nil {
		return err
	}

	return c.JSON(200, map[string]any{
		"greeting":   store.String("app.greeting"),
		"driver":     store.String("database.driver"),
		"hex_driver": store.String("hex:database.driver"),
		"source":     "app",
	})
}

type statsResult struct {
	Projects    int    `json:"projects"`
	GeneratedAt string `json:"generated_at"`
}

func (r *Routes) stats(c *echo.Context) error {
	store, err := container.Make[cache.Cache](r.kernel, CacheBinding)
	if err != nil {
		return err
	}

	repo, err := container.Make[work.ProjectRepository](r.kernel, ProjectRepositoryBinding)
	if err != nil {
		return err
	}

	reqCtx := c.Request().Context()

	result, err := cache.Remember(reqCtx, store, "stats:projects", time.Hour, func(ctx context.Context) (statsResult, error) {
		count, err := repo.Query(ctx).Count()
		if err != nil {
			return statsResult{}, err
		}

		return statsResult{Projects: count, GeneratedAt: time.Now().UTC().Format(time.RFC3339Nano)}, nil
	})
	if err != nil {
		return err
	}

	return c.JSON(200, result)
}

func (r *Routes) report(c *echo.Context) error {
	ctx := c.Request().Context()

	if _, ok := auth.PrincipalFrom(ctx); !ok {
		return auth.ErrUnauthorized
	}

	if err := auth.CheckNamed(ctx, "parity.report"); err != nil {
		return err
	}

	projectID := c.Param("id")
	repo, err := container.Make[work.ProjectRepository](r.kernel, ProjectRepositoryBinding)
	if err != nil {
		return err
	}

	if _, err := repo.Query(ctx).WhereEq("id", projectID).First(); err != nil {
		return err
	}

	runner, err := container.Make[*jobs.Runner](r.kernel, JobsBinding)
	if err != nil {
		return err
	}

	jobID, err := runner.Dispatch(ctx, "report.generate", ReportPayload{ProjectID: projectID})
	if err != nil {
		return err
	}

	return c.JSON(202, map[string]any{"job_id": jobID, "project_id": projectID})
}

func (r *Routes) upload(c *echo.Context) error {
	ctx := c.Request().Context()

	if _, ok := auth.PrincipalFrom(ctx); !ok {
		return auth.ErrUnauthorized
	}

	if err := auth.CheckNamed(ctx, "parity.upload"); err != nil {
		return err
	}

	fh, err := c.FormFile("file")
	if err != nil {
		return hexerrors.Invalid("parity.upload_missing", "missing multipart file field")
	}

	src, err := fh.Open()
	if err != nil {
		return err
	}
	defer src.Close()

	data, err := io.ReadAll(src)
	if err != nil {
		return err
	}

	name := filepath.Base(fh.Filename)
	if name == "." || name == "/" || name == "" {
		return hexerrors.Invalid("parity.upload_invalid_name", "invalid upload filename")
	}

	d, err := container.Make[disk.Disk](r.kernel, "disk.uploads")
	if err != nil {
		return err
	}

	if err := d.Put(ctx, name, data); err != nil {
		return err
	}

	return c.JSON(201, map[string]any{"path": name, "size": len(data)})
}

func (r *Routes) download(c *echo.Context) error {
	ctx := c.Request().Context()
	d, err := container.Make[disk.Disk](r.kernel, "disk.uploads")
	if err != nil {
		return err
	}

	data, err := d.Get(ctx, c.Param("name"))
	if err != nil {
		if errors.Is(err, disk.ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
			return hexerrors.NotFound("parity.upload_not_found", "upload not found")
		}

		return err
	}

	return c.Blob(200, "application/octet-stream", data)
}

func wantsJSON(c *echo.Context) bool {
	ct := c.Request().Header.Get(echo.HeaderContentType)
	accept := c.Request().Header.Get(echo.HeaderAccept)

	return strings.HasPrefix(ct, "application/json") || strings.Contains(accept, "application/json")
}
