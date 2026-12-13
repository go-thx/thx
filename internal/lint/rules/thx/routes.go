package thx

import (
	"fmt"
	"strings"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
	"github.com/go-thx/thx/internal/lint/routetable"
)

// VerbMismatch flags request attributes pointing at a route registered for a
// different method, e.g. hx-post at a GET route. Such requests end in 405 or
// a missing route at runtime.
type VerbMismatch struct{}

func (VerbMismatch) Name() string {
	return "thx/verb-mismatch"
}

func (VerbMismatch) Check(pass *lint.Pass, node parser.Node) {
	eachTarget(pass, node, func(routes *routetable.FileRoutes, target requestTarget) {
		if target.attribute.HasExpression {
			checkExpressionVerb(pass, routes, target)
			return
		}

		checkLiteralVerb(pass, routes, target)
	})
}

func checkExpressionVerb(pass *lint.Pass, routes *routetable.FileRoutes, target requestTarget) {
	route, isResolved := routes.Resolve(target.attribute.Expression)
	if !isResolved || target.allows(route) {
		return
	}

	pass.Report(lint.Diagnostic{
		Message: fmt.Sprintf("%s expects %s, but %s is %s",
			target.label, describeMethods(target.allowedMethods), routes.Helper(route), describeMethod(route.Method)),
		Severity: lint.SeverityError,
		Range:    target.attribute.ExpressionRange,
	})
}

func checkLiteralVerb(pass *lint.Pass, routes *routetable.FileRoutes, target requestTarget) {
	path, isLocal := localPath(target)
	if !isLocal {
		return
	}

	matches := routes.Table.Match(path)
	if len(matches) == 0 || firstAllowed(target, matches) != nil {
		return
	}

	pass.Report(lint.Diagnostic{
		Message: fmt.Sprintf("%s expects %s, but %q is only served as %s",
			target.label, describeMethods(target.allowedMethods), path, describeMatches(matches)),
		Severity: lint.SeverityError,
		Range:    target.attribute.ValueRange,
	})
}

// LiteralRoute flags hard-coded URLs that match a generated route. The
// generated helper keeps the template in sync when the route moves.
type LiteralRoute struct{}

func (LiteralRoute) Name() string {
	return "thx/literal-route"
}

func (LiteralRoute) Check(pass *lint.Pass, node parser.Node) {
	eachTarget(pass, node, func(routes *routetable.FileRoutes, target requestTarget) {
		path, isLocal := localPath(target)
		if !isLocal {
			return
		}

		route := firstAllowed(target, routes.Table.Match(path))
		if route == nil {
			return
		}

		helper := routes.Helper(*route)
		pass.Report(lint.Diagnostic{
			Message:  fmt.Sprintf("%q is the route %s; use { %s.Path() } instead", path, helper, helper),
			Severity: lint.SeverityWarning,
			Range:    target.attribute.ValueRange,
		})
	})
}

// UnknownRoute flags same-origin URLs that match neither a generated route
// nor a static asset. It is a warning because handlers mounted on
// Router.Mux directly are invisible to the generator.
type UnknownRoute struct{}

func (UnknownRoute) Name() string {
	return "thx/unknown-route"
}

func (UnknownRoute) Check(pass *lint.Pass, node parser.Node) {
	eachTarget(pass, node, func(routes *routetable.FileRoutes, target requestTarget) {
		path, isLocal := localPath(target)
		if !isLocal || routes.Table.IsAsset(path) || len(routes.Table.Match(path)) > 0 {
			return
		}

		pass.Report(lint.Diagnostic{
			Message:  fmt.Sprintf("%q matches no generated route or asset", path),
			Severity: lint.SeverityWarning,
			Range:    target.attribute.ValueRange,
		})
	})
}

func firstAllowed(target requestTarget, routes []routetable.Route) *routetable.Route {
	for index := range routes {
		if target.allows(routes[index]) {
			return &routes[index]
		}
	}

	return nil
}

func describeMethod(method string) string {
	return describeMethods([]string{method})
}

func describeMethods(methods []string) string {
	return article(methods[0]) + " " + strings.Join(methods, " or ") + " route"
}

// article picks the article for a method as it is read aloud: "an SSE".
func article(method string) string {
	if method == methodSSE {
		return "an"
	}

	return "a"
}

func describeMatches(routes []routetable.Route) string {
	methods := make([]string, 0, len(routes))
	for _, route := range routes {
		methods = append(methods, route.Method)
	}

	return strings.Join(methods, ", ")
}
