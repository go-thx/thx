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
	layouts         []Layout
	flashOOB        *flashOOBConfig
	debug           bool
	middleware      func(http.Handler) http.Handler
	errorHandler    func(Context, http.ResponseWriter, *http.Request, error)
	notFoundHandler func(http.ResponseWriter, *http.Request)
}

// New creates an http.Handler from the given routes.
// It builds an http.ServeMux, applies all routes, and wraps the
// result with any top-level middleware and not-found handling.
func New(routes ...Route) http.Handler {
	mux := http.NewServeMux()

	router := &Router{
		Mux:             mux,
		notFoundHandler: http.NotFound,
	}

	for _, route := range routes {
		route.Apply(router)
	}

	handler := wrapMux(mux, func() func(http.ResponseWriter, *http.Request) {
		return router.notFoundHandler
	})

	if router.middleware != nil {
		handler = router.middleware(handler)
	}

	return handler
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

// fullPath returns the path of a route as the client requests it, including
// the prefixes of every enclosing WithPath.
func (r *Router) fullPath(path string) string {
	return urlpath.Join("/", r.mountPath, r.path, path)
}
