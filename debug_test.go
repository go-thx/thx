package thx

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
)

type debugQuery struct {
	Page int `thx:"page"`
}

type debugInput struct {
	Name string `thx:"name"`
}

func wrapLayout(name string) Layout {
	return func(inner templ.Component) templ.Component {
		return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
			if _, err := io.WriteString(w, "<"+name+">"); err != nil {
				return err
			}
			if err := inner.Render(ctx, w); err != nil {
				return err
			}
			_, err := io.WriteString(w, "</"+name+">")
			return err
		})
	}
}

func serve(t *testing.T, handler http.Handler, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	return rec
}

func assertHeader(t *testing.T, rec *httptest.ResponseRecorder, name, want string) {
	t.Helper()

	if got := rec.Header().Get(name); got != want {
		t.Errorf("%s = %q, want %q", name, got, want)
	}
}

func renderPage(ctx Context, _ struct{}) Result {
	return Render(ctx, comp("<p>page</p>"))
}

func TestDebugDisabledAddsNothing(t *testing.T) {
	router := New(WithDebug(false,
		Get("/", renderPage),
	))

	rec := serve(t, router, httptest.NewRequest("GET", "/", nil))

	for _, name := range []string{DebugRouteHeader, DebugRenderHeader, DebugLayoutsHeader, serverTimingHeader} {
		assertHeader(t, rec, name, "")
	}
}

func TestDebugFullRender(t *testing.T) {
	router := New(WithDebug(true,
		WithLayout(wrapLayout("shell"),
			WithLayout(wrapLayout("main"),
				Get("/", renderPage),
			),
		),
	))

	rec := serve(t, router, httptest.NewRequest("GET", "/", nil))

	assertHeader(t, rec, DebugRouteHeader, "GET /")
	assertHeader(t, rec, DebugRenderHeader, string(renderFull))
	assertHeader(t, rec, DebugLayoutsHeader, "2")

	if body := rec.Body.String(); body != "<shell><main><p>page</p></main></shell>" {
		t.Errorf("body = %q", body)
	}
}

func TestDebugRenderModes(t *testing.T) {
	router := New(WithDebug(true,
		WithLayout(wrapLayout("shell"),
			Get("/", renderPage),
			Get("/fragment", func(ctx Context, _ struct{}) Result {
				return Partial(ctx, comp("<p>fragment</p>"))
			}),
		),
	))

	tests := []struct {
		name        string
		path        string
		headers     map[string]string
		wantMode    renderMode
		wantLayouts string
	}{
		{
			name:        "htmx partial",
			path:        "/",
			headers:     map[string]string{"HX-Request": "true", "HX-Request-Type": "partial"},
			wantMode:    renderPartialHTMX,
			wantLayouts: "0",
		},
		{
			name:        "boosted",
			path:        "/",
			headers:     map[string]string{"HX-Request": "true", "HX-Request-Type": "full", "HX-Boosted": "true"},
			wantMode:    renderBoosted,
			wantLayouts: "1",
		},
		{
			name:        "history restore",
			path:        "/",
			headers:     map[string]string{"HX-Request": "true", "HX-Request-Type": "partial", "HX-History-Restore-Request": "true"},
			wantMode:    renderHistoryRestore,
			wantLayouts: "1",
		},
		{
			name:        "Partial result",
			path:        "/fragment",
			wantMode:    renderPartial,
			wantLayouts: "0",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", test.path, nil)
			for name, value := range test.headers {
				req.Header.Set(name, value)
			}

			rec := serve(t, router, req)

			assertHeader(t, rec, DebugRenderHeader, string(test.wantMode))
			assertHeader(t, rec, DebugLayoutsHeader, test.wantLayouts)
		})
	}
}

func TestDebugRouteIncludesPathPrefixes(t *testing.T) {
	router := New(WithDebug(true,
		WithPath("/admin",
			WithPath("/users",
				Get("/{id}", renderPage),
			),
		),
	))

	rec := serve(t, router, httptest.NewRequest("GET", "/admin/users/7", nil))

	assertHeader(t, rec, DebugRouteHeader, "GET /admin/users/{id}")
}

