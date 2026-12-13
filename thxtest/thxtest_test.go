package thxtest_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
	"github.com/go-thx/thx"
	thxauth "github.com/go-thx/thx/auth"
	"github.com/go-thx/thx/thxtest"
)

type user struct {
	ID   int
	Name string
}

func comp(html string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, html)
		return err
	})
}

func layout(inner templ.Component) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if _, err := io.WriteString(w, "<html>"); err != nil {
			return err
		}
		if err := inner.Render(ctx, w); err != nil {
			return err
		}
		_, err := io.WriteString(w, "</html>")
		return err
	})
}

func TestClientRendersLayoutsAndPartials(t *testing.T) {
	type query struct {
		Name string `thx:"name"`
	}

	routes := thx.WithLayout(layout,
		thx.Get("/hello", func(ctx thx.Context, q query) thx.Result {
			return thx.Render(ctx, comp("<p>"+q.Name+"</p>"))
		}),
	)

	client := thxtest.New(t, routes)

	client.Get("/hello", thxtest.Query("name", "Ada")).
		AssertOK().
		AssertBodyContains("<html>", "<p>Ada</p>")

	client.Get("/hello", thxtest.Query("name", "Ada"), thxtest.Partial()).
		AssertOK().
		AssertBody("<p>Ada</p>").
		AssertHeader("Vary", "HX-Request, HX-Request-Type")
}

func TestClientMergesCurrentURLQuery(t *testing.T) {
	type query struct {
		Page string `thx:"page"`
	}

	client := thxtest.New(t, thx.Get("/list", func(_ thx.Context, q query) thx.Result {
		return thx.Raw(q.Page)
	}))

	client.Get("/list", thxtest.Partial(), thxtest.CurrentURL("/list?page=3")).
		AssertBody("3")
}

func TestClientPostForm(t *testing.T) {
	type input struct {
		Name  string   `thx:"name"`
		Tags  []string `thx:"tags"`
		Admin bool     `thx:"admin"`
	}

	client := thxtest.New(t, thx.Post("/users", func(_ thx.Context, _ struct{}, in input) thx.Result {
		return thx.Status(http.StatusCreated).JSON(in)
	}))

	client.Post("/users",
		thxtest.Form(url.Values{"name": {"Ada"}, "admin": {"true"}}),
		thxtest.Field("tags", "go"),
		thxtest.Field("tags", "htmx"),
	).
		AssertStatus(http.StatusCreated).
		AssertJSON(input{Name: "Ada", Tags: []string{"go", "htmx"}, Admin: true})
}

func TestClientPostJSON(t *testing.T) {
	type input struct {
		Name string `json:"name"`
	}

	client := thxtest.New(t, thx.Post("/users", func(_ thx.Context, _ struct{}, in input) thx.Result {
		return thx.Raw(in.Name)
	}))

	client.Post("/users", thxtest.JSON(input{Name: "Ada"})).AssertBody("Ada")
}

func TestClientFileUpload(t *testing.T) {
	type input struct {
		Caption string `thx:"caption"`
	}

	client := thxtest.New(t, thx.Post("/upload", func(ctx thx.Context, _ struct{}, in input) thx.Result {
		file, header, err := ctx.FormFile("avatar")
		if err != nil {
			return thx.Status(http.StatusBadRequest).Raw(err.Error())
		}
		defer file.Close() //nolint:errcheck // test handler

		content, err := io.ReadAll(file)
		if err != nil {
			return thx.Status(http.StatusInternalServerError).Raw(err.Error())
		}

		return thx.Raw(in.Caption + ":" + header.Filename + ":" + string(content))
	}))

	client.Post("/upload",
		thxtest.Form(url.Values{"caption": {"me"}}),
		thxtest.File("avatar", "face.png", []byte("bytes")),
	).AssertBody("me:face.png:bytes")
}

func TestResponseHTMXAssertions(t *testing.T) {
	client := thxtest.New(t, thx.Post("/save", func(ctx thx.Context, _, _ struct{}) thx.Result {
		hx := ctx.HTMX()
		hx.Retarget("#form")
		hx.Reselect("#fields")
		hx.Reswap(thx.SwapOuterHTML).SwapDelay(100 * time.Millisecond).Transition()
		hx.PushURL("/save/done")
		hx.Trigger("saved", map[string]any{"id": 1}).Trigger("closeModal", nil)

		return thx.Empty()
	}))

	client.Post("/save", thxtest.HTMX()).
		AssertRetarget("#form").
		AssertReselect("#fields").
		AssertReswap("outerHTML swap:100ms transition:true").
		AssertPushURL("/save/done").
		AssertTrigger("closeModal").
		AssertTriggerData("saved", map[string]any{"id": 1})
}

func TestResponseRedirect(t *testing.T) {
	client := thxtest.New(t, thx.Post("/login", func(ctx thx.Context, _, _ struct{}) thx.Result {
		return ctx.Redirect("/dashboard")
	}))

	client.Post("/login").AssertRedirect("/dashboard")
	client.Post("/login", thxtest.HTMX()).AssertRedirect("/dashboard")
}

