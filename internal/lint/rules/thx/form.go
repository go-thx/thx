package thx

import (
	"fmt"
	"slices"
	"strings"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
	"github.com/go-thx/thx/internal/lint/routetable"
)

const formElementName = "form"

// nonSubmittingTypes lists, per control element, the type values that never
// submit their name.
var nonSubmittingTypes = map[string][]string{
	"input":    {"button", "reset", "image"},
	"button":   {"button", "reset"},
	"select":   nil,
	"textarea": nil,
}

// FormUnknownField flags form controls whose name the target route does not
// declare. A body (POST, PUT, PATCH) goes to the form decoder, which rejects
// unknown keys with 400 Bad Request. GET and DELETE send the fields as query
// parameters, which the query decoder silently drops.
type FormUnknownField struct{}

// fieldCheck is how a route receives a form's fields: the keys it decodes
// them with and what an unknown field costs.
type fieldCheck struct {
	route       routetable.Route
	keys        *routetable.Keys
	severity    lint.Severity
	consequence string
}

func (FormUnknownField) Name() string {
	return "thx/form-unknown-field"
}

func (FormUnknownField) Check(pass *lint.Pass, node parser.Node) {
	routes := pass.File.Routes
	if routes == nil {
		return
	}

	form, isElement := node.(*parser.Element)
	if !isElement || form.Name != formElementName {
		return
	}

	check, isResolved := submittedFields(routes, form)
	if !isResolved {
		return
	}

	for _, control := range collectControlNames(form.Children, nil) {
		if check.keys.Accepts(control.Value) {
			continue
		}

		message := fmt.Sprintf("%s does not accept the form field %q, %s", routes.Helper(check.route), control.Value, check.consequence)
		pass.Report(lint.Diagnostic{
			Message:  lint.WithSuggestion(message, control.Value, check.keys.Patterns()),
			Severity: check.severity,
			Range:    control.ValueRange,
		})
	}
}

// submittedFields finds how the form's fields are received: through the
// first request target that resolves to a route with known keys.
func submittedFields(routes *routetable.FileRoutes, form *parser.Element) (fieldCheck, bool) {
	for _, target := range requestTargets(form) {
		route, isResolved := targetRoute(routes, target)
		if !isResolved {
			continue
		}

		if check, isKnown := fieldCheckFor(route); isKnown {
			return check, true
		}
	}

	return fieldCheck{}, false
}

// fieldCheckFor picks the keys the route decodes the fields with, by where
// the request carries them.
func fieldCheckFor(route routetable.Route) (fieldCheck, bool) {
	switch route.Method {
	case methodPost, methodPut, methodPatch:
		check := fieldCheck{
			route:       route,
			keys:        route.Form,
			severity:    lint.SeverityError,
			consequence: "so submitting fails with 400",
		}

		return check, route.Form != nil
	case methodGet, methodDelete:
		check := fieldCheck{
			route:       route,
			keys:        route.Query,
			severity:    lint.SeverityWarning,
			consequence: "which is sent as a query parameter the handler never sees",
		}

		return check, route.Query != nil
	default:
		return fieldCheck{}, false
	}
}

// targetRoute resolves a request target to a route it may reach, through
// either a route helper expression or a literal URL.
func targetRoute(routes *routetable.FileRoutes, target requestTarget) (routetable.Route, bool) {
	if target.attribute.HasExpression {
		route, isResolved := routes.Resolve(target.attribute.Expression)

		return route, isResolved && target.allows(route)
	}

	path, isLocal := localPath(target)
	if !isLocal {
		return routetable.Route{}, false
	}

	route := firstAllowed(target, routes.Table.Match(path))
	if route == nil {
		return routetable.Route{}, false
	}

	return *route, true
}

// collectControlNames gathers the static name attributes of the controls a
// form submits. Nested forms are invalid HTML and own their controls.
func collectControlNames(nodes []parser.Node, names []lint.StaticAttribute) []lint.StaticAttribute {
	for _, node := range nodes {
		element, isElement := node.(*parser.Element)
		if isElement && element.Name == formElementName {
			continue
		}

		if isElement {
			if name, isSubmitted := submittedName(element); isSubmitted {
				names = append(names, name)
			}
		}

		if composite, isComposite := node.(parser.CompositeNode); isComposite {
			names = collectControlNames(composite.ChildNodes(), names)
		}
	}

	return names
}

// submittedName returns the static name a control submits under. Controls
// bound to another form through the form attribute are skipped.
func submittedName(element *parser.Element) (lint.StaticAttribute, bool) {
	skippedTypes, isControl := nonSubmittingTypes[element.Name]
	if !isControl {
		return lint.StaticAttribute{}, false
	}

	attributes := lint.StaticAttributes(element)
	controlType := strings.ToLower(staticValue(attributes, "type", ""))
	if lint.HasAttr(element, "form") || slices.Contains(skippedTypes, controlType) {
		return lint.StaticAttribute{}, false
	}

	for _, attribute := range attributes {
		if attribute.Name == "name" && attribute.HasStaticValue && attribute.Value != "" {
			return attribute, true
		}
	}

	return lint.StaticAttribute{}, false
}
