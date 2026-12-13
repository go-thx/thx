package htmx

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

const (
	triggerAttribute = "hx-trigger"
	everyEvent       = "every"
	filterOpening    = "["
	filterClosing    = "]"
	removedQueueKey  = "queue"
)

// triggerModifiers are the trigger spec keys htmx 4 reads. Unknown keys are
// parsed and then silently ignored.
var triggerModifiers = map[string]modifierKind{
	"once":       booleanModifier,
	"prevent":    booleanModifier,
	"stop":       booleanModifier,
	"halt":       booleanModifier,
	"consume":    booleanModifier,
	"changed":    booleanModifier,
	"capture":    booleanModifier,
	"passive":    booleanModifier,
	"delay":      durationModifier,
	"throttle":   durationModifier,
	"from":       selectorModifier,
	"target":     selectorModifier,
	"root":       selectorModifier,
	"threshold":  numberModifier,
	"rootMargin": textModifier,
}

var sortedTriggerModifiers = slices.Sorted(maps.Keys(triggerModifiers))

// triggerSpecPattern mirrors parseTriggerSpecs: the event name, with a filter
// attached directly to it, then the modifiers.
var triggerSpecPattern = regexp.MustCompile(`^\s*(\S+\[[^\]]*\]|\S+)\s*(.*?)\s*$`)

// TriggerSyntax validates static hx-trigger values against the htmx 4
// trigger grammar, where modifiers are HCON: a value ends at whitespace
// unless quoted.
type TriggerSyntax struct{}

func (TriggerSyntax) Name() string {
	return "htmx/trigger-syntax"
}

func (TriggerSyntax) Check(pass *lint.Pass, node parser.Node) {
	element, isElement := node.(*parser.Element)
	if !isElement {
		return
	}

	for _, attribute := range lint.StaticAttributes(element) {
		base, isHtmx := BaseName(attribute)
		if !isHtmx || base != triggerAttribute || !attribute.HasStaticValue {
			continue
		}

		for _, problem := range checkTriggerValue(attribute.Value) {
			pass.Report(lint.Diagnostic{
				Message:  fmt.Sprintf("%s: %s", base, problem),
				Severity: lint.SeverityError,
				Range:    attribute.ValueRange,
			})
		}
	}
}

func checkTriggerValue(value string) []string {
	var problems []string
	for _, spec := range splitTopLevel(value) {
		problems = append(problems, checkTriggerSpec(spec)...)
	}

	return problems
}

func checkTriggerSpec(spec string) []string {
	match := triggerSpecPattern.FindStringSubmatch(spec)
	if match == nil {
		return nil
	}

	event, modifiers := match[1], splitModifiers(match[2])

	if strings.Contains(event, filterOpening) && !strings.HasSuffix(event, filterClosing) {
		return []string{fmt.Sprintf("filter in %q is not closed with ]", event)}
	}

	var problems []string
	if event == everyEvent {
		if len(modifiers) == 0 || !durationPattern.MatchString(modifiers[0]) {
			return []string{"every needs an interval first, like every 2s"}
		}

		modifiers = modifiers[1:]
	}

	for index, token := range modifiers {
		problems = append(problems, checkTriggerModifier(event, token, previousToken(modifiers, index))...)
	}

	return problems
}

func checkTriggerModifier(event, token, previous string) []string {
	key, value, hasValue := strings.Cut(token, ":")
	value = unquote(value)

	kind, isKnown := triggerModifiers[key]
	if !isKnown {
		return []string{unknownTriggerModifierMessage(event, key, previous)}
	}

	if !hasValue {
		if kind == booleanModifier {
			return nil
		}

		return []string{fmt.Sprintf("modifier %s needs a value", key)}
	}

	if problem, isInvalid := checkTriggerModifierValue(key, kind, value); isInvalid {
		return []string{problem}
	}

	return nil
}

func checkTriggerModifierValue(key string, kind modifierKind, value string) (string, bool) {
	switch kind {
	case numberModifier:
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return fmt.Sprintf("%s:%s is not a number", key, value), true
		}

		return "", false
	case textModifier:
		return "", false
	default:
		return checkModifierValue(key, kind, value)
	}
}

// unknownTriggerModifierMessage explains the common htmx 2 leftovers: an
// unquoted multi-word selector, a filter after the modifiers, and queue.
func unknownTriggerModifierMessage(event, key, previous string) string {
	previousKey, previousValue, previousHasValue := strings.Cut(previous, ":")
	isBareSelector := triggerModifiers[previousKey] == selectorModifier && previousHasValue && !isQuoted(previousValue)

	switch {
	case isBareSelector:
		return fmt.Sprintf("%s %s is read as %s plus an unknown modifier %q; quote the selector: %s:\"%s %s\"",
			previous, key, previous, key, previousKey, previousValue, key)
	case strings.HasPrefix(key, filterOpening):
		return fmt.Sprintf("filter %s must follow the event name directly: %s%s", key, event, key)
	case key == removedQueueKey:
		return "the queue modifier was removed in htmx 4; use hx-sync"
	default:
		return lint.WithSuggestion(fmt.Sprintf("unknown modifier %q", key), key, sortedTriggerModifiers)
	}
}

func previousToken(tokens []string, index int) string {
	if index == 0 {
		return ""
	}

	return tokens[index-1]
}

func isQuoted(value string) bool {
	return unquote(value) != value || strings.HasPrefix(value, hyperscriptOpening)
}
