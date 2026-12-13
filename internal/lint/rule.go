// Package lint reports accessibility and HTML-correctness issues in .templ
// files.
package lint

import parser "github.com/a-h/templ/parser/v2"

// Severity classifies how serious a diagnostic is.
type Severity int

const (
	SeverityWarning Severity = iota
	SeverityError
)

func (s Severity) String() string {
	if s == SeverityError {
		return "error"
	}

	return "warning"
}

// Diagnostic is a single lint finding tied to a position in a templ file.
type Diagnostic struct {
	Rule     string
	Message  string
	Severity Severity
	Range    parser.Range
}

// Rule inspects a single AST node and reports any violations.
//
// The engine calls Check for every node in the tree, so a rule only needs to
// type-assert the node kinds it cares about. The engine fills in
// Diagnostic.Rule from Name, so rules do not need to set it.
type Rule interface {
	Name() string
	Check(pass *Pass, node parser.Node)
}

// Pass carries one rule's run over one file: the file context and the sink
// for its diagnostics.
type Pass struct {
	File   *File
	rule   Rule
	report func(Diagnostic)
}

// Report records a diagnostic for the rule.
func (p *Pass) Report(diagnostic Diagnostic) {
	diagnostic.Rule = p.rule.Name()
	p.report(diagnostic)
}
