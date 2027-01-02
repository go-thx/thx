package thx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

type dispatchCase struct {
	method       string
	target       string
	wantStatus   int
	wantLocation string
	wantAllow    string
}

func postPage(ctx Context, _ struct{}, _ struct{}) Result {
	return Render(ctx, comp("<p>posted</p>"))
}

func denyAll(http.Handler) http.Handler {
	return http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		res.WriteHeader(http.StatusUnauthorized)
	})
}

func assertDispatch(t *testing.T, router http.Handler, tests []dispatchCase) {
	t.Helper()

	for _, test := range tests {
		t.Run(test.method+" "+test.target, func(t *testing.T) {
			rec := serve(t, router, httptest.NewRequest(test.method, test.target, nil))

			if rec.Code != test.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, test.wantStatus)
			}

			assertHeader(t, rec, "Location", test.wantLocation)
			assertHeader(t, rec, "Allow", test.wantAllow)
		})
	}
}

func TestCanonicalPathRedirects(t *testing.T) {
	router := New(
		Get("/", renderPage),
		Get("/users", renderPage),
		Get("/files/{path...}", renderPage),
		WithPath("/admin",
			Get("/", renderPage),
			Get("/users", renderPage),
			WithPath("/reports", Get("/", renderPage)),
		),
	)

	assertDispatch(t, router, []dispatchCase{
		{http.MethodGet, "/", http.StatusOK, "", ""},
		{http.MethodGet, "/users", http.StatusOK, "", ""},
		{http.MethodGet, "/users/", http.StatusPermanentRedirect, "/users", ""},
		{http.MethodHead, "/users/", http.StatusPermanentRedirect, "/users", ""},
		{http.MethodGet, "/users/?page=2", http.StatusPermanentRedirect, "/users?page=2", ""},
		{http.MethodGet, "//users", http.StatusPermanentRedirect, "/users", ""},
		{http.MethodGet, "/missing/", http.StatusNotFound, "", ""},
		{http.MethodGet, "/files/", http.StatusOK, "", ""},
		{http.MethodGet, "/files/a/b/", http.StatusOK, "", ""},
		{http.MethodGet, "/admin", http.StatusOK, "", ""},
		{http.MethodGet, "/admin/", http.StatusPermanentRedirect, "/admin", ""},
		{http.MethodGet, "/admin//", http.StatusPermanentRedirect, "/admin", ""},
		{http.MethodGet, "/admin/users/", http.StatusPermanentRedirect, "/admin/users", ""},
		{http.MethodGet, "/admin//users", http.StatusPermanentRedirect, "/admin/users", ""},
		{http.MethodGet, "/admin/./users/", http.StatusPermanentRedirect, "/admin/users", ""},
		{http.MethodGet, "/admin/reports/", http.StatusPermanentRedirect, "/admin/reports", ""},
		{http.MethodGet, "/admin//reports//", http.StatusPermanentRedirect, "/admin/reports", ""},
		{http.MethodGet, "/admin/missing/", http.StatusNotFound, "", ""},
		{http.MethodGet, "/admin//missing", http.StatusNotFound, "", ""},
		{http.MethodGet, "/admin/reports//missing", http.StatusNotFound, "", ""},
	})
}

func TestMethodNotAllowed(t *testing.T) {
	router := New(
		Get("/users", renderPage),
		Post("/users", postPage),
		Get("/about", renderPage),
		WithPath("/admin", Get("/", renderPage), Get("/users", renderPage)),
	)

	assertDispatch(t, router, []dispatchCase{
		{http.MethodPost, "/users", http.StatusOK, "", ""},
		{http.MethodDelete, "/users", http.StatusMethodNotAllowed, "", "GET, HEAD, POST"},
		{http.MethodPost, "/about", http.StatusMethodNotAllowed, "", "GET, HEAD"},
		{http.MethodPost, "/about/", http.StatusMethodNotAllowed, "", "GET, HEAD"},
		{http.MethodPost, "/admin", http.StatusMethodNotAllowed, "", "GET, HEAD"},
		{http.MethodPost, "/admin/", http.StatusMethodNotAllowed, "", "GET, HEAD"},
		{http.MethodPost, "/admin/users", http.StatusMethodNotAllowed, "", "GET, HEAD"},
		{http.MethodPost, "/missing", http.StatusNotFound, "", ""},
	})
}

func TestRootGroup(t *testing.T) {
	router := New(
		Get("/about", renderPage),
		WithPath("/",
			Get("/", renderPage),
			Get("/x", renderPage),
			Post("/x", postPage),
			WithPath("/admin", Get("/users", renderPage)),
		),
	)

	assertDispatch(t, router, []dispatchCase{
		{http.MethodGet, "/", http.StatusOK, "", ""},
		{http.MethodGet, "/x", http.StatusOK, "", ""},
		{http.MethodPost, "/x", http.StatusOK, "", ""},
		{http.MethodGet, "/x/", http.StatusPermanentRedirect, "/x", ""},
		{http.MethodDelete, "/x", http.StatusMethodNotAllowed, "", "GET, HEAD, POST"},
		{http.MethodGet, "/admin/users", http.StatusOK, "", ""},
		{http.MethodGet, "/admin/users/", http.StatusPermanentRedirect, "/admin/users", ""},
		{http.MethodGet, "/about", http.StatusOK, "", ""},
		{http.MethodPost, "/about", http.StatusMethodNotAllowed, "", "GET, HEAD"},
		{http.MethodGet, "/missing", http.StatusNotFound, "", ""},
	})
}

func TestGroupMiddlewareRunsBeforeRouting(t *testing.T) {
	router := New(
		Get("/public", renderPage),
		WithPath("/private", WithMiddleware(denyAll,
			Get("/", renderPage),
			Get("/secret", renderPage),
		)),
		WithPath("/", WithMiddleware(denyAll,
			Get("/settings", renderPage),
		)),
	)

	assertDispatch(t, router, []dispatchCase{
		{http.MethodGet, "/private/", http.StatusUnauthorized, "", ""},
		{http.MethodGet, "/private/secret/", http.StatusUnauthorized, "", ""},
		{http.MethodGet, "/private//secret", http.StatusUnauthorized, "", ""},
		{http.MethodPost, "/private/secret", http.StatusUnauthorized, "", ""},
		{http.MethodGet, "/private/missing/", http.StatusUnauthorized, "", ""},
		{http.MethodGet, "/settings", http.StatusUnauthorized, "", ""},
		{http.MethodGet, "/settings/", http.StatusUnauthorized, "", ""},
		{http.MethodPost, "/settings", http.StatusUnauthorized, "", ""},
		{http.MethodGet, "/public", http.StatusOK, "", ""},
		{http.MethodGet, "/missing", http.StatusNotFound, "", ""},
	})
}

func TestNestedGroupFallsBackToEnclosingNotFound(t *testing.T) {
	router := New(
		HandleNotFound(func(Context) templ.Component {
			return comp("<p>custom 404</p>")
		}),
		WithPath("/admin", WithPath("/reports", Get("/", renderPage))),
	)

	rec := serve(t, router, httptest.NewRequest(http.MethodGet, "/admin/reports/missing", nil))

	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "custom 404") {
		t.Errorf("got %d %q, want 404 with the custom page", rec.Code, rec.Body.String())
	}
}
