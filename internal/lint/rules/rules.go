// Package rules registers every built-in lint rule.
package rules

import (
	"github.com/go-thx/thx/internal/lint"
	"github.com/go-thx/thx/internal/lint/rules/a11y"
	"github.com/go-thx/thx/internal/lint/rules/html"
)

// All returns every built-in rule.
func All() []lint.Rule {
	return []lint.Rule{
		a11y.ImgAlt{},
		a11y.AnchorHref{},
		a11y.ButtonType{},
		a11y.HTMLLang{},
		html.DuplicateAttr{},
	}
}