func TestClientCarriesCookiesAcrossRequests(t *testing.T) {
	routes := thx.Routes{
		thx.Post("/save", func(ctx thx.Context, _, _ struct{}) thx.Result {
			thx.FlashSuccess(ctx, "Saved.")
			return ctx.Redirect("/")
		}),
		thx.Get("/", func(ctx thx.Context, _ struct{}) thx.Result {
			flashes := thx.Flashes(ctx)
			if len(flashes) == 0 {
				return thx.Raw("no flashes")
			}
			return thx.Raw(flashes[0].Level + ":" + flashes[0].Message)
		}),
	}

	client := thxtest.New(t, routes)

	client.Post("/save").
		AssertRedirect("/").
		AssertFlash("success", "Saved.")

	client.Get("/").AssertBody("success:Saved.")
	client.Get("/").AssertBody("no flashes")
}

func TestClientDropsExpiredCookies(t *testing.T) {
	handler := http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/set":
			http.SetCookie(res, &http.Cookie{Name: "theme", Value: "dark"})
		case "/expire":
			http.SetCookie(res, &http.Cookie{Name: "theme", Expires: time.Unix(1, 0)})
		default:
			if cookie, err := req.Cookie("theme"); err == nil {
				_, _ = io.WriteString(res, cookie.Value)
			}
		}
	})

	client := thxtest.NewHandler(t, handler)

	client.Get("/set")
	client.Get("/").AssertBody("dark")

	client.Get("/expire").AssertCookieDeleted("theme")
	client.Get("/").AssertBody("")
}

func TestJSONEncodeFailureIsFatal(t *testing.T) {
	fake := &fakeTB{}

	thxtest.NewRequest(fake, http.MethodPost, "/", thxtest.JSON(make(chan int)))

	if len(fake.fatals) != 1 || !strings.Contains(fake.fatals[0], "encode JSON body") {
		t.Errorf("fatals = %q, want one JSON encode failure", fake.fatals)
	}
}

func TestClientAuth(t *testing.T) {
	routes := thxauth.WithGuard("/private", []thx.Route{
		thx.Get("/me", thxauth.Get(func(ctx thxauth.Context[user], _ struct{}) thx.Result {
			return thx.Raw(ctx.Auth().Name)
		})),
	}, thxauth.Authenticated[user]())

	client := thxtest.New(t, routes)

	client.Get("/private/me").AssertStatus(http.StatusUnauthorized)
	client.Get("/private/me", thxtest.Auth(user{ID: 1, Name: "Ada"})).AssertBody("Ada")
}

func TestContextHandlerUnit(t *testing.T) {
	handler := func(ctx thx.Context, _ struct{}) thx.Result {
		return thx.Raw(ctx.Param("id") + ":" + ctx.Cookie("theme"))
	}

	ctx, res := thxtest.Context(t,
		thxtest.Param("id", "42"),
		thxtest.Cookie("theme", "dark"),
	)

	res.Write(handler(ctx, struct{}{})).AssertOK().AssertBody("42:dark")
}

func TestContextForMethodAndURI(t *testing.T) {
	ctx, _ := thxtest.ContextFor(t, http.MethodPost, "/users?page=2", thxtest.Partial())

	if got := ctx.URI(); got != "/users?page=2" {
		t.Errorf("URI() = %q, want %q", got, "/users?page=2")
	}
	if !ctx.HTMX().IsPartial() {
		t.Error("HTMX().IsPartial() = false, want true")
	}
}

func TestRenderComponentWithViewContext(t *testing.T) {
	view := templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		target := thx.ViewContext(ctx).HTMX().Target()
		_, err := io.WriteString(w, "target="+target)
		return err
	})

	ctx, _ := thxtest.Context(t, thxtest.HTMX(), thxtest.Target("#list"))

	if got := thxtest.Render(t, ctx, view); got != "target=#list" {
		t.Errorf("Render() = %q, want %q", got, "target=#list")
	}
}

func TestNewHandlerWrapsExistingHandler(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle("/app/", http.StripPrefix("/app", thx.New(
		thx.Get("/ping", func(_ thx.Context, _ struct{}) thx.Result {
			return thx.Raw("pong")
		}),
	)))

	thxtest.NewHandler(t, mux).Get("/app/ping").AssertBody("pong")
}

// fakeTB records failures instead of failing the surrounding test, so the
// assertions themselves can be tested.
type fakeTB struct {
	testing.TB

	failures []string
	fatals   []string
}

func (f *fakeTB) Helper() {}

func (f *fakeTB) Errorf(format string, args ...any) {
	f.failures = append(f.failures, format)
	_ = args
}

func (f *fakeTB) Fatalf(format string, args ...any) {
	f.fatals = append(f.fatals, fmt.Sprintf(format, args...))
}

func TestAssertionsReportFailures(t *testing.T) {
	fake := &fakeTB{}

	client := thxtest.NewHandler(fake, thx.New(
		thx.Get("/", func(_ thx.Context, _ struct{}) thx.Result {
			return thx.Raw("hello")
		}),
	))

	client.Get("/").
		AssertStatus(http.StatusTeapot).
		AssertBodyContains("goodbye").
		AssertBodyNotContains("hello").
		AssertTrigger("saved").
		AssertCookie("theme", "dark").
		AssertFlash("success", "Saved.")

	if len(fake.failures) != 6 {
		t.Errorf("failures = %d, want 6: %s", len(fake.failures), strings.Join(fake.failures, " | "))
	}
}
