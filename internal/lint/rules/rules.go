// Package rules registers every built-in lint rule.
package rules

import (
	"github.com/go-thx/thx/internal/lint"
	"github.com/go-thx/thx/internal/lint/rules/a11y"
	"github.com/go-thx/thx/internal/lint/rules/html"
	"github.com/go-thx/thx/internal/lint/rules/htmx"
	"github.com/go-thx/thx/internal/lint/rules/thx"
)

// Options configures rules from command line flags and the configuration file.
type Options struct {
	// Extensions overrides the detected htmx extensions when not nil.
	Extensions []string
	// DeniedElements lists tag names html/denied-element reports.
	DeniedElements []string
	// Classes holds the classes html/unknown-class accepts. The zero set
	// disables the rule.
	Classes html.ClassSet
}

// All returns every built-in rule.
func All(options Options) []lint.Rule {
	return []lint.Rule{
		a11y.ImgAlt{},
		a11y.AnchorHref{},
		a11y.ButtonType{},
		a11y.HTMLLang{},
		html.DuplicateAttr{},
		html.InlineStyle{},
		html.DeniedElement{Names: options.DeniedElements},
		html.UnknownClass{Classes: options.Classes},
		htmx.UnknownAttr{},
		htmx.RemovedAttr{},
		htmx.SwapSyntax{},
		htmx.TriggerSyntax{},
		htmx.TargetExists{},
		htmx.ExtensionNotLoaded{Enabled: options.Extensions},
		thx.VerbMismatch{},
		thx.LiteralRoute{},
		thx.UnknownRoute{},
		thx.FormUnknownField{},
		thx.QueryUnknownParam{},
	}
}
