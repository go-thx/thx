package app

import (
	"net/http"

	"github.com/a-h/templ"
	"github.com/go-thx/thx"
)

type Controller struct{}

type SearchQuery struct {
	Term string `thx:"q"`
}

type LoginInput struct {
	Email string `thx:"email"`
}

func (c *Controller) Routes() thx.Routes {
	return thx.Routes{
		thx.WithDebug(true,
			thx.Get("/", c.index),
			thx.WithFlashOOB("#flashes", thx.SwapAfterBegin, toasts,
				thx.Post("/login", c.postLogin),
			),
		),
		thx.WithPath("/users",
			thx.Get("/", c.listUsers),
			thx.Get("/{id}", c.getUser),
		),
	}
}

func (c *Controller) index(ctx thx.Context, _ SearchQuery) thx.Result {
	return thx.Empty()
}

func (c *Controller) postLogin(ctx thx.Context, _ struct{}, _ LoginInput) thx.Result {
	return thx.Status(http.StatusNoContent).Empty()
}

func (c *Controller) listUsers(ctx thx.Context, _ struct{}) thx.Result {
	return thx.Empty()
}

func (c *Controller) getUser(ctx thx.Context, _ struct{}) thx.Result {
	return thx.Empty()
}

func toasts([]thx.FlashMessage) templ.Component {
	return templ.NopComponent
}
