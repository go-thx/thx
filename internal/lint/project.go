package lint

import (
	"maps"
	"slices"

	parser "github.com/a-h/templ/parser/v2"
)

const (
	idAttribute       = "id"
	sourceAttribute   = "src"
	scriptElementName = "script"
)

// Project holds facts gathered from every templ file of the module a linted
// file belongs to, so rules can see markup that lives in other files, such as
// the layout a partial is swapped into. It is gathered on first use.
type Project struct {
	collect     func() []*parser.TemplateFile
	ids         map[string]bool
	scripts     []string
	isCollected bool
}

// HasID reports whether any template of the module declares a static id.
func (p *Project) HasID(id string) bool {
	p.ensureCollected()

	return p.ids[id]
}

// IDs returns every static id of the module, sorted.
func (p *Project) IDs() []string {
	p.ensureCollected()

	return slices.Sorted(maps.Keys(p.ids))
}

// ScriptSources returns the src of every <script> in the module, as written:
// a static URL, or the Go source of a { … } expression.
func (p *Project) ScriptSources() []string {
	p.ensureCollected()

	return p.scripts
}

func (p *Project) ensureCollected() {
	if p.isCollected {
		return
	}

	p.isCollected = true
	p.ids = map[string]bool{}

	for _, templateFile := range p.collect() {
		Walk(templateFile, p.collectNode)
	}
}

func (p *Project) collectNode(node parser.Node) {
	switch typed := node.(type) {
	case *parser.Element:
		attributes := StaticAttributes(typed)
		p.collectIDs(attributes)

		if typed.Name == scriptElementName {
			p.collectScriptSource(attributes)
		}
	case *parser.ScriptElement:
		p.collectScriptSource(FlattenAttributes(typed.Attributes))
	}
}

func (p *Project) collectIDs(attributes []StaticAttribute) {
	for _, attribute := range attributes {
		if attribute.Name == idAttribute && attribute.HasStaticValue {
			p.ids[attribute.Value] = true
		}
	}
}

func (p *Project) collectScriptSource(attributes []StaticAttribute) {
	for _, attribute := range attributes {
		if attribute.Name != sourceAttribute {
			continue
		}

		switch {
		case attribute.HasStaticValue:
			p.scripts = append(p.scripts, attribute.Value)
		case attribute.HasExpression:
			p.scripts = append(p.scripts, attribute.Expression)
		}
	}
}
