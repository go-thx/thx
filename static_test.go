package thx

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestStaticHidesDotfiles(t *testing.T) {
	files := fstest.MapFS{
		"app.js":                      {Data: []byte("app")},
		".env":                        {Data: []byte("SECRET=1")},
		".git/config":                 {Data: []byte("[core]")},
		"nested/.htaccess":            {Data: []byte("deny")},
		".well-known/security.txt":    {Data: []byte("Contact: security")},
		".well-known/.hidden":         {Data: []byte("hidden")},
		"nested/.well-known/file.txt": {Data: []byte("not root")},
	}
	router := New(Static("/assets", files))

	tests := map[string]int{
		"/assets/app.js":                      http.StatusOK,
		"/assets/.well-known/security.txt":    http.StatusOK,
		"/assets/.env":                        http.StatusNotFound,
		"/assets/.git/config":                 http.StatusNotFound,
		"/assets/nested/.htaccess":            http.StatusNotFound,
		"/assets/.well-known/.hidden":         http.StatusNotFound,
		"/assets/nested/.well-known/file.txt": http.StatusNotFound,
	}

	for target, wantStatus := range tests {
		rec := serve(t, router, httptest.NewRequest(http.MethodGet, target, nil))

		if rec.Code != wantStatus {
			t.Errorf("GET %s: status = %d, want %d", target, rec.Code, wantStatus)
		}
	}
}
