package thx

import (
	"net/http"
	urlpath "path"
)

// Route is the building block for defining HTTP routes.
// Implementations register themselves on a Router via Apply.
type Route interface {
	Apply(*Router)
}

// Router holds the routing state accumulated while applying routes.
// It wraps a standard http.ServeMux and tracks layouts, middleware,
// and error handlers for the current scope.
type Router struct {
	// Mux is the underlying ServeMux. Exposed for direct handler registration.
	Mux *http.ServeMux

	path            string
	mountPath       string
	registry        *muxRegistry
	layouts         []Layout
	flashOOB        *flashOOBConfig
	debug           bool
	bodyLimit       int64
	middleware      func(http.Handler) http.Handler
	errorHandler    func(Context, http.ResponseWriter, *http.Request, error)
	notFoundHandler func(http.ResponseWriter, *http.Request)
	// parentNotFound resolves the not-found handler of the enclosing level,
	// for groups without their own.
	parentNotFound func() func(http.ResponseWriter, *http.Request)
}

// New creates an http.Handler from the given routes.
// It builds an http.ServeMux, applies all routes, and wraps the
// result with any top-level middleware and not-found handling.
func New(routes ...Route) http.Handler {
	mux := http.NewServeMux()

	router := &Router{
		Mux:             mux,
		registry:        newMuxRegistry(),
		bodyLimit:       DefaultBodyLimit,
		notFoundHandler: http.NotFound,
	}

	for _, route := range routes {
		route.Apply(router)
	}

	return router.withMiddleware(canonicalize(router.muxHandler()))
}

// scope returns a child router on the same mux that inherits every setting
// of r. Scope wrappers adjust the copy and apply their routes to it.
func (r *Router) scope() *Router {
	inner := *r

	return &inner
}

// adopt takes over the error handlers and middleware a child scope
// registered, so they keep applying to routes declared after the scope.
func (r *Router) adopt(inner *Router) {
	r.errorHandler = inner.errorHandler
	if inner.notFoundHandler != nil {
		r.notFoundHandler = inner.notFoundHandler
	}
	r.middleware = inner.middleware
}

// resolveNotFound returns the not-found handler for requests no route of r
// matches: its own, else the nearest enclosing level's. It resolves at request
// time, so HandleNotFound applies wherever it appears in its scope.
func (r *Router) resolveNotFound() func(http.ResponseWriter, *http.Request) {
	if r.notFoundHandler != nil {
		return r.notFoundHandler
	}

	if r.parentNotFound != nil {
		return r.parentNotFound()
	}

	return http.NotFound
}

// fullPath returns the path of a route as the client requests it, including
// the prefixes of every enclosing WithPath.
func (r *Router) fullPath(path string) string {
	return urlpath.Join("/", r.mountPath, r.path, path)
}
