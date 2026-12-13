package htmx

import (
	"slices"
	"testing"
)

func TestSwapSpecMessages(t *testing.T) {
	tests := []struct {
		value string
		want  []string
	}{
		{value: "innerHTML swap:100ms", want: nil},
		{value: "innerhtml", want: []string{`unknown swap style "innerhtml" (did you mean "innerHTML"?)`}},
		{value: "innerHTML focus-scroll:true", want: []string{`unknown modifier "focus-scroll" (did you mean "focusScroll"?)`}},
		{value: "innerHTML show:window:top", want: []string{"show:window:top is htmx 2 syntax; use show:top showTarget:window"}},
		{value: "innerHTML scroll:middle", want: []string{"scroll:middle must be top or bottom"}},
		{value: "innerHTML transition:yes", want: []string{"transition:yes must be true or false"}},
		{value: "innerHTML showTarget:'#a b'", want: nil},
		{value: "innerHTML swap:1s, settle:2ms", want: nil},
		{value: "innerHTML, swap:1s", want: []string{`unknown swap style "innerHTML," (did you mean "innerHTML"?)`}},
	}

	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			got := checkSwapSpec(test.value)
			if !slices.Equal(got, test.want) {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestOOBSpecMessages(t *testing.T) {
	tests := []struct {
		value string
		want  []string
	}{
		{value: "true", want: nil},
		{value: "outerHTML:#a", want: nil},
		{value: "afterend", want: nil},
		{value: "innerHTML target:#a", want: nil},
		{value: "inner:#a", want: []string{`unknown swap style "inner"`}},
	}

	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			got := checkOOBSpec(test.value)
			if !slices.Equal(got, test.want) {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestUnknownAttrMessages(t *testing.T) {
	tests := []struct {
		written string
		base    string
		want    string
	}{
		{written: "hx-tagret", base: "hx-tagret", want: `unknown htmx attribute "hx-tagret" (did you mean "hx-target"?)`},
		{written: "data-hx-tagret", base: "hx-tagret", want: `unknown htmx attribute "data-hx-tagret" (did you mean "data-hx-target"?)`},
		{written: "hx-on-click", base: "hx-on-click", want: `unknown htmx attribute "hx-on-click" (event handlers are written hx-on:<event> or hx-on::<htmx-event>)`},
		{written: "hx-status:abc", base: "hx-status:abc", want: `unknown htmx attribute "hx-status:abc" (status codes are written like 404, 40x or 4xx)`},
		{written: "hx-completely-made-up", base: "hx-completely-made-up", want: `unknown htmx attribute "hx-completely-made-up"`},
	}

	for _, test := range tests {
		t.Run(test.written, func(t *testing.T) {
			if got := unknownAttrMessage(test.written, test.base); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestValidateExtensions(t *testing.T) {
	if err := ValidateExtensions([]string{"sse", "ws", "preload"}); err != nil {
		t.Errorf("shipped extensions rejected: %v", err)
	}

	if err := ValidateExtensions([]string{"sse", "morph"}); err == nil {
		t.Error("unknown extension accepted")
	}
}
