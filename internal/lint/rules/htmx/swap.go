package htmx

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

const (
	swapAttribute    = "hx-swap"
	swapOOBAttribute = "hx-swap-oob"
	oobDefaultValue  = "true"
	targetKeySuffix  = "Target"
)

// swapStyles are the styles htmx 4 core swaps itself. Anything else is handed
// to extension handle_swap hooks, none of which thx ships, and otherwise
// throws "Unknown swap style" at runtime.
var swapStyles = []string{
	"innerHTML", "outerHTML", "textContent", "innerMorph", "outerMorph", "outerSync",
	"beforebegin", "afterbegin", "beforeend", "afterend",
	"before", "after", "prepend", "append",
	"delete", "none",
}

// modifierKind decides which values a swap modifier accepts.
type modifierKind int

const (
	durationModifier modifierKind = iota
	booleanModifier
	positionModifier
	selectorModifier
	numberModifier
	textModifier
)

// swapModifiers are the swap spec keys htmx 4 reads. Unknown keys are parsed
// and then silently ignored.
var swapModifiers = map[string]modifierKind{
	"swap":         durationModifier,
	"settle":       durationModifier,
	"transition":   booleanModifier,
	"ignoreTitle":  booleanModifier,
	"focusScroll":  booleanModifier,
	"strip":        booleanModifier,
	"swapEmpty":    booleanModifier,
	"scroll":       positionModifier,
	"show":         positionModifier,
	"scrollTarget": selectorModifier,
	"showTarget":   selectorModifier,
	"target":       selectorModifier,
}

var sortedSwapModifiers = slices.Sorted(maps.Keys(swapModifiers))

// durationPattern mirrors htmx.parseInterval.
var durationPattern = regexp.MustCompile(`^[0-9.]+(ms|s|m)?$`)

// leadingModifierPattern mirrors parseSwapSpec: a leading token without a colon is
// the style, anything else is a modifier list.
var leadingModifierPattern = regexp.MustCompile(`^\S*:`)

// SwapSyntax validates static hx-swap and hx-swap-oob values against the
// htmx 4 swap grammar.
type SwapSyntax struct{}

func (SwapSyntax) Name() string {
	return "htmx/swap-syntax"
}

func (SwapSyntax) Check(pass *lint.Pass, node parser.Node) {
	element, isElement := node.(*parser.Element)
	if !isElement {
		return
	}

	for _, attribute := range lint.StaticAttributes(element) {
		base, isHtmx := BaseName(attribute)
		if !isHtmx || !attribute.HasStaticValue {
			continue
		}

		var problems []string
		switch base {
		case swapAttribute:
			problems = checkSwapSpec(strings.TrimSpace(attribute.Value))
		case swapOOBAttribute:
			problems = checkOOBSpec(strings.TrimSpace(attribute.Value))
		}

		for _, problem := range problems {
			pass.Report(lint.Diagnostic{
				Message:  fmt.Sprintf("%s: %s", base, problem),
				Severity: lint.SeverityError,
				Range:    attribute.ValueRange,
			})
		}
	}
}

// checkOOBSpec handles the extra hx-swap-oob forms: "true", and the compact
// "style:selector" form without spaces.
func checkOOBSpec(value string) []string {
	if value == "" || value == oobDefaultValue {
		return nil
	}

	if !strings.Contains(value, " ") {
		style, _, _ := strings.Cut(value, ":")

		return checkStyle(style)
	}

	return checkSwapSpec(value)
}

func checkSwapSpec(value string) []string {
	if value == "" || strings.HasPrefix(value, "{") {
		return nil
	}

	var problems []string
	modifiers := value
	if !leadingModifierPattern.MatchString(value) {
		style, rest, _ := strings.Cut(value, " ")
		problems = append(problems, checkStyle(style)...)
		modifiers = rest
	}

	for _, token := range splitModifiers(modifiers) {
		problems = append(problems, checkModifier(token)...)
	}

	return problems
}

func checkStyle(style string) []string {
	if style == "" || slices.Contains(swapStyles, style) {
		return nil
	}

	return []string{lint.WithSuggestion(fmt.Sprintf("unknown swap style %q", style), style, swapStyles)}
}

func checkModifier(token string) []string {
	key, value, hasValue := strings.Cut(token, ":")
	value = unquote(value)

	kind, isKnown := swapModifiers[key]
	if !isKnown {
		return []string{lint.WithSuggestion(fmt.Sprintf("unknown modifier %q", key), key, sortedSwapModifiers)}
	}

	if !hasValue {
		if kind == booleanModifier {
			return nil
		}

		return []string{fmt.Sprintf("modifier %s needs a value", key)}
	}

	if problem, isInvalid := checkModifierValue(key, kind, value); isInvalid {
		return []string{problem}
	}

	return nil
}

func checkModifierValue(key string, kind modifierKind, value string) (string, bool) {
	switch kind {
	case durationModifier:
		if !durationPattern.MatchString(value) {
			return fmt.Sprintf("%s:%s is not a duration like 100ms or 1s", key, value), true
		}
	case booleanModifier:
		if value != "true" && value != "false" {
			return fmt.Sprintf("%s:%s must be true or false", key, value), true
		}
	case positionModifier:
		return checkPosition(key, value)
	case selectorModifier:
		if value == "" {
			return fmt.Sprintf("modifier %s needs a selector", key), true
		}
	}

	return "", false
}

// checkPosition validates scroll/show, pointing htmx 2 "selector:position"
// values to the separate *Target modifier htmx 4 requires.
func checkPosition(key, value string) (string, bool) {
	if value == "top" || value == "bottom" {
		return "", false
	}

	selector, position, isCombined := cutLast(value, ":")
	if isCombined && (position == "top" || position == "bottom") {
		return fmt.Sprintf("%s:%s is htmx 2 syntax; use %s:%s %s%s:%s",
			key, value, key, position, key, targetKeySuffix, selector), true
	}

	return fmt.Sprintf("%s:%s must be top or bottom", key, value), true
}

func cutLast(value, separator string) (before, after string, found bool) {
	index := strings.LastIndex(value, separator)
	if index < 0 {
		return value, "", false
	}

	return value[:index], value[index+len(separator):], true
}
