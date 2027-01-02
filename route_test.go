package thx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGroupTrailingSlashRedirectKeepsMethod(t *testing.T) {
	router := New(WithPath("/admin", Get("/", renderPage)))

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := serve(t, router, httptest.NewRequest(method, "/admin/?page=2", nil))

		if rec.Code != http.StatusPermanentRedirect {
			t.Errorf("%s: status = %d, want %d", method, rec.Code, http.StatusPermanentRedirect)
		}

		assertHeader(t, rec, "Location", "/admin?page=2")
	}
}
