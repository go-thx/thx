package html

import (
	"fmt"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

const styleAttribute = "style"

// InlineStyle flags every style attribute, whether its value is static or an
// expression. Spreads and dynamic attribute names are skipped.
type InlineStyle struct{}

func (InlineStyle) Name() string {
	return "html/inline-style"
}

func (InlineStyle) Check(pass *lint.Pass, node parser.Node) {
	owner, hasAttributes := attributeOwnerOf(node)
	if !hasAttributes {
		return
	}

	for _, attribute := range lint.FlattenAttributes(owner.attributes) {
		if attribute.Name != styleAttribute {
			continue
		}

		pass.Report(lint.Diagnostic{
			Message:  fmt.Sprintf("<%s> uses a style attribute; move the styles to a stylesheet", owner.name),
			Severity: lint.SeverityError,
			Range:    attribute.NameRange,
		})
	}
}
