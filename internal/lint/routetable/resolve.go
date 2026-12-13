package routetable

import (
	"go/ast"
	"go/parser"
)

const (
	templPackage = "templ"
	queryMethod  = "Query"
)

// urlWrappers are templ functions that pass a URL through unchanged.
var urlWrappers = map[string]bool{
	"URL":     true,
	"SafeURL": true,
}

// pathAccessors turn a Route into its URL string.
var pathAccessors = map[string]bool{
	"Path":   true,
	"String": true,
}

// FileRoutes resolves route expressions in one templ file, which refers to
// the generated package under ImportName.
type FileRoutes struct {
	ImportName string
	Table      *Table
}

// Resolve finds the route a templ attribute expression points at, e.g.
// `templ.URL(routes.Public().PostLogin().Query("a", b).Path())`. Expressions
// it cannot follow statically (variables, helpers, parameters) report false.
func (f *FileRoutes) Resolve(expression string) (Route, bool) {
	syntax, err := parser.ParseExpr(expression)
	if err != nil {
		return Route{}, false
	}

	routeExpression, isPath := unwrapPathCall(unwrapURLWrappers(syntax))
	if !isPath {
		return Route{}, false
	}

	chain, isChain := f.helperChain(stripQueryCalls(routeExpression))
	if !isChain {
		return Route{}, false
	}

	return f.Table.Lookup(chain)
}

// Helper renders the generated helper call for a route as this file spells
// it.
func (f *FileRoutes) Helper(route Route) string {
	return route.Helper(f.ImportName)
}

func unwrapURLWrappers(expression ast.Expr) ast.Expr {
	for {
		call, isCall := expression.(*ast.CallExpr)
		if !isCall || len(call.Args) != 1 {
			return expression
		}

		selector, isSelector := call.Fun.(*ast.SelectorExpr)
		if !isSelector || !isPackage(selector.X, templPackage) || !urlWrappers[selector.Sel.Name] {
			return expression
		}

		expression = call.Args[0]
	}
}

// unwrapPathCall strips the final .Path() or .String() call.
func unwrapPathCall(expression ast.Expr) (ast.Expr, bool) {
	call, isCall := expression.(*ast.CallExpr)
	if !isCall || len(call.Args) != 0 {
		return nil, false
	}

	selector, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector || !pathAccessors[selector.Sel.Name] {
		return nil, false
	}

	return selector.X, true
}

func stripQueryCalls(expression ast.Expr) ast.Expr {
	for {
		call, isCall := expression.(*ast.CallExpr)
		if !isCall {
			return expression
		}

		selector, isSelector := call.Fun.(*ast.SelectorExpr)
		if !isSelector || selector.Sel.Name != queryMethod {
			return expression
		}

		expression = selector.X
	}
}

// helperChain unwinds routes.A().B().C() into [A, B, C], requiring the root
// to be this file's routes import.
func (f *FileRoutes) helperChain(expression ast.Expr) ([]string, bool) {
	var reversed []string

	for {
		call, isCall := expression.(*ast.CallExpr)
		if !isCall {
			return nil, false
		}

		selector, isSelector := call.Fun.(*ast.SelectorExpr)
		if !isSelector {
			return nil, false
		}

		reversed = append(reversed, selector.Sel.Name)

		if root, isIdent := selector.X.(*ast.Ident); isIdent {
			if root.Name != f.ImportName {
				return nil, false
			}

			return reverse(reversed), true
		}

		expression = selector.X
	}
}

func isPackage(expression ast.Expr, name string) bool {
	ident, isIdent := expression.(*ast.Ident)

	return isIdent && ident.Name == name
}

func reverse(names []string) []string {
	reversed := make([]string, len(names))
	for index, name := range names {
		reversed[len(names)-1-index] = name
	}

	return reversed
}
