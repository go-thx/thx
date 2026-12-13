package mw

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/go-thx/thx"
)

var testCSRFKey = []byte("test-csrf-key")

const testCSRFSecret = "test-secret"

type loginForm struct {
	Email string `thx:"email"`
}

// TestCSRFFieldIsNotDecoded posts forms through the middleware into a route
// whose input type has no CSRF field. The form decoder rejects unknown keys,
// so the token field must not reach it.
func TestCSRFFieldIsNotDecoded(t *testing.T) {
	handler := thx.New(thx.WithMiddleware(CSRF(testCSRFKey),
		thx.Post("/login", func(_ thx.Context, _ struct{}, form loginForm) thx.Result {
			return thx.Status(http.StatusOK).Raw(form.Email)
		}),
	))

	token := computeToken(testCSRFKey, testCSRFSecret)

	tests := []struct {
		name    string
		request *http.Request
	}{
		{name: "token in form field", request: urlencodedRequest(token, "")},
		{name: "token in header and form field", request: urlencodedRequest(token, token)},
		{name: "token in multipart field", request: multipartRequest(t, token)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, test.request)

			if recorder.Code != http.StatusOK || recorder.Body.String() != "a@example.com" {
				t.Errorf("got %d %q, want 200 \"a@example.com\"", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestCSRFRejectsWrongToken(t *testing.T) {
	handler := CSRF(testCSRFKey)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, urlencodedRequest("wrong", ""))

	if recorder.Code != http.StatusForbidden {
		t.Errorf("got %d, want 403", recorder.Code)
	}
}

// TestCSRFRejectsMalformedBody sends the token in the header, so only the
// body parse can stop a malformed body before the handler decodes it.
func TestCSRFRejectsMalformedBody(t *testing.T) {
	handler := CSRF(testCSRFKey)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))

	token := computeToken(testCSRFKey, testCSRFSecret)

	tests := []struct {
		name        string
		contentType string
		body        string
		wantStatus  int
	}{
		{name: "malformed form body", contentType: "application/x-www-form-urlencoded", body: "email=%zz", wantStatus: http.StatusBadRequest},
		{name: "json body", contentType: "application/json", body: `{"email":"a@example.com"}`, wantStatus: http.StatusOK},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			request.Header.Set(csrfHeaderName, token)
			request.AddCookie(&http.Cookie{Name: csrfCookieName, Value: testCSRFSecret})

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Errorf("got %d, want %d", recorder.Code, test.wantStatus)
			}
		})
	}
}

func urlencodedRequest(fieldToken, headerToken string) *http.Request {
	form := url.Values{"email": {"a@example.com"}, csrfFieldName: {fieldToken}}

	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(&http.Cookie{Name: csrfCookieName, Value: testCSRFSecret})

	if headerToken != "" {
		request.Header.Set(csrfHeaderName, headerToken)
	}

	return request
}

func multipartRequest(t *testing.T, fieldToken string) *http.Request {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	for name, value := range map[string]string{"email": "a@example.com", csrfFieldName: fieldToken} {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatalf("write multipart field %s: %v", name, err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart body: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/login", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.AddCookie(&http.Cookie{Name: csrfCookieName, Value: testCSRFSecret})

	return request
}
