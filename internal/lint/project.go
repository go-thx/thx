package lint

import (
	"maps"
	"slices"

	parser "github.com/a-h/templ/parser/v2"
)

const idAttribute = "id"

// Project holds facts gathered from every templ file of the module a linted
// file belongs to, so rules can see markup that lives in other files, such as
// the layout a partial is swapped into. It is gathered on first use.
type Project struct {
	collect     func() []*parser.TemplateFile
	ids         map[string]bool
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

func (p *Project) ensureCollected() {
	if p.isCollected {
		return
	}

	p.isCollected = true
	p.ids = map[string]bool{}

	for _, templateFile := range p.collect() {
		collectIDs(templateFile, p.ids)
	}
}

func collectIDs(templateFile *parser.TemplateFile, ids map[string]bool) {
	Walk(templateFile, func(node parser.Node) {
		element, isElement := node.(*parser.Element)
		if !isElement {
			return
		}

		for _, attribute := range StaticAttributes(element) {
			if attribute.Name == idAttribute && attribute.HasStaticValue {
				ids[attribute.Value] = true
			}
		}
	})
}