func TestDebugScopeOnlyCoversItsRoutes(t *testing.T) {
	router := New(
		WithDebug(true,
			Get("/debug", renderPage),
		),
		Get("/plain", renderPage),
	)

	assertHeader(t, serve(t, router, httptest.NewRequest("GET", "/debug", nil)), DebugRouteHeader, "GET /debug")
	assertHeader(t, serve(t, router, httptest.NewRequest("GET", "/plain", nil)), DebugRouteHeader, "")
}

func TestDebugServerTiming(t *testing.T) {
	router := New(WithDebug(true,
		Post("/", func(ctx Context, _ debugQuery, _ debugInput) Result {
			return Render(ctx, comp("<p>ok</p>"))
		}),
	))

	req := httptest.NewRequest("POST", "/", strings.NewReader(url.Values{"name": {"thx"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rec := serve(t, router, req)

	timing := rec.Header().Get(serverTimingHeader)
	for _, phase := range []string{phaseDecode, phaseHandler, phaseRender} {
		if !strings.Contains(timing, phase+";dur=") {
			t.Errorf("Server-Timing %q is missing %s", timing, phase)
		}
	}
}

func TestDebugKeepsStatusAndHeadersSetByResult(t *testing.T) {
	router := New(WithDebug(true,
		Get("/", func(ctx Context, _ struct{}) Result {
			return Status(http.StatusCreated).JSON(map[string]string{"ok": "yes"})
		}),
	))

	rec := serve(t, router, httptest.NewRequest("GET", "/", nil))

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	assertHeader(t, rec, "Content-Type", "application/json")
	assertHeader(t, rec, DebugRenderHeader, "")
}

func TestDebugDecodeErrorBody(t *testing.T) {
	router := New(WithDebug(true,
		Post("/", func(ctx Context, _ struct{}, _ debugInput) Result {
			return Empty()
		}),
	))

	req := httptest.NewRequest("POST", "/", strings.NewReader("csrf_token=abc"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rec := serve(t, router, req)

	want := `decode form into thx.debugInput: thx: unknown key "csrf_token"`
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != want {
		t.Errorf("body = %q, want %q", body, want)
	}
	assertHeader(t, rec, DebugDecodeErrorHeader, want)
}

func TestDebugDecodeErrorKeepsErrorPage(t *testing.T) {
	router := New(WithDebug(true,
		HandleInternalError(func(ctx Context) templ.Component {
			return comp("<p>error page</p>")
		}),
		Get("/", func(ctx Context, _ debugQuery) Result {
			return Empty()
		}),
	))

	rec := serve(t, router, httptest.NewRequest("GET", "/?page=abc", nil))

	if body := rec.Body.String(); body != "<p>error page</p>" {
		t.Errorf("body = %q, want the error page", body)
	}
	if rec.Header().Get(DebugDecodeErrorHeader) == "" {
		t.Errorf("%s is empty", DebugDecodeErrorHeader)
	}
}

func TestDecodeErrorBodyEmptyWithoutDebug(t *testing.T) {
	router := New(Get("/", func(ctx Context, _ debugQuery) Result {
		return Empty()
	}))

	rec := serve(t, router, httptest.NewRequest("GET", "/?page=abc", nil))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if body := rec.Body.String(); body != "" {
		t.Errorf("body = %q, want empty", body)
	}
}

func TestDebugCacheStatus(t *testing.T) {
	partial := CachedPartial(time.Hour,
		func(context.Context) string {
			return "key"
		},
		func(context.Context) (templ.Component, error) {
			return comp("<p>cached</p>"), nil
		},
	)

	router := New(WithDebug(true,
		Get("/", func(ctx Context, _ struct{}) Result {
			return partial(ctx)
		}),
	))

	assertHeader(t, serve(t, router, httptest.NewRequest("GET", "/", nil)), DebugCacheHeader, string(cacheMiss))
	assertHeader(t, serve(t, router, httptest.NewRequest("GET", "/", nil)), DebugCacheHeader, string(cacheHit))
}

func TestDebugPanicStillAnswers(t *testing.T) {
	router := New(WithDebug(true,
		Get("/", func(ctx Context, _ struct{}) Result {
			panic("boom")
		}),
	))

	rec := serve(t, router, httptest.NewRequest("GET", "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	assertHeader(t, rec, DebugRouteHeader, "GET /")
}
