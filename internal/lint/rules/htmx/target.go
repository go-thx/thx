package htmx

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

const idSelectorPrefix = "#"

// selectorAttributes take a selector for elements on the current page.
var selectorAttributes = []string{"hx-target", "hx-indicator", "hx-include", "hx-disable"}

// idSelectorPattern matches a plain id selector. Extended selectors (this,
// closest, find, next, previous, …) and compound selectors are not checked.
var idSelectorPattern = regexp.MustCompile(`^#([\w-]+)$`)

// TargetExists flags id selectors that match no static id anywhere in the
// module. Ids are collected project-wide because thx partials routinely
// target elements of a layout in another file. It is a warning: ids set
// through dynamic values, spreads or Go code are invisible.
type TargetExists struct{}

func (TargetExists) Name() string {
	return "htmx/target-exists"
}

func (TargetExists) Check(pass *lint.Pass, node parser.Node) {
	project := pass.File.Project
	if project == nil {
		return
	}

	element, isElement := node.(*parser.Element)
	if !isElement {
		return
	}

	for _, attribute := range lint.StaticAttributes(element) {
		base, isHtmx := BaseName(attribute)
		if !isHtmx || !attribute.HasStaticValue || !slices.Contains(selectorAttributes, base) {
			continue
		}

		selector := strings.TrimSpace(attribute.Value)
		match := idSelectorPattern.FindStringSubmatch(selector)
		if match == nil || project.HasID(match[1]) {
			continue
		}

		message := fmt.Sprintf("%s %q matches no static id in this module", base, selector)
		pass.Report(lint.Diagnostic{
			Message:  lint.WithSuggestion(message, selector, idSelectors(project.IDs())),
			Severity: lint.SeverityWarning,
			Range:    attribute.ValueRange,
		})
	}
}

func idSelectors(ids []string) []string {
	selectors := make([]string, len(ids))
	for index, id := range ids {
		selectors[index] = idSelectorPrefix + id
	}

	return selectors
}
