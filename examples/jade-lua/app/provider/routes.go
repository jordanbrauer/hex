package provider

import (
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"

	"github.com/jordanbrauer/hex/examples/jade-lua/app/controller"
)

// Routes registers the example routes on Echo.
type Routes struct {
	provider.Base
}

// Register attaches the page and HTMX greeting routes.
func (p *Routes) Register(app provider.Application) error {
	server, err := container.Make[*web.Server](app, "http")
	if err != nil {
		return err
	}

	home := controller.NewHome()
	e := server.Echo()

	e.GET("/", home.Index)
	e.GET("/greeting", home.Greeting)

	return nil
}
