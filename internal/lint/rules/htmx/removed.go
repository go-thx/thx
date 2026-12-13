package htmx

import (
	"fmt"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

// removal describes an htmx 2 attribute that htmx 4 no longer supports.
type removal struct {
	hint     string
	severity lint.Severity
}

// removedAttributes follows the htmx 4 migration guide. The legacy sse-* and
// ws-* names still work through a compatibility shim in the extensions (with a
// console warning), so they are warnings; everything else is silently ignored
// by htmx 4 and is an error.
//
// hx-disable is deliberately absent: it still exists but changed meaning (it
// is the old hx-disabled-elt; the old hx-disable is now hx-ignore), which no
// static check can tell apart.
var removedAttributes = map[string]removal{
	"hx-disabled-elt": {hint: "use hx-disable, which now disables elements during requests", severity: lint.SeverityError},
	"hx-vars":         {hint: "use hx-vals with the js: prefix", severity: lint.SeverityError},
	"hx-params":       {hint: "filter parameters in an htmx:config:request listener", severity: lint.SeverityError},
	"hx-prompt":       {hint: "moved to the hx-prompt extension, which thx does not ship; use hx-on instead", severity: lint.SeverityError},
	"hx-ext":          {hint: "extensions are enabled by including their script", severity: lint.SeverityError},
	"hx-inherit":      {hint: "inheritance is explicit; add the :inherited suffix to the parent attribute", severity: lint.SeverityError},
	"hx-disinherit":   {hint: "inheritance is explicit; add the :inherited suffix only where wanted", severity: lint.SeverityError},
	"hx-request":      {hint: "use hx-config", severity: lint.SeverityError},
	"hx-history":      {hint: "htmx 4 keeps no localStorage history cache", severity: lint.SeverityError},
	"sse-swap":        {hint: "unnamed SSE messages are swapped automatically, named events are dispatched as DOM events", severity: lint.SeverityError},
	"sse-connect":     {hint: "use hx-sse:connect", severity: lint.SeverityWarning},
	"sse-close":       {hint: "use hx-sse:close", severity: lint.SeverityWarning},
	"ws-connect":      {hint: "use hx-ws:connect", severity: lint.SeverityWarning},
	"ws-send":         {hint: "use hx-ws:send", severity: lint.SeverityWarning},
}

// lookupRemoval finds the removal entry for an attribute, matching hx-*
// attributes by base name and legacy extension attributes verbatim.
func lookupRemoval(attribute lint.StaticAttribute) (removal, bool) {
	name := attribute.Name
	if base, isHtmx := baseName(attribute); isHtmx {
		name = base
	}

	entry, isRemoved := removedAttributes[name]

	return entry, isRemoved
}

// RemovedAttr flags htmx 2 attributes that htmx 4 dropped or deprecated.
type RemovedAttr struct{}

func (RemovedAttr) Name() string {
	return "htmx/removed-attr"
}

func (RemovedAttr) Check(node parser.Node, report lint.Reporter) {
	element, isElement := node.(*parser.Element)
	if !isElement {
		return
	}

	for _, attribute := range lint.StaticAttributes(element) {
		entry, isRemoved := lookupRemoval(attribute)
		if !isRemoved {
			continue
		}

		report(lint.Diagnostic{
			Message:  fmt.Sprintf("%s is %s in htmx 4: %s", attribute.Name, removalVerb(entry.severity), entry.hint),
			Severity: entry.severity,
			Range:    attribute.NameRange,
		})
	}
}

func removalVerb(severity lint.Severity) string {
	if severity == lint.SeverityWarning {
		return "deprecated"
	}

	return "removed"
}
