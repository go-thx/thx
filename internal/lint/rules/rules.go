// Package rules registers every built-in lint rule.
package rules

import (
	"github.com/go-thx/thx/internal/lint"
	"github.com/go-thx/thx/internal/lint/rules/a11y"
	"github.com/go-thx/thx/internal/lint/rules/html"
	"github.com/go-thx/thx/internal/lint/rules/htmx"
	"github.com/go-thx/thx/internal/lint/rules/thx"
)

// All returns every built-in rule.
func All() []lint.Rule {
	return []lint.Rule{
		a11y.ImgAlt{},
		a11y.AnchorHref{},
		a11y.ButtonType{},
		a11y.HTMLLang{},
		html.DuplicateAttr{},
		htmx.UnknownAttr{},
		htmx.RemovedAttr{},
		htmx.SwapSyntax{},
		htmx.TriggerSyntax{},
		htmx.TargetExists{},
		thx.VerbMismatch{},
		thx.LiteralRoute{},
		thx.UnknownRoute{},
		thx.FormUnknownField{},
		thx.QueryUnknownParam{},
	}
}
