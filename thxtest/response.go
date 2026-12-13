package thxtest

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/go-thx/thx"
	"github.com/go-thx/thx/internal"
)

// Response is a recorded response with assertions for status, body, cookies
// and HTMX response headers. All Assert methods report failures via
// [testing.TB.Errorf] and return the Response for chaining.
type Response struct {
	tb  testing.TB
	rec *httptest.ResponseRecorder
	req *http.Request
}

// Recorder returns the underlying recorder for assertions this package
// does not cover.
func (r *Response) Recorder() *httptest.ResponseRecorder {
	return r.rec
}

// Status returns the response status code.
func (r *Response) Status() int {
	return r.rec.Code
}

// Body returns the response body as a string.
func (r *Response) Body() string {
	return r.rec.Body.String()
}

// Header returns a response header value.
func (r *Response) Header(key string) string {
	return r.rec.Header().Get(key)
}

// Cookies returns all cookies set by the response.
func (r *Response) Cookies() []*http.Cookie {
	return r.rec.Result().Cookies() //nolint:bodyclose // recorder result has no body to close
}

// Cookie returns the named cookie set by the response, or nil.
func (r *Response) Cookie(name string) *http.Cookie {
	for _, cookie := range r.Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

// Write writes a Result to the response, as a route would. Use it with the
// Context returned by [Context] to test a handler's return value.
func (r *Response) Write(result thx.Result) *Response {
	r.tb.Helper()

	if result == nil {
		return r
	}
	if err := result.WriteResult(r.rec); err != nil {
		r.tb.Fatalf("thxtest: write result: %v", err)
	}

	return r
}

// AssertStatus asserts the response status code.
func (r *Response) AssertStatus(want int) *Response {
	r.tb.Helper()

	if got := r.Status(); got != want {
		r.tb.Errorf("status = %d, want %d\nbody: %s", got, want, r.Body())
	}

	return r
}

// AssertOK asserts a 200 status code.
func (r *Response) AssertOK() *Response {
	r.tb.Helper()
	return r.AssertStatus(http.StatusOK)
}

// AssertBody asserts the exact response body.
func (r *Response) AssertBody(want string) *Response {
	r.tb.Helper()

	if got := r.Body(); got != want {
		r.tb.Errorf("body = %q, want %q", got, want)
	}

	return r
}

// AssertBodyContains asserts the body contains every given substring.
func (r *Response) AssertBodyContains(subs ...string) *Response {
	r.tb.Helper()

	body := r.Body()
	for _, sub := range subs {
		if !strings.Contains(body, sub) {
			r.tb.Errorf("body does not contain %q\nbody: %s", sub, body)
		}
	}

	return r
}

// AssertBodyNotContains asserts the body contains none of the given substrings.
func (r *Response) AssertBodyNotContains(subs ...string) *Response {
	r.tb.Helper()

	body := r.Body()
	for _, sub := range subs {
		if strings.Contains(body, sub) {
			r.tb.Errorf("body contains %q but should not\nbody: %s", sub, body)
		}
	}

	return r
}

// AssertHeader asserts a response header value.
func (r *Response) AssertHeader(key, want string) *Response {
	r.tb.Helper()

	if got := r.Header(key); got != want {
		r.tb.Errorf("header %s = %q, want %q", key, got, want)
	}

	return r
}

// AssertNoHeader asserts a response header is absent or empty.
func (r *Response) AssertNoHeader(key string) *Response {
	r.tb.Helper()

	if got := r.Header(key); got != "" {
		r.tb.Errorf("header %s = %q, want no value", key, got)
	}

	return r
}

// AssertRedirect asserts a redirect to the given URL, matching HX-Redirect
// for HTMX requests and Location otherwise.
func (r *Response) AssertRedirect(want string) *Response {
	r.tb.Helper()

	if hx := r.Header("HX-Redirect"); hx != "" {
		if hx != want {
			r.tb.Errorf("HX-Redirect = %q, want %q", hx, want)
		}
		return r
	}

	if got := r.Header("Location"); got != want {
		r.tb.Errorf("Location = %q, want %q (no HX-Redirect set)", got, want)
	}

	return r
}

// AssertPushURL asserts the HX-Push-Url header.
func (r *Response) AssertPushURL(want string) *Response {
	r.tb.Helper()
	return r.AssertHeader("HX-Push-Url", want)
}

// AssertReplaceURL asserts the HX-Replace-Url header.
func (r *Response) AssertReplaceURL(want string) *Response {
	r.tb.Helper()
	return r.AssertHeader("HX-Replace-Url", want)
}

// AssertLocation asserts the HX-Location header.
func (r *Response) AssertLocation(want string) *Response {
	r.tb.Helper()
	return r.AssertHeader("HX-Location", want)
}

// AssertRetarget asserts the HX-Retarget header.
func (r *Response) AssertRetarget(want string) *Response {
	r.tb.Helper()
	return r.AssertHeader("HX-Retarget", want)
}

// AssertReselect asserts the HX-Reselect header.
func (r *Response) AssertReselect(want string) *Response {
	r.tb.Helper()
	return r.AssertHeader("HX-Reselect", want)
}

// AssertReswap asserts the HX-Reswap header, including any modifiers.
func (r *Response) AssertReswap(want string) *Response {
	r.tb.Helper()
	return r.AssertHeader("HX-Reswap", want)
}

// AssertRefresh asserts the response requests a full page refresh.
func (r *Response) AssertRefresh() *Response {
	r.tb.Helper()
	return r.AssertHeader("HX-Refresh", "true")
}

// Triggers returns the events in the HX-Trigger header, mapping each event
// name to its payload (nil for events without one).
func (r *Response) Triggers() map[string]any {
	return parseTriggers(r.Header("HX-Trigger"))
}

// AssertTrigger asserts the HX-Trigger header contains the given event.
func (r *Response) AssertTrigger(event string) *Response {
	r.tb.Helper()

	if _, ok := r.Triggers()[event]; !ok {
		r.tb.Errorf("HX-Trigger = %q, want event %q", r.Header("HX-Trigger"), event)
	}

	return r
}

// AssertTriggerData asserts the HX-Trigger header contains the given event
// with a payload equal to data after JSON round-tripping.
func (r *Response) AssertTriggerData(event string, data any) *Response {
	r.tb.Helper()

	got, ok := r.Triggers()[event]
	if !ok {
		r.tb.Errorf("HX-Trigger = %q, want event %q", r.Header("HX-Trigger"), event)
		return r
	}

	want, err := roundTrip(data)
	if err != nil {
		r.tb.Fatalf("thxtest: encode expected trigger data: %v", err)
	}

	if !reflect.DeepEqual(got, want) {
		r.tb.Errorf("HX-Trigger event %q data = %#v, want %#v", event, got, want)
	}

	return r
}

// AssertNoTrigger asserts no HX-Trigger header was set.
func (r *Response) AssertNoTrigger() *Response {
	r.tb.Helper()
	return r.AssertNoHeader("HX-Trigger")
}

// AssertStopPolling asserts the response tells HTMX to stop polling.
func (r *Response) AssertStopPolling() *Response {
	r.tb.Helper()
	return r.AssertStatus(internal.StatusStopPolling)
}

// DecodeJSON decodes the response body into target, which must be a pointer.
func (r *Response) DecodeJSON(target any) *Response {
	r.tb.Helper()

	if err := json.Unmarshal(r.rec.Body.Bytes(), target); err != nil {
		r.tb.Fatalf("thxtest: decode JSON body: %v\nbody: %s", err, r.Body())
	}

	return r
}

// AssertJSON asserts the response body is JSON equal to want after
// round-tripping both through JSON.
func (r *Response) AssertJSON(want any) *Response {
	r.tb.Helper()

	var got any
	if err := json.Unmarshal(r.rec.Body.Bytes(), &got); err != nil {
		r.tb.Fatalf("thxtest: decode JSON body: %v\nbody: %s", err, r.Body())
	}

	expected, err := roundTrip(want)
	if err != nil {
		r.tb.Fatalf("thxtest: encode expected JSON: %v", err)
	}

	if !reflect.DeepEqual(got, expected) {
		r.tb.Errorf("JSON body = %#v, want %#v", got, expected)
	}

	return r
}

// AssertCookie asserts a cookie was set with the given value.
func (r *Response) AssertCookie(name, want string) *Response {
	r.tb.Helper()

	cookie := r.Cookie(name)
	if cookie == nil {
		r.tb.Errorf("cookie %q not set", name)
		return r
	}
	if cookie.Value != want {
		r.tb.Errorf("cookie %q = %q, want %q", name, cookie.Value, want)
	}

	return r
}

// AssertCookieDeleted asserts the named cookie was deleted by the response.
func (r *Response) AssertCookieDeleted(name string) *Response {
	r.tb.Helper()

	cookie := r.Cookie(name)
	if cookie == nil {
		r.tb.Errorf("cookie %q not set, want deletion", name)
		return r
	}
	if cookie.MaxAge >= 0 {
		r.tb.Errorf("cookie %q MaxAge = %d, want negative", name, cookie.MaxAge)
	}

	return r
}

// Flashes returns the flash messages queued by the response.
func (r *Response) Flashes() []thx.FlashMessage {
	r.tb.Helper()

	cookie := r.Cookie(internal.FlashCookieName)
	if cookie == nil || cookie.Value == "" {
		return nil
	}

	data, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		r.tb.Fatalf("thxtest: decode flash cookie: %v", err)
	}

	var flashes []thx.FlashMessage
	if err := json.Unmarshal(data, &flashes); err != nil {
		r.tb.Fatalf("thxtest: unmarshal flash cookie: %v", err)
	}

	return flashes
}

// AssertFlash asserts a flash message with the given level and message was
// queued by the response.
func (r *Response) AssertFlash(level, message string) *Response {
	r.tb.Helper()

	flashes := r.Flashes()
	for _, flash := range flashes {
		if flash.Level == level && flash.Message == message {
			return r
		}
	}

	r.tb.Errorf("flashes = %v, want {%s %s}", flashes, level, message)

	return r
}

// parseTriggers parses an HX-Trigger header in either JSON object or
// comma-separated event name form.
func parseTriggers(value string) map[string]any {
	if value == "" {
		return map[string]any{}
	}

	var events map[string]any
	if err := json.Unmarshal([]byte(value), &events); err == nil {
		return events
	}

	events = make(map[string]any)
	for _, name := range strings.Split(value, ",") {
		if name = strings.TrimSpace(name); name != "" {
			events[name] = nil
		}
	}

	return events
}

// roundTrip encodes and decodes a value through JSON so that comparisons
// against decoded response data operate on the same shapes.
func roundTrip(value any) (any, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	var decoded any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return nil, err
	}

	return decoded, nil
}
