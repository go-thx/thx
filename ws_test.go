package thx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func webSocketRequest(origin string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "http://app.test/ws", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	req.Header.Set("Origin", origin)

	return req
}

func TestWSRejectsCrossOriginByDefault(t *testing.T) {
	router := New(WS("/ws", func(ctx Context, _ struct{}, conn *WSConn) {}))

	if rec := serve(t, router, webSocketRequest("https://evil.test")); rec.Code != http.StatusForbidden {
		t.Errorf("cross-origin status = %d, want 403", rec.Code)
	}

	if rec := serve(t, router, webSocketRequest("http://app.test")); rec.Code == http.StatusForbidden {
		t.Errorf("same-origin request was rejected with 403")
	}
}
