package thx

import (
	"net/http"
	"strings"
)

// allowMethods are the methods probed to build the Allow header of a 405.
var allowMethods = []string{
	http.MethodGet,
	http.MethodHead,
	http.MethodPost,
	http.MethodPut,
	http.MethodPatch,
	http.MethodDelete,
	http.MethodOptions,
}

// muxRegistry records what is registered on one mux. Every scope of a Router
// on that mux shares it.
type muxRegistry struct {
	patterns []string
	// mounts holds the patterns that dispatch to the mux of a group rather
	// than serve the request themselves.
	mounts map[string]bool
}

func newMuxRegistry() *muxRegistry {
	return &muxRegistry{mounts: map[string]bool{}}
}

// handleRoute registers a handler that serves requests itself.
func (r *Router) handleRoute(pattern string, handler http.Handler) {
	r.Mux.Handle(pattern, handler)
	r.registry.patterns = append(r.registry.patterns, pattern)
}

// handleMount registers a handler that dispatches to the mux of a group.
func (r *Router) handleMount(pattern string, handler http.Handler) {
	r.handleRoute(pattern, handler)
	r.registry.mounts[pattern] = true
}

// muxHandler dispatches requests to the router's mux. A path with routes for
// other methods answers 405 with an Allow header; any other unmatched request
// gets the not-found handler.
func (r *Router) muxHandler() http.Handler {
	return http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		if marker, isMarked := canonicalMarkerOf(req); isMarked {
			r.serveCanonicalized(res, req, marker)
			return
		}

		if !r.hasRoute(req) {
			r.serveUnmatched(res, req)
			return
		}

		r.Mux.ServeHTTP(res, req)
	})
}

// serveCanonicalized handles a request canonicalize rewrote: groups pass it
// on, so their middleware runs first, and the level holding the route
// redirects to the canonical path. A route that matches the path as written
// serves it instead.
func (r *Router) serveCanonicalized(res http.ResponseWriter, req *http.Request, marker canonicalMarker) {
	if requested, isRouted := r.requestedRoute(req, marker); isRouted {
		r.Mux.ServeHTTP(res, requested)
		return
	}

	_, pattern := r.Mux.Handler(req)

	switch {
	case pattern == "":
		r.serveUnmatched(res, req)
	case r.registry.mounts[pattern]:
		r.Mux.ServeHTTP(res, req)
	default:
		redirectToPath(res, req, r.mountPath, req.URL.Path)
	}
}

// requestedRoute restores the trailing slash canonicalize removed and reports
// whether a route of this level serves the path as it was requested.
func (r *Router) requestedRoute(req *http.Request, marker canonicalMarker) (*http.Request, bool) {
	if !marker.hasOnlyTrailingSlash || req.URL.Path == "/" {
		return nil, false
	}

	requested := withPath(req, req.URL.Path+"/")
	_, pattern := r.Mux.Handler(requested)

	return requested, pattern != "" && !r.registry.mounts[pattern]
}

func (r *Router) serveUnmatched(res http.ResponseWriter, req *http.Request) {
	allowed := r.allowedMethods(req)
	if len(allowed) == 0 {
		r.resolveNotFound()(res, req)
		return
	}

	res.Header().Set("Allow", strings.Join(allowed, ", "))
	http.Error(res, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
}

func (r *Router) allowedMethods(req *http.Request) []string {
	var allowed []string
	for _, method := range allowMethods {
		probe := req.WithContext(req.Context())
		probe.Method = method

		if r.hasRoute(probe) {
			allowed = append(allowed, method)
		}
	}

	return allowed
}

func (r *Router) hasRoute(req *http.Request) bool {
	_, pattern := r.Mux.Handler(req)

	return pattern != ""
}

// withMiddleware wraps handler with the middleware registered on r, if any.
func (r *Router) withMiddleware(handler http.Handler) http.Handler {
	if r.middleware == nil {
		return handler
	}

	return r.middleware(handler)
}

// patternPath returns a ServeMux pattern without its method.
func patternPath(pattern string) string {
	if _, path, hasMethod := strings.Cut(pattern, " "); hasMethod {
		return strings.TrimLeft(path, " \t")
	}

	return pattern
}
