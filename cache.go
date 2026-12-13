package thx

import (
	"bytes"
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/a-h/templ"
	"golang.org/x/sync/singleflight"
)

// Cached wraps a templ component factory with time-based caching.
// The factory is called once and the resulting component is reused for
// the given duration. After expiry, the next call re-invokes the factory.
// The component is rendered with the actual request context each time,
// so thx.ViewContext and layouts work correctly.
//
//	var sidebar = thx.Cached(5*time.Minute, func() templ.Component {
//	    return sidebarTemplate(loadNavItems())
//	})
//
// Use in a handler: thx.Render(ctx, sidebar())
func Cached(ttl time.Duration, factory func() templ.Component) func() templ.Component {
	var (
		mu      sync.RWMutex
		comp    templ.Component
		expires time.Time
	)

	return func() templ.Component {
		mu.RLock()
		if time.Now().Before(expires) {
			c := comp
			mu.RUnlock()
			return c
		}
		mu.RUnlock()

		mu.Lock()
		defer mu.Unlock()

		if time.Now().Before(expires) {
			return comp
		}

		comp = factory()
		expires = time.Now().Add(ttl)
		return comp
	}
}

// CachedByKey wraps a keyed templ component factory with per-key caching.
// Each unique key gets its own cached component with the given TTL.
// Expired entries are evicted on cache miss.
//
//	var userCard = thx.CachedByKey[string](time.Minute, func(userID string) templ.Component {
//	    return userCardTemplate(loadUser(userID))
//	})
//
// Use in a handler: thx.Render(ctx, userCard("user-123"))
func CachedByKey[K comparable](ttl time.Duration, factory func(K) templ.Component) func(K) templ.Component {
	var mu sync.RWMutex
	entries := make(map[K]*cacheEntry)

	return func(key K) templ.Component {
		now := time.Now()

		mu.RLock()
		if e, ok := entries[key]; ok && now.Before(e.expires) {
			c := e.comp
			mu.RUnlock()
			return c
		}
		mu.RUnlock()

		mu.Lock()
		defer mu.Unlock()

		now = time.Now()

		// Evict the looked-up key if expired.
		if e, ok := entries[key]; ok {
			if now.After(e.expires) {
				delete(entries, key)
			} else {
				return e.comp
			}
		}

		c := factory(key)
		entries[key] = &cacheEntry{
			comp:    c,
			expires: now.Add(ttl),
		}
		return c
	}
}

// cacheEntry holds a cached component and its expiration time.
type cacheEntry struct {
	comp    templ.Component
	expires time.Time
}

// defaultBuildTimeout bounds a detached CachedPartial build. The build no
// longer dies with the request, so it needs its own deadline — otherwise a hung
// source would hold the single-flight slot, and every waiting request with it,
// indefinitely.
const defaultBuildTimeout = 30 * time.Second

// CachedOption configures CachedPartial.
type CachedOption func(*cachedConfig)

type cachedConfig struct {
	cacheControl bool
	buildTimeout time.Duration
}

// WithCacheControl makes CachedPartial emit a
// "Cache-Control: private, max-age=<ttl>" response header, letting the client
// cache the fragment for the same duration the server does.
func WithCacheControl() CachedOption {
	return func(c *cachedConfig) {
		c.cacheControl = true
	}
}

// WithBuildTimeout overrides how long a detached build may run before its
// context is cancelled. Defaults to 30 seconds. A non-positive duration leaves
// the default in place.
func WithBuildTimeout(timeout time.Duration) CachedOption {
	return func(c *cachedConfig) {
		if timeout > 0 {
			c.buildTimeout = timeout
		}
	}
}

