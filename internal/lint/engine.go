package lint

import (
	"fmt"
	"sort"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint/routetable"
)

// Engine runs a set of rules over parsed templ files.
type Engine struct {
	rules  []Rule
	routes *routetable.Loader
}

// New creates an engine that applies the given rules.
func New(rules ...Rule) *Engine {
	return &Engine{rules: rules, routes: routetable.NewLoader()}
}

// RunFile parses the templ file at path and lints it.
func (e *Engine) RunFile(path string) (FileDiagnostics, error) {
	templateFile, err := parser.Parse(path)
	if err != nil {
		return FileDiagnostics{}, fmt.Errorf("parse %s: %w", path, err)
	}

	file := &File{
		Path:     path,
		Template: templateFile,
		Routes:   e.routes.ForFile(path, fileImports(templateFile)),
	}

	return FileDiagnostics{File: path, Diags: e.Run(file)}, nil
}

// Notices returns problems that made the engine skip route checks, such as a
// generated routes package it could not parse.
func (e *Engine) Notices() []error {
	return e.routes.Errors()
}

// Run walks every node of the file and collects diagnostics from all rules,
// sorted by position. Diagnostics silenced by an ignore directive are dropped.
func (e *Engine) Run(file *File) []Diagnostic {
	return collectSuppressions(file.Template).filter(e.check(file))
}

func (e *Engine) check(file *File) []Diagnostic {
	var diagnostics []Diagnostic
	collect := func(diagnostic Diagnostic) {
		diagnostics = append(diagnostics, diagnostic)
	}

	passes := make([]*Pass, len(e.rules))
	for index, rule := range e.rules {
		passes[index] = &Pass{File: file, rule: rule, report: collect}
	}

	Walk(file.Template, func(node parser.Node) {
		for _, pass := range passes {
			pass.rule.Check(pass, node)
		}
	})

	sort.SliceStable(diagnostics, func(i, j int) bool {
		return isBefore(diagnostics[i].Range.From, diagnostics[j].Range.From)
	})

	return diagnostics
}

func isBefore(left, right parser.Position) bool {
	if left.Line != right.Line {
		return left.Line < right.Line
	}

	return left.Col < right.Col
}
