package thx

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	urlpath "path"
	"reflect"
	"runtime/debug"
	"strings"

	"github.com/a-h/templ"
	"github.com/go-thx/thx/internal"
)

// handlePanic recovers from panics during request handling, logs the
// error with the stack trace, and invokes the router's error handler if set.
// It re-panics on http.ErrAbortHandler to preserve hijack semantics.
func handlePanic(ctx Context, path string, router *Router, res http.ResponseWriter, req *http.Request) {
	reason := recover()
	if reason == nil {
		return
	}

	if err, ok := reason.(error); ok && errors.Is(err, http.ErrAbortHandler) {
		panic(reason)
	}

	slog.ErrorContext(req.Context(), "Recovered from panic.",
		"path", path,
		"reason", reason,
		"stack", string(debug.Stack()),
	)

	if req.Header.Get("Connection") == "Upgrade" {
		return
	}

	res.WriteHeader(http.StatusInternalServerError)

	if router.errorHandler != nil {
		reasonErr, ok := reason.(error)
		if !ok {
			reasonErr = fmt.Errorf("panic: %v", reason)
		}

		router.errorHandler(ctx, res, req, reasonErr)
	}
}

var (
	queryDecoder = newQueryDecoder()
	formDecoder  = newDecoder()
)

// newQueryDecoder creates a decoder configured to ignore unknown query keys.
func newQueryDecoder() *decoder {
	d := newDecoder()
	d.ignoreUnknownKeys(true)
	return d
}

// handleBadRequest reports a failed request decode and delegates to the
// router's error handler. A malformed request is the client's fault (400), an
// undecodable target struct is the handler's (500). target names what was
// decoded into which type, for the debug output.
func handleBadRequest(ctx Context, err error, target string, req *http.Request, res http.ResponseWriter, router *Router) {
	status := decodeErrorStatus(err)

	var decErr *DecodeError
	if errors.As(err, &decErr) {
		slog.WarnContext(req.Context(), "Failed to decode request.",
			"path", req.URL.Path,
			"kind", string(decErr.Kind),
			"key", decErr.Key,
			"status", status,
			"error", err,
		)
	}

	if router.debug {
		message := decodeErrorMessage(target, err)
		debugTraceFrom(ctx).recordDecodeError(message)

		if router.errorHandler == nil {
			writeDecodeErrorBody(res, status, message)
			return
		}
	}

	res.WriteHeader(status)

	if router.errorHandler != nil {
		router.errorHandler(ctx, res, req, err)
	}
}

// decodeErrorStatus maps a decode failure to its status: a body over the
// route's limit is 413, an undecodable target struct the handler's fault (500),
// anything else a malformed request (400).
func decodeErrorStatus(err error) int {
	var tooLarge *http.MaxBytesError

	switch {
	case errors.As(err, &tooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, ErrInvalidTarget):
		return http.StatusInternalServerError
	default:
		return http.StatusBadRequest
	}
}

// writeDecodeErrorBody answers a failed decode on a debug route that has no
// error page with the reason, instead of an empty body.
func writeDecodeErrorBody(res http.ResponseWriter, status int, message string) {
	res.Header().Set("Content-Type", "text/plain; charset=utf-8")
	res.WriteHeader(status)
	_, _ = fmt.Fprintln(res, message)
}

// decodeTarget names what a decode reads into, e.g. "form into web.LoginInput".
func decodeTarget[T any](source string) string {
	return source + " into " + reflect.TypeFor[T]().String()
}

// decodeQuery decodes URL query parameters into the typed struct Q.
// For HTMX requests, it also merges query params from HX-Current-URL as a fallback.
func decodeQuery[Q any](ctx Context, req *http.Request, res http.ResponseWriter, router *Router) (Q, bool) {
	var queryData Q

	query := req.URL.Query()

	// For HTMX requests, merge query params from HX-Current-URL as fallback.
	// The XHR URL may differ from the browser's address bar.
	if req.Header.Get("HX-Request") == "true" {
		if hxURL := req.Header.Get("HX-Current-URL"); hxURL != "" {
			if parsed, err := url.Parse(hxURL); err == nil {
				for key, values := range parsed.Query() {
					if _, exists := query[key]; !exists {
						query[key] = values
					}
				}
			}
		}
	}

	if err := queryDecoder.decode(&queryData, query); err != nil {
		handleBadRequest(ctx, err, decodeTarget[Q]("query"), req, res, router)
		return queryData, false
	}

	return queryData, true
}

