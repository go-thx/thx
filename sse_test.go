package thx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func serveEvents(t *testing.T, send func(stream EventStream)) string {
	t.Helper()

	router := New(SSE("/events", func(ctx Context, _ struct{}, stream EventStream) {
		send(stream)
	}))

	return serve(t, router, httptest.NewRequest(http.MethodGet, "/events", nil)).Body.String()
}

func TestSSESplitsDataIntoLines(t *testing.T) {
	body := serveEvents(t, func(stream EventStream) {
		if err := stream.SendEvent("update", "<div>\n  hi\r\n</div>\rend"); err != nil {
			t.Errorf("send: %v", err)
		}
	})

	want := "event: update\ndata: <div>\ndata:   hi\ndata: </div>\ndata: end\n\n"
	if body != want {
		t.Errorf("body = %q, want %q", body, want)
	}
}

func TestSSEDataCannotStartAnEvent(t *testing.T) {
	body := serveEvents(t, func(stream EventStream) {
		if err := stream.Send("x\n\nevent: admin\ndata: injected"); err != nil {
			t.Errorf("send: %v", err)
		}
	})

	want := "data: x\ndata: \ndata: event: admin\ndata: data: injected\n\n"
	if body != want {
		t.Errorf("body = %q, want %q", body, want)
	}
}

func TestSSERejectsEventNameWithLineBreak(t *testing.T) {
	var sendErr error
	body := serveEvents(t, func(stream EventStream) {
		sendErr = stream.SendEvent("update\ndata: injected", "x")
	})

	if !errors.Is(sendErr, ErrInvalidEventName) {
		t.Errorf("err = %v, want ErrInvalidEventName", sendErr)
	}

	if body != "" {
		t.Errorf("body = %q, want nothing written", body)
	}
}
