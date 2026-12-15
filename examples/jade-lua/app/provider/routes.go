package provider

import (
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"

	"github.com/jordanbrauer/hex/examples/jade-lua/app/controller"
)

// Routes registers the example's page and component endpoints on the same
// Echo server.
type Routes struct {
	provider.Base
}

// Register attaches the HTTP routes.
func (p *Routes) Register(app provider.Application) error {
	server, err := container.Make[*web.Server](app, "http")
	if err != nil {
		return err
	}

	home := controller.NewHome()
	e := server.Echo()

	e.GET("/", home.Index)
	e.GET("/components/notification", home.Notification)
	e.GET("/components/status-pill", home.StatusPill)
	e.GET("/components/stat-card", home.StatCard)

	return nil
}
