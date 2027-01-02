package html_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/go-thx/thx/internal/lint/linttest"
	"github.com/go-thx/thx/internal/lint/rules/html"
)

func TestDuplicateAttr(t *testing.T) {
	linttest.Run(t, "testdata/duplicate-attr", html.DuplicateAttr{})
}

func TestInlineStyle(t *testing.T) {
	linttest.Run(t, "testdata/inline-style", html.InlineStyle{})
}

func TestDeniedElement(t *testing.T) {
	linttest.Run(t, "testdata/denied-element", html.DeniedElement{Names: []string{"ui-row", "ui-col", "ui-grid", "style"}})
}

func TestUnknownClass(t *testing.T) {
	classes := html.NewClassSet([]string{"gap-md", "md:gap-0", "stack"})
	linttest.Run(t, "testdata/unknown-class", html.UnknownClass{Classes: classes})
}

func TestUnconfiguredRulesAreSilent(t *testing.T) {
	linttest.Run(t, "testdata/unconfigured", html.DeniedElement{}, html.UnknownClass{})
}

func TestStylesheetClasses(t *testing.T) {
	tests := []struct {
		name       string
		stylesheet string
		want       []string
	}{
		{
			name:       "plain and compound selectors",
			stylesheet: `.a, div.b > .c:hover, .d.e { color: red }`,
			want:       []string{"a", "b", "c", "d", "e"},
		},
		{
			name:       "escaped characters",
			stylesheet: `.md\:gap-0 {} .w-1\/2 {} .w-0\.5 {} .\31 0 {}`,
			want:       []string{"md:gap-0", "w-1/2", "w-0.5", "10"},
		},
		{
			name:       "declarations and at-rule preludes",
			stylesheet: `@import url(a.css); .a { width: 1.5rem; background: url(x.png) } @media (min-width: 40.5em) { .b { margin: .5em } }`,
			want:       []string{"a", "b"},
		},
		{
			name:       "nested rules",
			stylesheet: `.card { padding: 0; .title { margin: 0 } &.is-open { display: block } }`,
			want:       []string{"card", "title", "is-open"},
		},
		{
			name:       "comments, strings and attribute selectors",
			stylesheet: `/* .commented {} */ [data-x=".y"] .a::before { content: ".z {" } a[href$=".pdf"].b {}`,
			want:       []string{"a", "b"},
		},
		{
			name:       "functional pseudo-classes",
			stylesheet: `:is(.a, .b) :not(.c) {}`,
			want:       []string{"a", "b", "c"},
		},
		{
			name:       "keyframe selectors and numbers",
			stylesheet: `@keyframes spin { 0% {} 50.5% {} to {} } .-x {} .--y {} .-1 {}`,
			want:       []string{"-x", "--y"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := html.StylesheetClasses(test.stylesheet)
			if !slices.Equal(got, test.want) {
				t.Errorf("got [%s], want [%s]", strings.Join(got, " "), strings.Join(test.want, " "))
			}
		})
	}
}

func TestLoadClassSetMissingFile(t *testing.T) {
	if _, err := html.LoadClassSet([]string{"testdata/missing.css"}); err == nil {
		t.Fatal("got no error for a missing stylesheet")
	}
}
