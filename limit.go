package thx

import (
	"math"
	"net/http"
)

// DefaultBodyLimit is the largest request body a route accepts unless a
// WithBodyLimit scope sets another limit. It matches the limit the standard
// library already applies to URL-encoded forms.
const DefaultBodyLimit int64 = 10 << 20

// WithBodyLimit sets the largest request body, in bytes, the given routes
// accept. It covers JSON, URL-encoded and multipart bodies, file uploads
// included. A larger body answers 413 Request Entity Too Large. A limit of zero or less removes the limit, for
// routes that stream large bodies behind their own checks.
func WithBodyLimit(limit int64, routes ...Route) Routes {
	return Routes{wrapper(func(r *Router) {
		inner := r.scope()
		inner.bodyLimit = limit

		for _, route := range routes {
			route.Apply(inner)
		}

		r.adopt(inner)
	})}
}

// limitBody caps the request body at the router's limit. A removed limit
// still wraps the body: ParseForm applies its own 10 MB cap to any other body.
func (r *Router) limitBody(res http.ResponseWriter, req *http.Request) {
	limit := r.bodyLimit
	if limit <= 0 {
		limit = math.MaxInt64
	}

	req.Body = http.MaxBytesReader(res, req.Body, limit)
}
