package lint

import (
	"strings"

	parser "github.com/a-h/templ/parser/v2"
)

// suppressions maps a 0-based line to the rule names ignored on it.
type suppressions map[uint32]map[string]bool

// collectSuppressions reads the ignore directives of a file. A directive
// covers the line below it and, when an element starts there, every line of
// that element's opening tag, where attribute findings are reported.
func collectSuppressions(templateFile *parser.TemplateFile) suppressions {
	suppressed := collectDirectives(templateFile)
	if len(suppressed) == 0 {
		return suppressed
	}

	Walk(templateFile, func(node parser.Node) {
		element, isElement := node.(*parser.Element)
		if isElement {
			suppressed.extendOverOpeningTag(element)
		}
	})

	return suppressed
}

func collectDirectives(templateFile *parser.TemplateFile) suppressions {
	suppressed := suppressions{}

	Walk(templateFile, func(node parser.Node) {
		comment, isComment := node.(*parser.GoComment)
		if !isComment {
			return
		}

		arguments, isIgnore := Directive(comment, IgnoreDirective)
		if !isIgnore {
			return
		}

		line := CommentTargetLine(comment)
		for _, ruleName := range splitRuleNames(arguments) {
			suppressed.add(line, ruleName)
		}
	})

	return suppressed
}

func (s suppressions) add(line uint32, ruleName string) {
	if s[line] == nil {
		s[line] = map[string]bool{}
	}

	s[line][ruleName] = true
}

func (s suppressions) extendOverOpeningTag(element *parser.Element) {
	startLine := element.Range.From.Line
	ruleNames := s[startLine]
	if len(ruleNames) == 0 {
		return
	}

	for line := startLine + 1; line <= openingTagEndLine(element); line++ {
		for ruleName := range ruleNames {
			s.add(line, ruleName)
		}
	}
}

// openingTagEndLine is the last line of the element's opening tag that
// carries an attribute, the latest line an attribute finding can sit on.
func openingTagEndLine(element *parser.Element) uint32 {
	endLine := element.NameRange.To.Line
	for _, attribute := range FlattenAttributes(element.Attributes) {
		endLine = max(endLine, attribute.NameRange.To.Line, attribute.ValueRange.To.Line, attribute.ExpressionRange.To.Line)
	}

	return endLine
}

func (s suppressions) filter(diagnostics []Diagnostic) []Diagnostic {
	if len(s) == 0 {
		return diagnostics
	}

	var kept []Diagnostic
	for _, diagnostic := range diagnostics {
		if !s[diagnostic.Range.From.Line][diagnostic.Rule] {
			kept = append(kept, diagnostic)
		}
	}

	return kept
}

func splitRuleNames(arguments string) []string {
	return strings.FieldsFunc(arguments, func(character rune) bool {
		return character == ',' || character == ' ' || character == '\t'
	})
}
