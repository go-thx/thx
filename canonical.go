package thx

import (
	"context"
	"net/http"
	"net/url"
	urlpath "path"
	"strings"
)

type canonicalKey struct{}

// canonicalMarker marks a request whose path canonicalize rewrote.
type canonicalMarker struct {
	// hasOnlyTrailingSlash is set when the requested path differed from the
	// canonical one by a trailing slash alone. Such a path may be a route as
	// written: {name...} wildcards match it.
	hasOnlyTrailingSlash bool
}

// canonicalize rewrites a request for a non-canonical path, with duplicate
// slashes, dot segments or a trailing slash, to the canonical path and marks
// it. The mux level that holds the route redirects to it (see
// Router.serveCanonicalized); a path that reaches no route answers 404
// instead of redirecting to another 404.
func canonicalize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		requested := req.URL.Path
		isCanonicalizable := req.Method != http.MethodConnect &&
			req.URL.RawPath == "" &&
			strings.HasPrefix(requested, "/")

		if !isCanonicalizable {
			next.ServeHTTP(res, req)
			return
		}

		canonical := urlpath.Clean(requested)
		if canonical == requested {
			next.ServeHTTP(res, req)
			return
		}

		marker := canonicalMarker{hasOnlyTrailingSlash: canonical+"/" == requested}
		marked := req.WithContext(context.WithValue(req.Context(), canonicalKey{}, marker))

		next.ServeHTTP(res, withPath(marked, canonical))
	})
}

func canonicalMarkerOf(req *http.Request) (canonicalMarker, bool) {
	marker, isMarked := req.Context().Value(canonicalKey{}).(canonicalMarker)

	return marker, isMarked
}

// withPath returns a shallow copy of the request with another URL path.
func withPath(req *http.Request, path string) *http.Request {
	rewritten := req.WithContext(req.Context())

	rewrittenURL := *req.URL
	rewrittenURL.Path = path
	rewrittenURL.RawPath = ""
	rewritten.URL = &rewrittenURL

	return rewritten
}

// redirectToPath answers with 308, so a POST stays a POST and keeps its body.
// The target is joined and cleaned, so it can never start with "//" and
// point to another host.
func redirectToPath(res http.ResponseWriter, req *http.Request, mountPath, path string) {
	location := url.URL{
		Path:     urlpath.Join("/", mountPath, path),
		RawQuery: req.URL.RawQuery,
	}

	http.Redirect(res, req, location.String(), http.StatusPermanentRedirect)
}
