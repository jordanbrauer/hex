package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/cache"
	hextestapp "github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/webtest"

	"github.com/jordanbrauer/hex/examples/parity/app/provider"
	"github.com/jordanbrauer/hex/examples/parity/domain/work"
)

func TestHTTP_viewsStaticConfigGreetingStatsAndRateLimit(t *testing.T) {
	kernel := bootApp(t)
	client := webtest.New(t, kernel)

	client.Get("/").
		StatusIs(http.StatusOK).
		BodyContains("Parity Fixture").
		BodyContains("hello from project config").
		BodyContains("anonymous")

	client.Get("/static/app.css").StatusIs(http.StatusOK)
	client.Get("/static/app.js").StatusIs(http.StatusOK)

	res := requestJSON(t, client, http.MethodGet, "/api/greeting", nil)
	if res.status != http.StatusOK {
		t.Fatalf("GET /api/greeting = %d, want 200: %s", res.status, res.body)
	}

	var greeting map[string]string
	decodeJSON(t, res.body, &greeting)
	if greeting["greeting"] != "hello from project config" ||
		greeting["driver"] != "sqlite" ||
		greeting["hex_driver"] != "sqlite" ||
		greeting["source"] != "app" {
		t.Errorf("greeting payload = %v", greeting)
	}

	// Cache.Remember returns the first computed timestamp on subsequent hits.
	first := requestJSON(t, client, http.MethodGet, "/api/stats", nil)
	if first.status != http.StatusOK {
		t.Fatalf("first stats = %d: %s", first.status, first.body)
	}

	var statsA, statsB struct {
		Projects    int    `json:"projects"`
		GeneratedAt string `json:"generated_at"`
	}
	decodeJSON(t, first.body, &statsA)

	if _, err := projectRepoOf(t, kernel).Create(t.Context(), work.Project{
		Name: "After Stats", Status: "active",
	}); err != nil {
		t.Fatalf("create project between stats: %v", err)
	}

	second := requestJSON(t, client, http.MethodGet, "/api/stats", nil)
	if second.status != http.StatusOK {
		t.Fatalf("second stats = %d: %s", second.status, second.body)
	}

	decodeJSON(t, second.body, &statsB)
	if statsB.GeneratedAt != statsA.GeneratedAt || statsB.Projects != statsA.Projects {
		t.Errorf("stats cache missed: first=%+v second=%+v", statsA, statsB)
	}
}

func TestHTTP_rateLimitReturns429AfterBurst(t *testing.T) {
	kernel := bootApp(t)
	client := webtest.New(t, kernel)

	for i := range 2 {
		res := requestJSON(t, client, http.MethodGet, "/api/greeting", nil)
		if res.status != http.StatusOK {
			t.Fatalf("greeting request %d = %d, want 200: %s", i+1, res.status, res.body)
		}
	}

	res := requestJSON(t, client, http.MethodGet, "/api/greeting", nil)
	if res.status != http.StatusTooManyRequests {
		t.Fatalf("third greeting request = %d, want 429: %s", res.status, res.body)
	}

	problem := decodeProblem(t, res.body)
	if problem.Status != http.StatusTooManyRequests {
		t.Errorf("problem status = %d, want 429", problem.Status)
	}
}