// CachedPartial caches the rendered bytes of a partial, keyed by a
// request-derived key (e.g. locale), and refreshes them every ttl.
//
// Unlike Cached, the factory receives a context, so it can load data on a
// cache miss, and it may return an error — which is surfaced to the caller
// (HTTP 500) and never cached. That context carries the request's values but
// is detached from its cancellation, so an aborted fetch (navigation, reload,
// HTMX swap) cannot cancel a build the whole TTL window — and every other
// caller waiting on the same flight — depends on. It is bounded by its own
// timeout instead; see WithBuildTimeout. Output
// is cached as bytes rather than as a component, so consumers that bind their
// locale at view-context construction stay correct as long as the key includes
// the locale.
//
// A cache hit within ttl serves the cached bytes directly. On a miss or once
// an entry is stale, the factory is re-rendered synchronously, single-flighted
// across concurrent callers so a burst triggers one render they all share. If a
// re-render fails but stale bytes are still held, the stale bytes are served
// (availability over freshness); a cold render error is surfaced to the caller
// (HTTP 500) and never cached. The component is rendered without layouts, like
// Partial.
//
//	var greeting = thx.CachedPartial(time.Minute,
//	    func(ctx context.Context) string { return view.Lang(ctx) },
//	    func(ctx context.Context) (templ.Component, error) {
//	        data, err := api.FetchGreeting(ctx)
//	        if err != nil {
//	            return nil, err
//	        }
//	        return greetingView(data), nil
//	    },
//	    thx.WithCacheControl(),
//	)
//
//	// Use in a handler:
//	func (c *Controller) getGreeting(ctx thx.Context, _ struct{}) thx.Result {
//	    return greeting(ctx)
//	}
func CachedPartial(
	ttl time.Duration,
	keyFn func(context.Context) string,
	factory func(context.Context) (templ.Component, error),
	opts ...CachedOption,
) func(Context) Result {
	cfg := cachedConfig{buildTimeout: defaultBuildTimeout}
	for _, opt := range opts {
		opt(&cfg)
	}

	maxAge := int(ttl.Seconds())

	var (
		mu      sync.RWMutex
		entries = make(map[string]*renderedEntry)
		group   singleflight.Group
	)

	newResult := func(ctx Context, body []byte) Result {
		return &cachedRenderResult{ctx: ctx, body: body, cacheControl: cfg.cacheControl, maxAge: maxAge}
	}

	return func(ctx Context) Result {
		key := keyFn(ctx)

		mu.RLock()
		stale, ok := entries[key]
		mu.RUnlock()
		if ok && time.Now().Before(stale.expires) {
			debugTraceFrom(ctx).recordCache(cacheHit)
			return newResult(ctx, stale.body)
		}

		// Miss or stale: re-render once, single-flighted.
		body, err, _ := group.Do(key, func() (any, error) {
			// Another flight may have refreshed the entry while we waited.
			mu.RLock()
			e, ok := entries[key]
			mu.RUnlock()
			if ok && time.Now().Before(e.expires) {
				return e.body, nil
			}

			buildCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.buildTimeout)
			defer cancel()

			comp, err := factory(buildCtx)
			if err != nil {
				return nil, err
			}
			var buf bytes.Buffer
			if err := comp.Render(buildCtx, &buf); err != nil {
				return nil, err
			}
			body := buf.Bytes()

			mu.Lock()
			entries[key] = &renderedEntry{body: body, expires: time.Now().Add(ttl)}
			mu.Unlock()
			return body, nil
		})
		if err != nil {
			// Keep serving stale bytes if we have them; nothing is cached.
			if ok {
				debugTraceFrom(ctx).recordCache(cacheStale)
				return newResult(ctx, stale.body)
			}
			debugTraceFrom(ctx).recordCache(cacheError)
			return &errorResult{err: err}
		}

		debugTraceFrom(ctx).recordCache(cacheMiss)
		return newResult(ctx, body.([]byte))
	}
}

// renderedEntry holds cached rendered bytes and their expiration time. Its
// fields are never mutated after publication, so readers may use them after
// releasing the lock.
type renderedEntry struct {
	body    []byte
	expires time.Time
}

// cachedRenderResult writes pre-rendered bytes, optionally with a
// Cache-Control header.
type cachedRenderResult struct {
	ctx          Context
	body         []byte
	cacheControl bool
	maxAge       int
}

// WriteResult writes the cached bytes, setting headers first. Flash messages
// are appended out-of-band unless the response is client-cacheable — a
// one-time message must not be replayed from the browser cache.
func (r *cachedRenderResult) WriteResult(res http.ResponseWriter) error {
	var (
		flashSwap OOBSwap
		hasFlash  bool
	)
	if !r.cacheControl {
		flashSwap, hasFlash = consumeFlashOOB(r.ctx)
	}

	res.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.cacheControl {
		res.Header().Set("Cache-Control", "private, max-age="+strconv.Itoa(r.maxAge))
	}
	if _, err := res.Write(r.body); err != nil {
		return err
	}

	if !hasFlash {
		return nil
	}
	return renderOOBSwap(r.ctx, res, flashSwap)
}

// errorResult surfaces a handler error through the router's writeResult path,
// which responds with HTTP 500. Nothing is cached.
type errorResult struct {
	err error
}

// WriteResult returns the wrapped error without writing a body.
func (r *errorResult) WriteResult(http.ResponseWriter) error {
	return r.err
}
