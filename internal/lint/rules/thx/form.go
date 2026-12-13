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

// FormUnknownField flags form controls whose name the target route's input
// type does not declare. The form decoder rejects unknown keys, so submitting
// the form fails with 400 Bad Request.
type FormUnknownField struct{}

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

	route, isResolved := submittedRoute(routes, form)
	if !isResolved {
		return
	}

	for _, control := range collectControlNames(form.Children, nil) {
		if route.Form.Accepts(control.Value) {
			continue
		}

		message := fmt.Sprintf("%s does not accept the form field %q, so submitting fails with 400", routes.Helper(route), control.Value)
		pass.Report(lint.Diagnostic{
			Message:  lint.WithSuggestion(message, control.Value, route.Form.Patterns()),
			Severity: lint.SeverityError,
			Range:    control.ValueRange,
		})
	}
}

// submittedRoute finds the route the form posts its fields to: the first
// request target that resolves to a route decoding a body.
func submittedRoute(routes *routetable.FileRoutes, form *parser.Element) (routetable.Route, bool) {
	for _, target := range requestTargets(form) {
		route, isResolved := targetRoute(routes, target)
		if isResolved && route.Form != nil {
			return route, true
		}
	}

	return routetable.Route{}, false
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
