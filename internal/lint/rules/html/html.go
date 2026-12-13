// Package html implements HTML-correctness checks for templ elements.
package html

import (
	"fmt"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

// DuplicateAttr flags an element that declares the same attribute name more
// than once. Only statically named attributes are considered.
type DuplicateAttr struct{}

func (DuplicateAttr) Name() string {
	return "html/duplicate-attr"
}

func (DuplicateAttr) Check(node parser.Node, report lint.Reporter) {
	element, isElement := node.(*parser.Element)
	if !isElement {
		return
	}

	seen := make(map[string]bool, len(element.Attributes))
	for _, attribute := range element.Attributes {
		static, isStatic := lint.StaticAttributeOf(attribute)
		if !isStatic {
			continue
		}

		name := static.Name
		if seen[name] {
			report(lint.Diagnostic{
				Message:  fmt.Sprintf("<%s> declares attribute %q more than once", element.Name, name),
				Severity: lint.SeverityError,
				Range:    element.NameRange,
			})

			continue
		}

		seen[name] = true
	}
}
