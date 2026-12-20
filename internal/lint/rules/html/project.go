package html

import (
	"fmt"
	"slices"
	"strings"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

const classAttribute = "class"

// DeniedElement flags elements a project has ruled out, such as components it
// replaced with layout classes. It is silent unless Names is set.
type DeniedElement struct {
	// Names lists the denied tag names, lowercased.
	Names []string
}

func (DeniedElement) Name() string {
	return "html/denied-element"
}

func (r DeniedElement) Check(pass *lint.Pass, node parser.Node) {
	owner, hasAttributes := attributeOwnerOf(node)
	if !hasAttributes || !slices.Contains(r.Names, strings.ToLower(owner.name)) {
		return
	}

	pass.Report(lint.Diagnostic{
		Message:  fmt.Sprintf("<%s> is not allowed in this project", owner.name),
		Severity: lint.SeverityError,
		Range:    owner.reportRange,
	})
}

// UnknownClass flags static class tokens that no project stylesheet defines.
// Expression values, templ.KV and spreads are skipped, as they cannot be
// checked without evaluating Go code. It is silent unless Classes is set.
type UnknownClass struct {
	Classes ClassSet
}

func (UnknownClass) Name() string {
	return "html/unknown-class"
}

func (r UnknownClass) Check(pass *lint.Pass, node parser.Node) {
	owner, hasAttributes := attributeOwnerOf(node)
	if !hasAttributes || !r.Classes.IsConfigured() {
		return
	}

	for _, attribute := range lint.FlattenAttributes(owner.attributes) {
		if attribute.Name == classAttribute && attribute.HasStaticValue {
			r.checkValue(pass, attribute)
		}
	}
}

func (r UnknownClass) checkValue(pass *lint.Pass, attribute lint.StaticAttribute) {
	for class := range strings.FieldsSeq(attribute.Value) {
		if r.Classes.Has(class) {
			continue
		}

		message := fmt.Sprintf("class %q is not defined in the project stylesheets", class)
		pass.Report(lint.Diagnostic{
			Message:  lint.WithSuggestion(message, class, r.Classes.Names()),
			Severity: lint.SeverityError,
			Range:    attribute.ValueRange,
		})
	}
}
