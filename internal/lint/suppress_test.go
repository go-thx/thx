package lint

import (
	"slices"
	"testing"

	parser "github.com/a-h/templ/parser/v2"
)

// everyElement reports each element under its own rule name, so tests can see
// which diagnostics survive suppression.
type everyElement struct {
	name string
}

func (r everyElement) Name() string {
	return r.name
}

func (r everyElement) Check(pass *Pass, node parser.Node) {
	if element, isElement := node.(*parser.Element); isElement {
		pass.Report(Diagnostic{Message: element.Name, Range: element.NameRange})
	}
}

// everyAttribute reports each static attribute at its name, like the
// attribute rules do.
type everyAttribute struct{}

func (everyAttribute) Name() string {
	return "attribute"
}

func (everyAttribute) Check(pass *Pass, node parser.Node) {
	element, isElement := node.(*parser.Element)
	if !isElement {
		return
	}

	for _, attribute := range FlattenAttributes(element.Attributes) {
		pass.Report(Diagnostic{Message: attribute.Name, Range: attribute.NameRange})
	}
}

func TestIgnoreDirective(t *testing.T) {
	source := `package fixture

templ Page() {
	// thx-lint:ignore first
	<a></a>
	// thx-lint:ignore first, second
	<b></b>
	// thx-lint:ignorefirst
	<i></i>
	// thx-lint:ignore first
	<p>
		<span></span>
	</p>
	// thx-lint:ignore first, attribute
	<div
		id="tall"
		class={ "tall" }
	>
		<em id="inner"></em>
	</div>
}
`
	templateFile, err := parser.ParseString(source)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	rules := []Rule{everyElement{name: "first"}, everyElement{name: "second"}, everyAttribute{}}
	diagnostics := New().Run(&File{Path: "page.templ", Template: templateFile}, rules)

	var got []string
	for _, diagnostic := range diagnostics {
		got = append(got, diagnostic.Message+":"+diagnostic.Rule)
	}

	want := []string{
		"a:second",
		"i:first", "i:second",
		"p:second",
		"span:first", "span:second",
		"div:second",
		"em:first", "em:second", "id:attribute",
	}

	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
