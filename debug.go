package thx

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-thx/thx/internal"
)

// Response headers set on the routes of a WithDebug scope.
const (
	DebugRouteHeader       = "X-Thx-Route"
	DebugRenderHeader      = "X-Thx-Render"
	DebugLayoutsHeader     = "X-Thx-Layouts"
	DebugCacheHeader       = "X-Thx-Cache"
	DebugDecodeErrorHeader = "X-Thx-Decode-Error"
	serverTimingHeader     = "Server-Timing"
)

// WithDebug exposes how thx handled each request of the given routes, for
// inspection in the browser's network panel. When enabled is false, the
// routes apply unchanged.
//
//	thx.WithDebug(cfg.Debug,
//	    app.Routes(),
//	)
//
// Every response of a debug route carries:
//
//   - X-Thx-Route: the matched route, e.g. "GET /users/{id}"
//   - X-Thx-Render: how HTML was rendered — "full", "full (boosted)",
//     "full (history-restore)", "partial (htmx)" or "partial"
//   - X-Thx-Layouts: the number of layouts wrapped around the component
//   - X-Thx-Cache: "hit", "miss", "stale" or "error" for CachedPartial results
//   - X-Thx-Decode-Error: why the query or body could not be decoded
//   - Server-Timing: time spent decoding, in the handler, and rendering
//
// A failed decode without a HandleInternalError page also answers with the
// decode error as a plain-text body instead of an empty one.
//
// To set the headers after rendering, debug routes buffer their response
// instead of streaming it. SSE and WebSocket routes keep streaming and only
// get X-Thx-Route. The headers reveal route patterns and type names, so
// never enable debug in production.
func WithDebug(enabled bool, routes ...Route) Routes {
	return Routes{wrapper(func(r *Router) {
		inner := r.scope()
		inner.debug = r.debug || enabled

		for _, route := range routes {
			route.Apply(inner)
		}

		r.adopt(inner)
	})}
}

// setDebugRoute marks a streaming response with its route. Streaming routes
// cannot be buffered, so this is the only debug header they get.
func setDebugRoute(router *Router, res http.ResponseWriter, method, path string) {
	if !router.debug {
		return
	}

	res.Header().Set(DebugRouteHeader, method+" "+router.fullPath(path))
}

// renderMode names how a component was rendered, as reported in
// X-Thx-Render.
type renderMode string

const (
	renderFull           renderMode = "full"
	renderBoosted        renderMode = "full (boosted)"
	renderHistoryRestore renderMode = "full (history-restore)"
	renderPartialHTMX    renderMode = "partial (htmx)"
	renderPartial        renderMode = "partial"
)

// renderModeOf decides whether a component renders with its layouts. HTMX
// history restores always get the full page, so a bare fragment is never
// restored.
func renderModeOf(ctx internal.Context) renderMode {
	hx := ctx.HTMX()

	switch {
	case hx.IsRequest() && hx.IsHistoryRestoreRequest():
		return renderHistoryRestore
	case !ctx.IsWithoutLayouts() && hx.IsBoosted():
		return renderBoosted
	case !ctx.IsWithoutLayouts():
		return renderFull
	case hx.IsRequest() && hx.IsPartial():
		return renderPartialHTMX
	default:
		return renderPartial
	}
}

func (m renderMode) isPartial() bool {
	return m == renderPartialHTMX || m == renderPartial
}

// cacheStatus reports how CachedPartial answered, as reported in
// X-Thx-Cache.
type cacheStatus string

const (
	cacheHit   cacheStatus = "hit"
	cacheMiss  cacheStatus = "miss"
	cacheStale cacheStatus = "stale"
	cacheError cacheStatus = "error"
)

// Request phases reported in Server-Timing.
const (
	phaseDecode  = "decode"
	phaseHandler = "handler"
	phaseRender  = "render"
)

type debugTraceKey struct{}

// debugTrace collects what thx did while handling one debug request. Its
// methods are no-ops on a nil trace, so call sites need no debug check.
type debugTrace struct {
	route       string
	render      renderMode
	layouts     int
	cache       cacheStatus
	decodeError string
	phases      []timedPhase
	phaseStart  time.Time
}

