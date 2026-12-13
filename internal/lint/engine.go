package lint

import (
	"fmt"
	"sort"

	parser "github.com/a-h/templ/parser/v2"
)

// Engine runs a set of rules over parsed templ files.
type Engine struct {
	rules []Rule
}

// New creates an engine that applies the given rules.
func New(rules ...Rule) *Engine {
	return &Engine{rules: rules}
}

// RunFile parses the templ file at path and lints it.
func (e *Engine) RunFile(path string) (FileDiagnostics, error) {
	templateFile, err := parser.Parse(path)
	if err != nil {
		return FileDiagnostics{}, fmt.Errorf("parse %s: %w", path, err)
	}

	return FileDiagnostics{File: path, Diags: e.Run(templateFile)}, nil
}

// Run walks every node of the file and collects diagnostics from all rules,
// sorted by position. Diagnostics silenced by an ignore directive are dropped.
func (e *Engine) Run(templateFile *parser.TemplateFile) []Diagnostic {
	return collectSuppressions(templateFile).filter(e.check(templateFile))
}

func (e *Engine) check(templateFile *parser.TemplateFile) []Diagnostic {
	var diagnostics []Diagnostic
	collect := func(diagnostic Diagnostic) {
		diagnostics = append(diagnostics, diagnostic)
	}

	Walk(templateFile, func(node parser.Node) {
		for _, rule := range e.rules {
			rule.Check(node, reporterFor(rule, collect))
		}
	})

	sort.SliceStable(diagnostics, func(i, j int) bool {
		return isBefore(diagnostics[i].Range.From, diagnostics[j].Range.From)
	})

	return diagnostics
}

func reporterFor(rule Rule, report Reporter) Reporter {
	return func(diagnostic Diagnostic) {
		diagnostic.Rule = rule.Name()
		report(diagnostic)
	}
}

func isBefore(left, right parser.Position) bool {
	if left.Line != right.Line {
		return left.Line < right.Line
	}

	return left.Col < right.Col
}
