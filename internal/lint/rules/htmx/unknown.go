package htmx

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

// UnknownAttr flags hx-* attributes that neither htmx core nor a shipped
// extension reads. htmx ignores them silently.
type UnknownAttr struct{}

func (UnknownAttr) Name() string {
	return "htmx/unknown-attr"
}

func (UnknownAttr) Check(pass *lint.Pass, node parser.Node) {
	element, isElement := node.(*parser.Element)
	if !isElement {
		return
	}

	for _, attribute := range lint.StaticAttributes(element) {
		base, isHtmx := BaseName(attribute)
		if !isHtmx || isKnownName(base) {
			continue
		}

		if _, isRemoved := lookupRemoval(attribute); isRemoved {
			continue
		}

		pass.Report(lint.Diagnostic{
			Message:  unknownAttrMessage(attribute.Name, base),
			Severity: lint.SeverityError,
			Range:    attribute.NameRange,
		})
	}
}

// unknownAttrMessage names the attribute as written. Suggestions keep the
// data- prefix when the author used it.
func unknownAttrMessage(written, base string) string {
	message := fmt.Sprintf("unknown htmx attribute %q", written)

	if strings.HasPrefix(base, eventAttribute) {
		return message + " (event handlers are written hx-on:<event> or hx-on::<htmx-event>)"
	}

	if strings.HasPrefix(base, statusAttribute) {
		return message + " (status codes are written like 404, 40x or 4xx)"
	}

	suggestion, hasSuggestion := lint.ClosestMatch(base, sortedKnownAttributes)
	if !hasSuggestion {
		return message
	}

	if strings.HasPrefix(written, dataAttributePrefix) {
		suggestion = dataAttributePrefix + strings.TrimPrefix(suggestion, attributePrefix)
	}

	return fmt.Sprintf("%s (did you mean %q?)", message, suggestion)
}

// sortedKnownAttributes keeps suggestions deterministic when two names are
// equally close.
var sortedKnownAttributes = slices.Sorted(maps.Keys(knownAttributes))