// routePath joins the base prefix and the route path, normalizing
// the root path "/" to "/{$}" for exact matching on the ServeMux.
func routePath(base, path string) string {
	p := urlpath.Join(base, path)
	if p == "/" {
		return "/{$}"
	}
	return p
}

// route is the core route implementation for all HTTP methods.
// Q is the query parameter type, I is the request body input type.
type route[Q, I any] struct {
	method     string
	path       string
	getHandler getHandler[Q]
	handler    handler[Q, I]
}

// decodeForm decodes the request body into the typed struct I.
// Supports JSON, multipart form data, and URL-encoded form bodies.
func decodeForm[I any](ctx Context, req *http.Request, res http.ResponseWriter, router *Router) (I, bool) {
	var in I

	ct := req.Header.Get("Content-Type")
	if ct == "application/json" || strings.HasPrefix(ct, "application/json;") {
		if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
			handleBadRequest(ctx, err, decodeTarget[I]("JSON body"), req, res, router)
			return in, false
		}

		return in, true
	}

	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := req.ParseMultipartForm(32 << 20); err != nil {
			handleBadRequest(ctx, err, decodeTarget[I]("form"), req, res, router)
			return in, false
		}
	} else {
		if err := req.ParseForm(); err != nil {
			handleBadRequest(ctx, err, decodeTarget[I]("form"), req, res, router)
			return in, false
		}
	}

	if err := formDecoder.decode(&in, req.PostForm); err != nil {
		handleBadRequest(ctx, err, decodeTarget[I]("form"), req, res, router)
		return in, false
	}

	return in, true
}

// applyLayouts wraps the component with all layouts unless the context
// opted out via WithoutLayouts — except on HTMX history restore, where
// the full page is always rendered to avoid restoring a bare fragment.
func applyLayouts(ctx internal.Context, comp templ.Component, layouts []Layout) templ.Component {
	mode := renderModeOf(ctx)
	if mode.isPartial() {
		debugTraceFrom(ctx).recordRender(mode, 0)
		return comp
	}

	debugTraceFrom(ctx).recordRender(mode, len(layouts))

	for _, layout := range layouts {
		comp = layout(comp)
	}
	return comp
}

// writeResult writes the Result to the response, returning 500 on error.
func writeResult(res http.ResponseWriter, result Result) {
	if result == nil {
		return
	}
	if err := result.WriteResult(res); err != nil {
		res.WriteHeader(http.StatusInternalServerError)
	}
}

// respond runs the handler and writes its result, timing both for debug
// routes. Everything before it counts as decoding.
func respond(res http.ResponseWriter, trace *debugTrace, handle func() Result) {
	trace.endPhase(phaseDecode)

	result := handle()
	trace.endPhase(phaseHandler)

	writeResult(res, result)
	trace.endPhase(phaseRender)
}

// Apply registers the route on the router's mux with query/form decoding,
// HTMX partial rendering, layout application, and panic recovery.
func (r *route[Q, I]) Apply(router *Router) {
	path := routePath(router.path, r.path)

	queryDecoder.warm(reflect.TypeFor[Q]())
	if r.getHandler == nil {
		formDecoder.warm(reflect.TypeFor[I]())
	}

	router.handleRoute(r.method+" "+path, http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		if !router.debug {
			r.serve(router, path, res, req, nil)
			return
		}

		trace := newDebugTrace(r.method + " " + router.fullPath(r.path))
		buffered := newBufferedResponse(res)

		r.serve(router, path, buffered, req, trace)

		if err := buffered.flush(trace); err != nil {
			slog.ErrorContext(req.Context(), "Failed to write debug response.",
				"path", path,
				"error", err,
			)
		}
	}))
}

