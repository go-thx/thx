// Package a11y implements accessibility checks for templ elements.
package a11y

import (
	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

// requiredAttr describes an attribute an element must statically declare.
type requiredAttr struct {
	element   string
	attribute string
	message   string
	severity  lint.Severity
}

// check reports when node is the described element and lacks the attribute.
// Elements with spread attributes are skipped, since the attribute may be
// supplied at runtime.
func (r requiredAttr) check(node parser.Node, report lint.Reporter) {
	element, isElement := node.(*parser.Element)
	if !isElement || element.Name != r.element || lint.HasSpread(element) {
		return
	}

	if lint.HasAttr(element, r.attribute) {
		return
	}

	report(lint.Diagnostic{
		Message:  r.message,
		Severity: r.severity,
		Range:    element.NameRange,
	})
}

// ImgAlt requires <img> elements to declare an alt attribute. An empty alt is
// valid (it marks the image as decorative); a missing one is not.
type ImgAlt struct{}

var imgAlt = requiredAttr{
	element:   "img",
	attribute: "alt",
	message:   "<img> is missing an alt attribute (use alt=\"\" for decorative images)",
	severity:  lint.SeverityError,
}

func (ImgAlt) Name() string {
	return "a11y/img-alt"
}

func (ImgAlt) Check(node parser.Node, report lint.Reporter) {
	imgAlt.check(node, report)
}

// AnchorHref requires <a> elements to declare an href. An anchor without href
// is not a link and is not keyboard focusable.
type AnchorHref struct{}

var anchorHref = requiredAttr{
	element:   "a",
	attribute: "href",
	message:   "<a> is missing an href attribute",
	severity:  lint.SeverityWarning,
}

func (AnchorHref) Name() string {
	return "a11y/anchor-href"
}

func (AnchorHref) Check(node parser.Node, report lint.Reporter) {
	anchorHref.check(node, report)
}

// ButtonType requires <button> to set an explicit type. Without it, a button
// inside a form defaults to type=submit, a common source of bugs.
type ButtonType struct{}

var buttonType = requiredAttr{
	element:   "button",
	attribute: "type",
	message:   "<button> is missing an explicit type (button, submit, or reset)",
	severity:  lint.SeverityWarning,
}

func (ButtonType) Name() string {
	return "a11y/button-type"
}

func (ButtonType) Check(node parser.Node, report lint.Reporter) {
	buttonType.check(node, report)
}

// HTMLLang requires the <html> element to declare a lang attribute so screen
// readers can select the correct pronunciation.
type HTMLLang struct{}

var htmlLang = requiredAttr{
	element:   "html",
	attribute: "lang",
	message:   "<html> is missing a lang attribute",
	severity:  lint.SeverityWarning,
}

func (HTMLLang) Name() string {
	return "a11y/html-lang"
}

func (HTMLLang) Check(node parser.Node, report lint.Reporter) {
	htmlLang.check(node, report)
}
