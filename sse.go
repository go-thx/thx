package thx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-thx/thx/internal"
)

// ErrInvalidEventName reports an SSE event name with a line break, which
// would end the event field and let the rest start a field of its own.
var ErrInvalidEventName = errors.New("thx: SSE event name contains a line break")

// sseLineBreaks normalizes every line terminator the SSE format accepts.
var sseLineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n")

type sseHandler[Q any] func(ctx Context, query Q, stream EventStream)

// EventStream provides methods for sending Server-Sent Events to the client.
type EventStream interface {
	// Send writes a data-only SSE message.
	Send(data string) error
	// SendEvent writes an SSE message with a named event type.
	SendEvent(event string, data string) error
	// SendJSON marshals data as JSON and sends it as an SSE data field.
	SendJSON(data any) error
}

// SSE registers a Server-Sent Events route at the given path.
// The handler receives an EventStream for pushing events to the client.
// The connection stays open until the handler returns or the client disconnects.
func SSE[Q any](path string, handler func(ctx Context, query Q, stream EventStream)) Route {
	return &sseRoute[Q]{
		path:    path,
		handler: handler,
	}
}

type sseRoute[Q any] struct {
	path    string
	handler sseHandler[Q]
}

// Apply registers the SSE route on the router's mux as a GET handler
// that sets the appropriate SSE headers and streams events.
func (r *sseRoute[Q]) Apply(router *Router) {
	path := routePath(router.path, r.path)

	router.handleRoute("GET "+path, http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		ctx := internal.NewContext(req, res)

		defer handlePanic(ctx, path, router, res, req)
		setDebugRoute(router, res, http.MethodGet, r.path)

		flusher, ok := res.(http.Flusher)
		if !ok {
			slog.ErrorContext(req.Context(), "ResponseWriter does not support flushing.",
				"path", path,
			)
			res.WriteHeader(http.StatusInternalServerError)
			return
		}

		queryData, ok := decodeQuery[Q](ctx, req, res, router)
		if !ok {
			return
		}

		res.Header().Set("Content-Type", "text/event-stream")
		res.Header().Set("Cache-Control", "no-cache")
		res.Header().Set("Connection", "keep-alive")
		res.WriteHeader(http.StatusOK)
		flusher.Flush()

		stream := &eventStream{
			res:     res,
			flusher: flusher,
		}

		r.handler(ctx, queryData, stream)
	}))
}

type eventStream struct {
	res     http.ResponseWriter
	flusher http.Flusher
}

// Send writes a data-only SSE message and flushes it to the client.
func (s *eventStream) Send(data string) error {
	return s.write("", data)
}

// SendEvent writes an SSE message with a named event type and flushes it.
// An event name containing a line break is rejected with ErrInvalidEventName.
func (s *eventStream) SendEvent(event string, data string) error {
	if strings.ContainsAny(event, "\r\n") {
		return fmt.Errorf("%w: %q", ErrInvalidEventName, event)
	}

	return s.write(event, data)
}

// write sends one event and flushes it. Every line of data gets its own data
// field: the client joins them back with newlines, so multi-line HTML arrives
// whole and no line of data can start a field or an event of its own.
func (s *eventStream) write(event, data string) error {
	var message strings.Builder
	if event != "" {
		message.WriteString("event: " + event + "\n")
	}

	for line := range strings.SplitSeq(sseLineBreaks.Replace(data), "\n") {
		message.WriteString("data: " + line + "\n")
	}

	message.WriteString("\n")

	if _, err := io.WriteString(s.res, message.String()); err != nil {
		return fmt.Errorf("write SSE event: %w", err)
	}

	s.flusher.Flush()

	return nil
}

// SendJSON marshals data as JSON and sends it as an SSE data field.
func (s *eventStream) SendJSON(data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal SSE data: %w", err)
	}
	return s.Send(string(b))
}