// serve handles one request: decoding, the handler, and rendering its
// result. trace is nil unless the route is in a WithDebug scope.
func (r *route[Q, I]) serve(router *Router, path string, res http.ResponseWriter, req *http.Request, trace *debugTrace) {
	// One context per request: the decoders, the handler, and both error
	// paths share it, so values set along the way (flash consumption, auth)
	// stay visible to the error page.
	router.limitBody(res, req)
	ctx := internal.NewContext(req, res)
	ctx.SetValue(layoutsKey{}, router.layouts)
	if router.flashOOB != nil {
		ctx.SetValue(flashOOBKey{}, router.flashOOB)
	}
	if trace != nil {
		ctx.SetValue(debugTraceKey{}, trace)
	}

	defer handlePanic(ctx, path, router, res, req)
	defer func() {
		if req.MultipartForm != nil {
			if err := req.MultipartForm.RemoveAll(); err != nil {
				slog.ErrorContext(req.Context(), "Failed to remove multipart temp files.",
					"path", path,
					"error", err,
				)
			}
		}
	}()

	queryData, ok := decodeQuery[Q](ctx, req, res, router)
	if !ok {
		return
	}

	htmx := ctx.HTMX()
	if htmx.IsRequest() {
		res.Header().Add("Vary", "HX-Request, HX-Request-Type")

		if htmx.IsPartial() {
			ctx.WithoutLayouts()
		}
	}

	if r.getHandler != nil {
		respond(res, trace, func() Result {
			return r.getHandler(ctx, queryData)
		})
		return
	}

	in, ok := decodeForm[I](ctx, req, res, router)
	if !ok {
		return
	}

	respond(res, trace, func() Result {
		return r.handler(ctx, queryData, in)
	})
}

// Layout wraps a templ component with surrounding markup (e.g. a page shell).
// Layouts nest innermost-first: the first layout in the slice wraps the
// component directly, and each subsequent layout wraps the previous result.
type Layout func(templ.Component) templ.Component

type wrapper func(*Router)

func (w wrapper) Apply(router *Router) {
	w(router)
}

// use returns a Route that registers middleware on the router.
// Multiple middleware are chained in registration order.
func use(mw func(http.Handler) http.Handler) Route {
	return wrapper(func(r *Router) {
		if r.middleware != nil {
			prev := r.middleware
			r.middleware = func(h http.Handler) http.Handler {
				return prev(mw(h))
			}
		} else {
			r.middleware = mw
		}
	})
}

// WithMiddleware wraps the given routes with an HTTP middleware.
// The middleware sees the original request before any route-level processing.
func WithMiddleware(mw func(http.Handler) http.Handler, routes ...Route) Routes {
	out := make(Routes, 0, len(routes)+1)
	out = append(out, use(mw))
	out = append(out, routes...)
	return out
}

// Chain composes multiple middleware into a single middleware.
// Middleware are applied in the order given: the first middleware
// in the list is the outermost wrapper.
func Chain(mws ...func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		for i := len(mws) - 1; i >= 0; i-- {
			h = mws[i](h)
		}
		return h
	}
}

// WithPath groups routes under a URL path prefix. A sub-mux is created
// so that the grouped routes share middleware and not-found handling.
// The group's middleware runs before its routes are matched, so a guard
// decides before a client learns whether a route exists.
func WithPath(path string, routes ...Route) Routes {
	return Routes{wrapper(func(r *Router) {
		prefix := urlpath.Join("/", r.path, path)
		group := r.group(prefix)

		for _, route := range routes {
			route.Apply(group)
		}

		inner := group.muxHandler()

		if prefix == "/" {
			r.mountAtRoot(group, inner)
			return
		}

		r.mountAtPrefix(prefix, group, inner)
	})}
}

