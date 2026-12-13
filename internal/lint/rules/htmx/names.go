// Package htmx implements checks for htmx 4 attributes and values.
//
// The tables below mirror htmx 4.0.0 and the extensions thx ships assets for
// (internal/test/gen/assets). names_test.go fails when the vendored build no
// longer contains a listed name.
package htmx

import (
	"regexp"
	"strings"

	"github.com/go-thx/thx/internal/lint"
)

const (
	attributePrefix     = "hx-"
	dataAttributePrefix = "data-hx-"
	eventAttribute      = "hx-on"
	statusAttribute     = "hx-status:"
	metaCharacter       = ":"
)

// coreAttributes are the attributes read by htmx core.
var coreAttributes = []string{
	"hx-action", "hx-boost", "hx-config", "hx-confirm", "hx-delete",
	"hx-disable", "hx-encoding", "hx-get", "hx-headers", "hx-history-elt",
	"hx-ignore", "hx-include", "hx-indicator", "hx-method", "hx-morph-skip",
	"hx-morph-skip-children", "hx-patch", "hx-post", "hx-preserve",
	"hx-push-url", "hx-put", "hx-query", "hx-replace-url", "hx-select",
	"hx-select-oob", "hx-swap", "hx-swap-oob", "hx-sync", "hx-target",
	"hx-trigger", "hx-validate", "hx-vals",
}

// extensionAttributes are the attributes added by the extensions thx ships.
var extensionAttributes = map[string][]string{
	"sse":     {"hx-sse", "hx-sse:connect", "hx-sse:close"},
	"ws":      {"hx-ws", "hx-ws:connect", "hx-ws:send"},
	"preload": {"hx-preload"},
}

// inheritanceSuffixes may follow any attribute name, longest first so the
// combined form is stripped as a whole.
var inheritanceSuffixes = []string{":inherited:append", ":inherited", ":append"}

// statusPattern matches the codes hx-status:<code> is looked up with: an exact
// status (404), or a class with one or two wildcards (40x, 4xx).
var statusPattern = regexp.MustCompile(`^[1-5]([0-9]{2}|[0-9]x|xx)$`)

// knownAttributes is the set of all core and extension attribute names.
var knownAttributes = buildKnownAttributes()

func buildKnownAttributes() map[string]bool {
	known := make(map[string]bool, len(coreAttributes))
	for _, name := range coreAttributes {
		known[name] = true
	}

	for _, names := range extensionAttributes {
		for _, name := range names {
			known[name] = true
		}
	}

	return known
}

// BaseName reduces an attribute name to the form htmx looks up: the data-
// prefix and inheritance suffixes removed, e.g. "hx-swap" for
// data-hx-swap:inherited. It reports false for non-htmx attributes.
func BaseName(attribute lint.StaticAttribute) (string, bool) {
	name := attribute.Name
	if rest, hasDataPrefix := strings.CutPrefix(name, dataAttributePrefix); hasDataPrefix {
		name = attributePrefix + rest
	}

	if !strings.HasPrefix(name, attributePrefix) {
		return "", false
	}

	for _, suffix := range inheritanceSuffixes {
		if base, hasSuffix := strings.CutSuffix(name, suffix); hasSuffix {
			return base, true
		}
	}

	return name, true
}

// isKnownName reports whether htmx or a shipped extension reads the base name.
func isKnownName(base string) bool {
	if knownAttributes[base] || base == eventAttribute {
		return true
	}

	if event, isEvent := strings.CutPrefix(base, eventAttribute+metaCharacter); isEvent {
		return strings.TrimPrefix(event, metaCharacter) != ""
	}

	if status, isStatus := strings.CutPrefix(base, statusAttribute); isStatus {
		return statusPattern.MatchString(status)
	}

	return false
}
