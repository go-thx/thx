// Package html implements HTML-correctness checks for templ elements.
package html

import (
	"fmt"
	"maps"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

const scriptElementName = "script"

// DuplicateAttr flags an element that declares the same attribute name more
// than once. Only statically named attributes are considered.
type DuplicateAttr struct{}

func (DuplicateAttr) Name() string {
	return "html/duplicate-attr"
}

func (DuplicateAttr) Check(pass *lint.Pass, node parser.Node) {
	owner, hasAttributes := attributeOwnerOf(node)
	if !hasAttributes {
		return
	}

	checker := duplicateChecker{pass: pass, owner: owner}
	checker.check(owner.attributes, map[string]bool{})
}

// attributeOwner is a node that carries HTML attributes. templ parses
// <script> and <style> into their own node types, apart from *parser.Element.
type attributeOwner struct {
	name       string
	attributes []parser.Attribute
	// reportRange is where diagnostics point: the tag name, or the whole
	// element for node types that do not record one.
	reportRange parser.Range
}

func attributeOwnerOf(node parser.Node) (attributeOwner, bool) {
	switch typed := node.(type) {
	case *parser.Element:
		return attributeOwner{name: typed.Name, attributes: typed.Attributes, reportRange: typed.NameRange}, true
	case *parser.RawElement:
		return attributeOwner{name: typed.Name, attributes: typed.Attributes, reportRange: typed.Range}, true
	case *parser.ScriptElement:
		return attributeOwner{name: scriptElementName, attributes: typed.Attributes, reportRange: typed.Range}, true
	default:
		return attributeOwner{}, false
	}
}

type duplicateChecker struct {
	pass  *lint.Pass
	owner attributeOwner
}

// check walks attributes in order against the names that may already be
// declared, and adds every name the list may declare to declared. Each branch
// of a conditional block starts from the names declared before it, so the
// mutually exclusive branches never conflict with each other, while both are
// checked against the attributes around them.
func (c duplicateChecker) check(attributes []parser.Attribute, declared map[string]bool) {
	for _, attribute := range attributes {
		if conditional, isConditional := attribute.(*parser.ConditionalAttribute); isConditional {
			c.checkBranches(conditional, declared)
			continue
		}

		static, isStatic := lint.StaticAttributeOf(attribute)
		if !isStatic {
			continue
		}

		if declared[static.Name] {
			c.report(static.Name)
			continue
		}

		declared[static.Name] = true
	}
}

func (c duplicateChecker) checkBranches(conditional *parser.ConditionalAttribute, declared map[string]bool) {
	thenDeclared := maps.Clone(declared)
	elseDeclared := maps.Clone(declared)

	c.check(conditional.Then, thenDeclared)
	c.check(conditional.Else, elseDeclared)

	maps.Copy(declared, thenDeclared)
	maps.Copy(declared, elseDeclared)
}

func (c duplicateChecker) report(name string) {
	c.pass.Report(lint.Diagnostic{
		Message:  fmt.Sprintf("<%s> declares attribute %q more than once", c.owner.name, name),
		Severity: lint.SeverityError,
		Range:    c.owner.reportRange,
	})
}