// group returns a router with its own mux for a WithPath group at prefix.
func (r *Router) group(prefix string) *Router {
	return &Router{
		Mux:            http.NewServeMux(),
		registry:       newMuxRegistry(),
		mountPath:      urlpath.Join(r.mountPath, prefix),
		layouts:        r.layouts,
		flashOOB:       r.flashOOB,
		debug:          r.debug,
		bodyLimit:      r.bodyLimit,
		errorHandler:   r.errorHandler,
		parentNotFound: r.resolveNotFound,
	}
}

// mountAtPrefix dispatches everything under prefix to the group's mux, with
// the prefix stripped.
func (r *Router) mountAtPrefix(prefix string, group *Router, inner http.Handler) {
	// Middleware wraps outside StripPrefix — sees original request paths
	subtreeHandler := group.withMiddleware(http.StripPrefix(prefix, inner))

	// Exact prefix: rewrite to "/" then route via sub-mux
	exactHandler := group.withMiddleware(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		inner.ServeHTTP(res, withPath(req, "/"))
	}))

	r.handleMount(prefix+"/", subtreeHandler)
	r.handleMount(prefix, exactHandler)
}

// mountAtRoot mounts a group without a prefix. A catch-all "/" would hide the
// routes of the enclosing level, so each path of the group is mounted on its
// own. The paths are mounted without their method: the group's mux matches
// it, after the group's middleware ran.
func (r *Router) mountAtRoot(group *Router, inner http.Handler) {
	handler := group.withMiddleware(inner)

	isMounted := map[string]bool{}
	for _, pattern := range group.registry.patterns {
		path := patternPath(pattern)
		if isMounted[path] {
			continue
		}

		isMounted[path] = true
		r.handleMount(path, handler)
	}
}

// WithLayout wraps all given routes with an additional layout.
// The new layout becomes the innermost wrapper, closest to the
// rendered component. Layouts from parent scopes remain outermost.
func WithLayout(layout Layout, routes ...Route) Routes {
	return Routes{wrapper(func(r *Router) {
		inner := r.scope()
		inner.layouts = append([]Layout{layout}, r.layouts...)

		for _, route := range routes {
			route.Apply(inner)
		}

		r.adopt(inner)
	})}
}

type getHandler[Q any] func(Context, Q) Result

type handler[Q, I any] func(Context, Q, I) Result

// Routes is an ordered collection of Route values that applies as a group.
type Routes []Route

// Apply registers all routes in the collection on the given router.
func (r Routes) Apply(router *Router) {
	for _, route := range r {
		route.Apply(router)
	}
}

// HandleNotFound registers a custom 404 page rendered with the given component.
// The component receives the request context so it can access path values,
// HTMX state, etc.
func HandleNotFound(comp func(Context) templ.Component) Route {
	return &notFound{comp: comp}
}

type notFound struct {
	comp func(Context) templ.Component
}

// Apply sets the router's not-found handler to render the component with layouts.
func (n *notFound) Apply(router *Router) {
	router.notFoundHandler = func(res http.ResponseWriter, req *http.Request) {
		ctx := internal.NewContext(req, res)

		res.WriteHeader(http.StatusNotFound)

		if err := applyLayouts(ctx, n.comp(ctx), router.layouts).Render(ctx, res); err != nil {
			res.WriteHeader(http.StatusInternalServerError)
		}
	}
}

// HandleInternalError registers a custom error page rendered when a handler
// panics or returns an error. The component receives the request context.
func HandleInternalError(comp func(Context) templ.Component) Route {
	return &internalError{comp: comp}
}

type internalError struct {
	comp func(Context) templ.Component
}

// Apply sets the router's error handler to render the component with layouts.
func (i *internalError) Apply(router *Router) {
	router.errorHandler = func(ctx Context, res http.ResponseWriter, req *http.Request, err error) {
		if err := applyLayouts(ctx, i.comp(ctx), router.layouts).Render(ctx, res); err != nil {
			res.WriteHeader(http.StatusInternalServerError)
		}
	}
}
