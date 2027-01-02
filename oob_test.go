package thx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func serveOOB(t *testing.T, req *http.Request, swaps ...OOBSwap) *httptest.ResponseRecorder {
	t.Helper()

	router := New(Get("/", func(ctx Context, _ struct{}) Result {
		return SwapOOB(ctx, comp("<main/>"), swaps...)
	}))

	return serve(t, router, req)
}

func TestOOBTargetsRootElementID(t *testing.T) {
	tests := map[string]struct {
		markup string
		want   string
	}{
		"div": {
			markup: `<div id="count" class="badge">3</div>`,
			want:   `<hx-partial hx-target="[id=&#34;count&#34;]" hx-swap="outerHTML"><div id="count" class="badge">3</div></hx-partial>`,
		},
		"table row after a comment": {
			markup: "<!-- row -->\n<tr data-x='a>b' id=r1><td>1</td></tr>",
			want:   `<hx-partial hx-target="[id=&#34;r1&#34;]" hx-swap="outerHTML">` + "<!-- row -->\n<tr data-x='a>b' id=r1><td>1</td></tr></hx-partial>",
		},
		"id needing escapes": {
			markup: `<li id="a,&quot;b\c">x</li>`,
			want:   `<hx-partial hx-target="[id=&#34;a,\&#34;b\\c&#34;]" hx-swap="outerHTML"><li id="a,&quot;b\c">x</li></hx-partial>`,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			rec := serveOOB(t, partialRequest(), OOB(comp(test.markup)))

			if got := rec.Body.String(); got != "<main/>"+test.want {
				t.Errorf("body = %q, want %q", got, "<main/>"+test.want)
			}
		})
	}
}

func TestOOBWithoutRootIDFailsBeforeWriting(t *testing.T) {
	rec := serveOOB(t, partialRequest(),
		OOBWithStrategy("#count", SwapInnerHTML, comp("3")),
		OOB(comp(`<div class="no-id">x</div>`)),
	)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want it empty", rec.Body.String())
	}
}

func TestOOBWithStrategyEscapesAttributes(t *testing.T) {
	rec := serveOOB(t, partialRequest(), OOBWithStrategy(`[data-x="1"] > li`, SwapBeforeEnd, comp("<li>x</li>")))

	want := `<main/><hx-partial hx-target="[data-x=&#34;1&#34;] &gt; li" hx-swap="beforeend"><li>x</li></hx-partial>`
	if got := rec.Body.String(); got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestOOBSkippedForNonHTMXRequest(t *testing.T) {
	rec := serveOOB(t, httptest.NewRequest(http.MethodGet, "/", nil), OOB(comp(`<div>no id</div>`)))

	if rec.Code != http.StatusOK || rec.Body.String() != "<main/>" {
		t.Errorf("got %d %q, want 200 %q", rec.Code, rec.Body.String(), "<main/>")
	}
}

func TestRootElementID(t *testing.T) {
	tests := map[string]struct {
		markup string
		wantID string
		hasID  bool
	}{
		"double quoted":        {markup: `<div id="a">`, wantID: "a", hasID: true},
		"single quoted":        {markup: `<div id='a b'>`, wantID: "a b", hasID: true},
		"unquoted":             {markup: `<div id=a>`, wantID: "a", hasID: true},
		"uppercase":            {markup: `<DIV ID="a">`, wantID: "a", hasID: true},
		"after boolean":        {markup: `<input disabled id="a">`, wantID: "a", hasID: true},
		"self closing":         {markup: `<img src="x.png" id="a"/>`, wantID: "a", hasID: true},
		"entity":               {markup: `<div id="a&amp;b">`, wantID: "a&b", hasID: true},
		"nested id only":       {markup: `<div><span id="a"></span></div>`},
		"data-id is not id":    {markup: `<div data-id="a">`},
		"id in attribute text": {markup: `<div title="id=a">`},
		"empty id":             {markup: `<div id="">`},
		"text first":           {markup: `text <div id="a">`},
		"empty":                {markup: ""},
		"unclosed comment":     {markup: `<!-- <div id="a">`},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			id, hasID := rootElementID([]byte(test.markup))

			if id != test.wantID || hasID != test.hasID {
				t.Errorf("rootElementID(%q) = %q, %v, want %q, %v", test.markup, id, hasID, test.wantID, test.hasID)
			}
		})
	}
}
