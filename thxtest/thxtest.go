// Package thxtest provides helpers for testing thx applications with the
// standard library testing package. It has two entry points:
//
// [New] builds a client around a set of routes and drives them through the
// real router — middleware, query and form decoding, layouts, partial
// rendering and panic recovery all behave as in production:
//
//	client := thxtest.New(t, controller.Routes()...)
//	client.Get("/users/42", thxtest.Partial()).
//		AssertOK().
//		AssertBodyContains("Ada")
//
// [Context] builds a bare [thx.Context] for unit-testing a single handler or
// a templ component that calls [thx.ViewContext], without a router:
//
//	ctx, res := thxtest.Context(t, thxtest.Param("id", "42"))
//	res.Write(controller.getUser(ctx, query{})).AssertOK()
//
// Both accept the same [Option] values for building the request.
package thxtest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
	"github.com/go-thx/thx"
	"github.com/go-thx/thx/internal"
)

// Client performs requests against a thx handler and returns recorded
// responses. Cookies set by a response are sent along with subsequent
// requests, mirroring browser behaviour — this is what makes redirect and
// flash message flows testable. Use [Client.ClearCookies] to reset.
type Client struct {
	tb      testing.TB
	handler http.Handler
	cookies map[string]string
}

// New creates a Client that serves the given routes through [thx.New].
func New(tb testing.TB, routes ...thx.Route) *Client {
	tb.Helper()
	return NewHandler(tb, thx.New(routes...))
}

// NewHandler creates a Client for an existing handler. Use this when the
// application wires its routes into a mux or wraps them in outer middleware.
func NewHandler(tb testing.TB, handler http.Handler) *Client {
	tb.Helper()
	return &Client{tb: tb, handler: handler, cookies: make(map[string]string)}
}

// ClearCookies drops all cookies collected from previous responses.
func (c *Client) ClearCookies() *Client {
	c.cookies = make(map[string]string)
	return c
}

// SetCookie adds a cookie that is sent with every subsequent request.
func (c *Client) SetCookie(name, value string) *Client {
	c.cookies[name] = value
	return c
}

// Get performs a GET request.
func (c *Client) Get(target string, opts ...Option) *Response {
	c.tb.Helper()
	return c.Request(http.MethodGet, target, opts...)
}

// Post performs a POST request.
func (c *Client) Post(target string, opts ...Option) *Response {
	c.tb.Helper()
	return c.Request(http.MethodPost, target, opts...)
}

// Put performs a PUT request.
func (c *Client) Put(target string, opts ...Option) *Response {
	c.tb.Helper()
	return c.Request(http.MethodPut, target, opts...)
}

// Patch performs a PATCH request.
func (c *Client) Patch(target string, opts ...Option) *Response {
	c.tb.Helper()
	return c.Request(http.MethodPatch, target, opts...)
}

// Delete performs a DELETE request.
func (c *Client) Delete(target string, opts ...Option) *Response {
	c.tb.Helper()
	return c.Request(http.MethodDelete, target, opts...)
}

// Request performs a request with an arbitrary method.
func (c *Client) Request(method, target string, opts ...Option) *Response {
	c.tb.Helper()

	req := NewRequest(c.tb, method, target, opts...)
	for name, value := range c.cookies {
		if _, err := req.Cookie(name); err != nil {
			req.AddCookie(&http.Cookie{Name: name, Value: value})
		}
	}

	return c.Do(req)
}

// Do serves a prepared request and records the response.
func (c *Client) Do(req *http.Request) *Response {
	c.tb.Helper()

	rec := httptest.NewRecorder()
	c.handler.ServeHTTP(rec, req)

	res := &Response{tb: c.tb, rec: rec, req: req}
	c.storeCookies(res)

	return res
}

// storeCookies merges the response's Set-Cookie headers into the client jar,
// honouring deletions via a negative MaxAge or an Expires in the past.
func (c *Client) storeCookies(res *Response) {
	for _, cookie := range res.Cookies() {
		if isExpired(cookie) {
			delete(c.cookies, cookie.Name)
			continue
		}

		c.cookies[cookie.Name] = cookie.Value
	}
}

// isExpired reports whether a Set-Cookie instructs the browser to drop the
// cookie. A positive MaxAge takes precedence over Expires, as in browsers.
func isExpired(cookie *http.Cookie) bool {
	if cookie.MaxAge != 0 {
		return cookie.MaxAge < 0
	}

	return !cookie.Expires.IsZero() && cookie.Expires.Before(time.Now())
}

