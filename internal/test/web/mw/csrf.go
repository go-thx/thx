package mw

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
)

type csrfTokenKey struct{}

const (
	csrfCookieName = "__csrf"
	csrfFieldName  = "_csrf"
	csrfHeaderName = "X-CSRF-Token"

	// maxFormMemory matches the limit thx uses when decoding multipart forms.
	maxFormMemory = 32 << 20
)

// CSRF protects against cross-site request forgery. It generates a per-session
// secret stored in an HttpOnly cookie and derives a request token from it.
// State-changing methods (POST, PUT, PATCH, DELETE) must include the token
// as a form field (_csrf) or header (X-CSRF-Token).
func CSRF(key []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			secret := getOrCreateSecret(w, r)
			token := computeToken(key, secret)

			ctx := context.WithValue(r.Context(), csrfTokenKey{}, token)
			r = r.WithContext(ctx)

			if requiresValidation(r.Method) {
				err := parseBody(r)
				defer removeUploads(r)

				if err != nil {
					http.Error(w, "malformed request body", http.StatusBadRequest)
					return
				}

				if !hmac.Equal([]byte(submittedToken(r)), []byte(token)) {
					http.Error(w, "CSRF token mismatch", http.StatusForbidden)
					return
				}

				removeTokenField(r)
			}

			next.ServeHTTP(w, r)
		})
	}
}

// GetCSRFToken returns the CSRF token from the context, or "" if absent.
// Use this to embed the token in forms or set it as a meta tag.
func GetCSRFToken(ctx context.Context) string {
	if t, ok := ctx.Value(csrfTokenKey{}).(string); ok {
		return t
	}
	return ""
}

// CSRFFieldName returns the expected form field name for the CSRF token.
func CSRFFieldName() string {
	return csrfFieldName
}

// CSRFHeaderName returns the expected header name for the CSRF token.
func CSRFHeaderName() string {
	return csrfHeaderName
}

// parseBody parses URL-encoded and multipart bodies alike. Bodies of other
// content types, such as JSON, are left to the handler.
func parseBody(r *http.Request) error {
	// ParseMultipartForm reports ErrNotMultipart in place of a URL-encoded
	// parse error, so that one is checked first.
	if err := r.ParseForm(); err != nil {
		return err
	}

	err := r.ParseMultipartForm(maxFormMemory)
	if errors.Is(err, http.ErrNotMultipart) {
		return nil
	}

	return err
}

// removeUploads deletes the temp files of a parsed multipart body. The parse
// result lives on this middleware's copy of the request, which net/http does
// not clean up, and no route does when the request is rejected or unrouted.
func removeUploads(r *http.Request) {
	if r.MultipartForm == nil {
		return
	}

	_ = r.MultipartForm.RemoveAll()
}

// submittedToken reads the token from the header, or else from the body's
// form field.
func submittedToken(r *http.Request) string {
	if token := r.Header.Get(csrfHeaderName); token != "" {
		return token
	}

	return r.PostForm.Get(csrfFieldName)
}

// removeTokenField drops the validated token field, so handlers whose input
// type does not declare it still decode: thx rejects unknown form keys.
func removeTokenField(r *http.Request) {
	r.PostForm.Del(csrfFieldName)
	r.Form.Del(csrfFieldName)

	if r.MultipartForm != nil {
		delete(r.MultipartForm.Value, csrfFieldName)
	}
}

func getOrCreateSecret(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(csrfCookieName); err == nil && c.Value != "" {
		return c.Value
	}

	b := make([]byte, 32)
	_, _ = rand.Read(b)
	secret := base64.RawURLEncoding.EncodeToString(b)

	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    secret,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil,
	})

	return secret
}

func computeToken(key []byte, secret string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(secret))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func requiresValidation(method string) bool {
	return method == http.MethodPost ||
		method == http.MethodPut ||
		method == http.MethodPatch ||
		method == http.MethodDelete
}