func TestHTTP_authCSRFAndModelCRUD(t *testing.T) {
	kernel := bootApp(t)
	seedApp(t, kernel)

	anon := webtest.New(t, kernel)
	if res := requestJSON(t, anon, http.MethodGet, "/projects", nil); res.status != http.StatusUnauthorized {
		t.Fatalf("anonymous GET /projects = %d, want 401: %s", res.status, res.body)
	}

	// Form login with hidden CSRF field, then exercise CSRF on a model write.
	client := webtest.New(t, kernel)
	token := csrfToken(t, client, "/login")
	client.PostForm("/login", url.Values{
		"_csrf":      {token},
		"identifier": {"admin@parity.test"},
		"password":   {"parity-secret"},
	}).StatusIs(http.StatusOK).BodyContains("admin@parity.test (admin)")

	token = csrfToken(t, client, "/login")

	body, _ := json.Marshal(map[string]any{
		"id": "p1", "name": "Alpha", "status": "active", "description": "first",
	})
	client.Post("/projects", bytes.NewReader(body), "application/json").
		StatusIs(http.StatusForbidden)

	client.Header("X-CSRF-Token", token)
	client.Post("/projects", bytes.NewReader(body), "application/json").
		StatusIs(http.StatusCreated).
		BodyContains(`"id":"p1"`)

	// Wrong credentials fail generically.
	wrong := webtest.New(t, kernel)
	wrongToken := csrfToken(t, wrong, "/login")
	wrong.Header("X-CSRF-Token", wrongToken)
	res := requestJSON(t, wrong, http.MethodPost, "/login", map[string]any{
		"identifier": "admin@parity.test", "password": "nope",
	})
	if res.status != http.StatusUnauthorized {
		t.Fatalf("bad login = %d, want 401: %s", res.status, res.body)
	}

	if strings.Contains(string(res.body), "parity-secret") || strings.Contains(string(res.body), "password") {
		t.Errorf("login error leaked credential detail: %s", res.body)
	}

	// Home page reflects the authenticated session.
	client.Get("/").
		StatusIs(http.StatusOK).
		BodyContains("admin@parity.test (admin)")

	me := requestJSON(t, client, http.MethodGet, "/me", nil)
	if me.status != http.StatusOK {
		t.Fatalf("GET /me = %d: %s", me.status, me.body)
	}

	var profile map[string]string
	decodeJSON(t, me.body, &profile)
	if profile["email"] != "admin@parity.test" || profile["role"] != "admin" {
		t.Errorf("profile = %v", profile)
	}

	// Validation failures return problem+json with field details.
	invalid := requestJSON(t, client, http.MethodPost, "/projects", map[string]any{
		"id": "bad", "name": "x", "status": "nope",
	})
	if invalid.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid store = %d, want 422: %s", invalid.status, invalid.body)
	}

	problem := decodeProblem(t, invalid.body)
	if len(problem.Fields) == 0 {
		t.Errorf("validation problem has no fields: %+v", problem)
	}

	// Create a related Task, then read filters, sort, paging, relation include.
	task := requestJSON(t, client, http.MethodPost, "/tasks", map[string]any{
		"id": "t1", "project_id": "p1", "title": "Write fixtures", "status": "open", "priority": 2,
	})
	if task.status != http.StatusCreated {
		t.Fatalf("store task = %d: %s", task.status, task.body)
	}

	index := requestJSON(t, client, http.MethodGet, "/projects?filter.status=active&sort=name&limit=1&offset=0", nil)
	if index.status != http.StatusOK {
		t.Fatalf("GET /projects = %d: %s", index.status, index.body)
	}

	var page struct {
		Items  []map[string]any
		Total  int
		Limit  int
		Offset int
	}
	decodeJSON(t, index.body, &page)
	if page.Total != 3 || page.Limit != 1 || len(page.Items) != 1 || page.Items[0]["id"] != "p1" {
		t.Errorf("project page = %+v", page)
	}

	show := requestJSON(t, client, http.MethodGet, "/projects/p1?include=tasks", nil)
	if show.status != http.StatusOK {
		t.Fatalf("GET /projects/p1 = %d: %s", show.status, show.body)
	}

	var project map[string]any
	decodeJSON(t, show.body, &project)
	tasks, ok := project["tasks"].([]any)
	if !ok || len(tasks) != 1 {
		t.Errorf("included tasks = %v, want 1", project["tasks"])
	}

	taskIndex := requestJSON(t, client, http.MethodGet, "/tasks?filter.project_id=p1", nil)
	if taskIndex.status != http.StatusOK {
		t.Fatalf("GET /tasks = %d: %s", taskIndex.status, taskIndex.body)
	}

	decodeJSON(t, taskIndex.body, &page)
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0]["id"] != "t1" {
		t.Errorf("task page = %+v", page)
	}

	// Patch preserves created_at and persists the update.
	var created map[string]any
	decodeJSON(t, []byte(show.body), &created)

	patched := requestJSON(t, client, http.MethodPatch, "/projects/p1", map[string]any{
		"name": "Alpha Updated", "status": "archived", "description": "changed",
	})
	if patched.status != http.StatusOK {
		t.Fatalf("PATCH /projects/p1 = %d: %s", patched.status, patched.body)
	}

	var updated map[string]any
	decodeJSON(t, patched.body, &updated)
	if updated["name"] != "Alpha Updated" || updated["status"] != "archived" {
		t.Errorf("updated project = %v", updated)
	}

	if updated["created_at"] != created["created_at"] {
		t.Errorf("created_at = %v, want preserved %v", updated["created_at"], created["created_at"])
	}

	// Logout clears the session.
	logout := requestJSON(t, client, http.MethodPost, "/logout", nil)
	if logout.status != http.StatusNoContent {
		t.Fatalf("POST /logout = %d, want 204: %s", logout.status, logout.body)
	}

	if res := requestJSON(t, client, http.MethodGet, "/me", nil); res.status != http.StatusUnauthorized {
		t.Errorf("GET /me after logout = %d, want 401: %s", res.status, res.body)
	}
}