// Context builds a [thx.Context] backed by an httptest request and recorder,
// for testing handlers and templ components in isolation. The returned
// Response records everything written to that context — use
// [Response.Write] to run the Result a handler returned.
//
// Router behaviour is not applied: layouts are not wrapped and partial
// requests do not disable them. Use [New] to exercise the full pipeline.
func Context(tb testing.TB, opts ...Option) (thx.Context, *Response) {
	tb.Helper()
	return ContextFor(tb, http.MethodGet, "/", opts...)
}

// ContextFor is [Context] with an explicit method and target, for handlers
// that inspect the request URI or method.
func ContextFor(tb testing.TB, method, target string, opts ...Option) (thx.Context, *Response) {
	tb.Helper()

	req := NewRequest(tb, method, target, opts...)
	rec := httptest.NewRecorder()

	return internal.NewContext(req, rec), &Response{tb: tb, rec: rec, req: req}
}

// Render renders a templ component with the given thx Context and returns
// the produced HTML. Components calling [thx.ViewContext] work as they do
// during a request.
func Render(tb testing.TB, ctx thx.Context, comp templ.Component) string {
	tb.Helper()

	var buf bytes.Buffer
	if err := comp.Render(ctx, &buf); err != nil {
		tb.Fatalf("thxtest: render component: %v", err)
	}

	return buf.String()
}

// NewRequest builds a request from the given options. Most tests do not need
// this directly — [Client] and [Context] call it.
func NewRequest(tb testing.TB, method, target string, opts ...Option) *http.Request {
	tb.Helper()

	b := &builder{header: make(http.Header), query: make(url.Values)}
	for _, opt := range opts {
		opt(b)
	}

	if b.err != nil {
		tb.Fatalf("thxtest: build request: %v", b.err)
	}

	body, contentType := b.buildBody(tb)

	req := httptest.NewRequest(method, mergeQuery(target, b.query), body)
	for key, values := range b.header {
		req.Header[key] = values
	}
	if contentType != "" && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", contentType)
	}
	for _, cookie := range b.cookies {
		req.AddCookie(cookie)
	}
	for key, value := range b.params {
		req.SetPathValue(key, value)
	}
	if len(b.values) > 0 {
		ctx := req.Context()
		for _, with := range b.values {
			ctx = with(ctx)
		}
		req = req.WithContext(ctx)
	}

	return req
}

// mergeQuery appends the collected query parameters to the target URL,
// keeping any parameters already present in the target.
func mergeQuery(target string, query url.Values) string {
	if len(query) == 0 {
		return target
	}

	parsed, err := url.Parse(target)
	if err != nil {
		return target
	}

	existing := parsed.Query()
	for key, values := range query {
		existing[key] = append(existing[key], values...)
	}
	parsed.RawQuery = existing.Encode()

	return parsed.String()
}

// builder accumulates the pieces of a request while options are applied.
type builder struct {
	header  http.Header
	query   url.Values
	cookies []*http.Cookie
	params  map[string]string
	values  []func(context.Context) context.Context

	form        url.Values
	files       []formFile
	body        io.Reader
	contentType string

	err error
}

type formFile struct {
	field    string
	filename string
	content  []byte
}

// buildBody turns the accumulated body, form fields and files into a reader
// and the matching content type.
func (b *builder) buildBody(tb testing.TB) (io.Reader, string) {
	tb.Helper()

	switch {
	case len(b.files) > 0:
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)

		for key, values := range b.form {
			for _, value := range values {
				if err := writer.WriteField(key, value); err != nil {
					tb.Fatalf("thxtest: write multipart field %q: %v", key, err)
				}
			}
		}
		for _, file := range b.files {
			part, err := writer.CreateFormFile(file.field, file.filename)
			if err != nil {
				tb.Fatalf("thxtest: create multipart file %q: %v", file.filename, err)
			}
			if _, err := part.Write(file.content); err != nil {
				tb.Fatalf("thxtest: write multipart file %q: %v", file.filename, err)
			}
		}
		if err := writer.Close(); err != nil {
			tb.Fatalf("thxtest: close multipart writer: %v", err)
		}

		return &buf, writer.FormDataContentType()

	case len(b.form) > 0:
		return strings.NewReader(b.form.Encode()), "application/x-www-form-urlencoded"

	default:
		return b.body, b.contentType
	}
}

