package lint

import (
	"strings"

	parser "github.com/a-h/templ/parser/v2"
)

// suppressions maps a 0-based line to the rule names ignored on it.
type suppressions map[uint32]map[string]bool

func collectSuppressions(templateFile *parser.TemplateFile) suppressions {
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
			if suppressed[line] == nil {
				suppressed[line] = map[string]bool{}
			}

			suppressed[line][ruleName] = true
		}
	})

	return suppressed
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