type timedPhase struct {
	name     string
	duration time.Duration
}

func newDebugTrace(route string) *debugTrace {
	return &debugTrace{
		route:      route,
		phaseStart: time.Now(),
	}
}

// debugTraceFrom returns the trace of a debug request, or nil.
func debugTraceFrom(ctx context.Context) *debugTrace {
	trace, _ := ctx.Value(debugTraceKey{}).(*debugTrace)

	return trace
}

// endPhase records the time since the previous phase ended.
func (t *debugTrace) endPhase(name string) {
	if t == nil {
		return
	}

	now := time.Now()
	t.phases = append(t.phases, timedPhase{name: name, duration: now.Sub(t.phaseStart)})
	t.phaseStart = now
}

func (t *debugTrace) recordRender(mode renderMode, layouts int) {
	if t == nil {
		return
	}

	t.render = mode
	t.layouts = layouts
}

func (t *debugTrace) recordCache(status cacheStatus) {
	if t == nil {
		return
	}

	t.cache = status
}

func (t *debugTrace) recordDecodeError(message string) {
	if t == nil {
		return
	}

	t.decodeError = message
}

// writeHeaders sets the debug headers for everything the trace recorded.
func (t *debugTrace) writeHeaders(header http.Header) {
	header.Set(DebugRouteHeader, t.route)

	if t.render != "" {
		header.Set(DebugRenderHeader, string(t.render))
		header.Set(DebugLayoutsHeader, strconv.Itoa(t.layouts))
	}

	if t.cache != "" {
		header.Set(DebugCacheHeader, string(t.cache))
	}

	if t.decodeError != "" {
		header.Set(DebugDecodeErrorHeader, t.decodeError)
	}

	if len(t.phases) > 0 {
		header.Add(serverTimingHeader, t.serverTiming())
	}
}

// serverTiming formats the phases as a Server-Timing value in milliseconds.
func (t *debugTrace) serverTiming() string {
	metrics := make([]string, len(t.phases))
	for index, phase := range t.phases {
		milliseconds := float64(phase.duration.Microseconds()) / 1000
		metrics[index] = fmt.Sprintf("%s;dur=%.2f", phase.name, milliseconds)
	}

	return strings.Join(metrics, ", ")
}

// decodeErrorMessage describes a failed decode on a single line, naming
// what was decoded into which type.
func decodeErrorMessage(target string, err error) string {
	message := fmt.Sprintf("decode %s: %v", target, err)

	return strings.Join(strings.Fields(message), " ")
}

// bufferedResponse holds back a response until the request is done, so
// headers describing the whole request can still be set before the body.
// Headers changed after the status was written are dropped, as they are on a
// streamed response.
type bufferedResponse struct {
	res         http.ResponseWriter
	status      int
	wroteHeader bool
	sentHeader  http.Header
	body        bytes.Buffer
}

func newBufferedResponse(res http.ResponseWriter) *bufferedResponse {
	return &bufferedResponse{res: res}
}

func (b *bufferedResponse) Header() http.Header {
	return b.res.Header()
}

func (b *bufferedResponse) WriteHeader(status int) {
	if b.wroteHeader {
		return
	}

	b.wroteHeader = true
	b.status = status
	b.sentHeader = b.res.Header().Clone()
}

func (b *bufferedResponse) Write(data []byte) (int, error) {
	b.WriteHeader(http.StatusOK)

	return b.body.Write(data)
}

// flush sends the buffered response with the trace's headers added.
func (b *bufferedResponse) flush(trace *debugTrace) error {
	header := b.res.Header()
	if b.wroteHeader {
		clear(header)
		maps.Copy(header, b.sentHeader)
	}

	trace.writeHeaders(header)

	status := b.status
	if !b.wroteHeader {
		status = http.StatusOK
	}

	b.res.WriteHeader(status)

	if _, err := b.res.Write(b.body.Bytes()); err != nil {
		return fmt.Errorf("write buffered debug response for %s: %w", trace.route, err)
	}

	return nil
}