func TestHTTP_openAPI31IsGeneratedFromModelMetadata(t *testing.T) {
	kernel := bootApp(t)
	client := webtest.New(t, kernel)

	res := requestJSON(t, client, http.MethodGet, "/openapi.json", nil)
	if res.status != http.StatusOK {
		t.Fatalf("GET /openapi.json = %d: %s", res.status, res.body)
	}

	if strings.Contains(strings.ToLower(string(res.body)), "huma") {
		t.Error("OpenAPI document mentions Huma; the spec must be generated programmatically")
	}

	var doc map[string]any
	decodeJSON(t, res.body, &doc)
	if doc["openapi"] != "3.1.0" {
		t.Fatalf("openapi = %v, want 3.1.0", doc["openapi"])
	}

	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		t.Fatalf("paths = %T", doc["paths"])
	}

	for _, path := range []string{"/projects", "/projects/{id}", "/tasks", "/tasks/{id}"} {
		if _, ok := paths[path]; !ok {
			t.Errorf("paths missing %q", path)
		}
	}
}

func TestHTTP_uploadsUseLocalDiskAndReportJobWritesCache(t *testing.T) {
	kernel := bootApp(t)
	seedApp(t, kernel)
	client, _ := loginClient(t, kernel, "admin@parity.test", "parity-secret")

	// Multipart upload writes into the local uploads disk.
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "note.txt")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write([]byte("parity upload")); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	res := requestJSONUpload(t, client, "/api/uploads", buf.Bytes(), writer.FormDataContentType())
	if res.status != http.StatusCreated {
		t.Fatalf("POST /api/uploads = %d, want 201: %s", res.status, res.body)
	}

	client.Get("/api/uploads/note.txt").
		StatusIs(http.StatusOK).
		BodyContains("parity upload")

	client.Get("/api/uploads/missing.txt").StatusIs(http.StatusNotFound)

	// Report endpoint enqueues a job; the job writes cache and emits an event.
	events := hextestapp.NewEventRecorder(t, kernel.Events(), "report.generated")
	projects, err := projectRepoOf(t, kernel).Query(t.Context()).Get()
	if err != nil || len(projects) == 0 {
		t.Fatalf("fetch projects: %v (len %d)", err, len(projects))
	}

	projectID := projects[0].ID

	res = requestJSON(t, client, http.MethodPost, "/api/projects/"+projectID+"/report", nil)
	if res.status != http.StatusAccepted {
		t.Fatalf("POST report = %d, want 202: %s", res.status, res.body)
	}

	var accepted struct {
		JobID string `json:"job_id"`
	}
	decodeJSON(t, res.body, &accepted)
	if accepted.JobID == "" {
		t.Errorf("report response missing job_id: %s", res.body)
	}

	deadline := time.Now().Add(2 * time.Second)

	var result provider.ReportResult
	for {
		value, hit, getErr := cache.Get[provider.ReportResult](t.Context(), cacheOf(t, kernel), "report:"+projectID)
		if getErr == nil && hit {
			result = value
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("report job did not write cache: %v", getErr)
		}

		time.Sleep(25 * time.Millisecond)
	}

	if result.ProjectID != projectID || result.GeneratedAt.IsZero() {
		t.Errorf("cached report = %+v", result)
	}

	events.AssertEmitted("report.generated")
}

func TestHTTP_cronHeartbeatWritesCacheAndEmitsEvent(t *testing.T) {
	kernel := bootApp(t)
	events := hextestapp.NewEventRecorder(t, kernel.Events(), "cron.heartbeat")

	deadline := time.Now().Add(3 * time.Second)
	for {
		value, hit, err := cache.Get[string](t.Context(), cacheOf(t, kernel), "cron:heartbeat")
		if err == nil && hit && value != "" {
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("cron heartbeat did not fire: %v", err)
		}

		time.Sleep(50 * time.Millisecond)
	}

	events.AssertEmitted("cron.heartbeat")
}

func requestJSONUpload(t *testing.T, client *webtest.Client, path string, body []byte, contentType string) responseResult {
	t.Helper()

	client.Post(path, bytes.NewReader(body), contentType)

	return responseResult{status: client.Status(), body: []byte(client.Body())}
}
