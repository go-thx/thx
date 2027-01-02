package thx

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type noteInput struct {
	Note string `thx:"note" json:"note"`
}

func postNote(ctx Context, _ struct{}, input noteInput) Result {
	return Render(ctx, comp("<p>"+input.Note+"</p>"))
}

type bodyRequest struct {
	contentType string
	body        []byte
}

func jsonBody(size int) bodyRequest {
	return bodyRequest{
		contentType: "application/json",
		body:        []byte(`{"note":"` + strings.Repeat("x", size) + `"}`),
	}
}

func urlEncodedBody(size int) bodyRequest {
	return bodyRequest{
		contentType: "application/x-www-form-urlencoded",
		body:        []byte("note=" + strings.Repeat("x", size)),
	}
}

func multipartBody(t *testing.T, size int) bodyRequest {
	t.Helper()

	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)

	file, err := writer.CreateFormFile("upload", "big.bin")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}

	if _, err := file.Write(bytes.Repeat([]byte("x"), size)); err != nil {
		t.Fatalf("write form file: %v", err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	return bodyRequest{contentType: writer.FormDataContentType(), body: buffer.Bytes()}
}

func postBody(t *testing.T, router http.Handler, target string, request bodyRequest) int {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, target, bytes.NewReader(request.body))
	req.Header.Set("Content-Type", request.contentType)

	return serve(t, router, req).Code
}

func TestDefaultBodyLimit(t *testing.T) {
	router := New(Post("/notes", postNote))
	oversized := int(DefaultBodyLimit)

	tests := map[string]bodyRequest{
		"json":        jsonBody(oversized),
		"url-encoded": urlEncodedBody(oversized),
		"multipart":   multipartBody(t, oversized),
	}

	for name, request := range tests {
		t.Run(name, func(t *testing.T) {
			if status := postBody(t, router, "/notes", request); status != http.StatusRequestEntityTooLarge {
				t.Errorf("status = %d, want %d", status, http.StatusRequestEntityTooLarge)
			}
		})
	}

	if status := postBody(t, router, "/notes", jsonBody(1024)); status != http.StatusOK {
		t.Errorf("small body: status = %d, want %d", status, http.StatusOK)
	}
}

func TestWithBodyLimitScopesRoutes(t *testing.T) {
	router := New(
		WithBodyLimit(64, Post("/small", postNote)),
		WithPath("/uploads", WithBodyLimit(2*DefaultBodyLimit, Post("/", postNote))),
		WithBodyLimit(0, Post("/unlimited", postNote)),
		Post("/default", postNote),
	)

	tests := []struct {
		target     string
		size       int
		wantStatus int
	}{
		{target: "/small", size: 100, wantStatus: http.StatusRequestEntityTooLarge},
		{target: "/small", size: 10, wantStatus: http.StatusOK},
		{target: "/uploads", size: int(DefaultBodyLimit) + 1024, wantStatus: http.StatusOK},
		{target: "/unlimited", size: int(2 * DefaultBodyLimit), wantStatus: http.StatusOK},
		{target: "/default", size: 100, wantStatus: http.StatusOK},
	}

	for _, test := range tests {
		if status := postBody(t, router, test.target, urlEncodedBody(test.size)); status != test.wantStatus {
			t.Errorf("%s with %d bytes: status = %d, want %d", test.target, test.size, status, test.wantStatus)
		}
	}
}
