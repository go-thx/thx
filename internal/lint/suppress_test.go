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
}
`
	templateFile, err := parser.ParseString(source)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	engine := New(everyElement{name: "first"}, everyElement{name: "second"})
	diagnostics := engine.Run(&File{Path: "page.templ", Template: templateFile})

	var got []string
	for _, diagnostic := range diagnostics {
		got = append(got, diagnostic.Message+":"+diagnostic.Rule)
	}

	want := []string{
		"a:second",
		"i:first", "i:second",
		"p:second",
		"span:first", "span:second",
	}

	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