// Option configures a request built by [Client], [Context] or [NewRequest].
type Option func(*builder)

// Header sets a request header.
func Header(key, value string) Option {
	return func(b *builder) {
		b.header.Set(key, value)
	}
}

// Query adds a query parameter.
func Query(key, value string) Option {
	return func(b *builder) {
		b.query.Add(key, value)
	}
}

// QueryValues adds all given query parameters.
func QueryValues(values url.Values) Option {
	return func(b *builder) {
		for key, vals := range values {
			b.query[key] = append(b.query[key], vals...)
		}
	}
}

// Cookie adds a request cookie.
func Cookie(name, value string) Option {
	return func(b *builder) {
		b.cookies = append(b.cookies, &http.Cookie{Name: name, Value: value})
	}
}

// Param sets a path parameter, as [thx.Context.Param] reads it. Only needed
// with [Context]: a client request resolves path parameters from the pattern.
func Param(key, value string) Option {
	return func(b *builder) {
		if b.params == nil {
			b.params = make(map[string]string)
		}
		b.params[key] = value
	}
}

// Body sets a raw request body and its content type.
func Body(contentType string, body io.Reader) Option {
	return func(b *builder) {
		b.body = body
		b.contentType = contentType
	}
}

// Form sets URL-encoded form fields. Combined with [File] the body is
// encoded as multipart/form-data instead.
func Form(values url.Values) Option {
	return func(b *builder) {
		if b.form == nil {
			b.form = make(url.Values)
		}
		for key, vals := range values {
			b.form[key] = append(b.form[key], vals...)
		}
	}
}

// Field sets a single form field. Repeated keys accumulate, which is how
// slice and indexed form fields are exercised.
func Field(key, value string) Option {
	return func(b *builder) {
		if b.form == nil {
			b.form = make(url.Values)
		}
		b.form.Add(key, value)
	}
}

// File adds a file to a multipart/form-data body, readable via
// [thx.Context.FormFile].
func File(field, filename string, content []byte) Option {
	return func(b *builder) {
		b.files = append(b.files, formFile{field: field, filename: filename, content: content})
	}
}

// JSON sets a JSON-encoded request body.
func JSON(data any) Option {
	return func(b *builder) {
		b.contentType = "application/json"

		encoded, err := json.Marshal(data)
		if err != nil {
			b.err = fmt.Errorf("encode JSON body: %w", err)
			return
		}

		b.body = bytes.NewReader(encoded)
	}
}

// HTMX marks the request as an HTMX request (HX-Request: true).
func HTMX() Option {
	return Header("HX-Request", "true")
}

// Partial marks the request as a partial HTMX request. Routes render the
// component without layouts.
func Partial() Option {
	return func(b *builder) {
		b.header.Set("HX-Request", "true")
		b.header.Set("HX-Request-Type", "partial")
	}
}

// Boosted marks the request as an hx-boost navigation.
func Boosted() Option {
	return func(b *builder) {
		b.header.Set("HX-Request", "true")
		b.header.Set("HX-Boosted", "true")
	}
}

// HistoryRestore marks the request as an HTMX history restore request.
func HistoryRestore() Option {
	return func(b *builder) {
		b.header.Set("HX-Request", "true")
		b.header.Set("HX-History-Restore-Request", "true")
	}
}

// CurrentURL sets HX-Current-URL, the browser's address bar URL. Routes
// merge its query parameters into the decoded query struct.
func CurrentURL(rawURL string) Option {
	return Header("HX-Current-URL", rawURL)
}

// Source sets HX-Source, the ID of the triggering element.
func Source(id string) Option {
	return Header("HX-Source", id)
}

// Target sets HX-Target, the ID of the target element.
func Target(id string) Option {
	return Header("HX-Target", id)
}

// Auth marks the request as authenticated with the given entity, as auth
// middleware would. Handlers wrapped with the auth package see it via
// Auth(), and [thx.Context.IsAuthorized] returns true.
func Auth[T any](entity T) Option {
	return func(b *builder) {
		b.values = append(b.values, func(ctx context.Context) context.Context {
			return thx.SetAuth(ctx, entity)
		})
	}
}

// WithValue stores a value in the request context, for middleware-provided
// values a handler depends on.
func WithValue(key, value any) Option {
	return func(b *builder) {
		b.values = append(b.values, func(ctx context.Context) context.Context {
			return context.WithValue(ctx, key, value)
		})
	}
}
