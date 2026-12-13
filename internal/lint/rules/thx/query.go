package thx

import (
	"fmt"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

// goCodeWrapper turns a {{ … }} statement block into an expression, so it
// parses like every other templ expression.
const (
	goCodeWrapperOpening = "func() {\n"
	goCodeWrapperClosing = "\n}"
)

// QueryUnknownParam flags Query calls on a route helper whose literal key the
// route's query type does not declare. The query decoder ignores unknown keys,
// so the parameter is silently dropped.
type QueryUnknownParam struct{}

func (QueryUnknownParam) Name() string {
	return "thx/query-unknown-param"
}

func (QueryUnknownParam) Check(pass *lint.Pass, node parser.Node) {
	routes := pass.File.Routes
	if routes == nil {
		return
	}

	for _, expression := range goExpressions(node) {
		for _, queryKey := range routes.QueryKeys(expression.Value) {
			query := queryKey.Route.Query
			if query == nil || query.Accepts(queryKey.Key) {
				continue
			}

			message := fmt.Sprintf("%s has no query parameter %q; the handler never sees it", routes.Helper(queryKey.Route), queryKey.Key)
			pass.Report(lint.Diagnostic{
				Message:  lint.WithSuggestion(message, queryKey.Key, query.Patterns()),
				Severity: lint.SeverityWarning,
				Range:    expression.Range,
			})
		}
	}
}

// goExpressions lists the Go expressions a node evaluates: attribute values,
// { … } output, @component(…) calls and {{ … }} code blocks.
func goExpressions(node parser.Node) []parser.Expression {
	switch typed := node.(type) {
	case *parser.Element:
		return attributeExpressions(typed)
	case *parser.StringExpression:
		return []parser.Expression{typed.Expression}
	case *parser.TemplElementExpression:
		return []parser.Expression{typed.Expression}
	case *parser.CallTemplateExpression:
		return []parser.Expression{typed.Expression}
	case *parser.GoCode:
		wrapped := typed.Expression
		wrapped.Value = goCodeWrapperOpening + wrapped.Value + goCodeWrapperClosing

		return []parser.Expression{wrapped}
	default:
		return nil
	}
}

func attributeExpressions(element *parser.Element) []parser.Expression {
	var expressions []parser.Expression
	for _, attribute := range lint.StaticAttributes(element) {
		if attribute.HasExpression {
			expressions = append(expressions, parser.Expression{Value: attribute.Expression, Range: attribute.ExpressionRange})
		}
	}

	return expressions
}
