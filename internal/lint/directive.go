package lint

import (
	"strings"
	"unicode"

	parser "github.com/a-h/templ/parser/v2"
)

// IgnoreDirective suppresses the listed rules on the line below the comment:
//
//	// thx-lint:ignore a11y/img-alt, htmx/unknown-attr
const IgnoreDirective = "thx-lint:ignore"

// Directive reports whether comment starts with the given directive word and
// returns the text after it.
func Directive(comment *parser.GoComment, name string) (arguments string, ok bool) {
	contents := strings.TrimSpace(comment.Contents)

	arguments, ok = strings.CutPrefix(contents, name)
	if !ok {
		return "", false
	}

	if arguments != "" && !unicode.IsSpace(rune(arguments[0])) {
		return "", false
	}

	return strings.TrimSpace(arguments), true
}

// CommentTargetLine returns the 0-based line a directive comment applies to:
// the line directly below it.
func CommentTargetLine(comment *parser.GoComment) uint32 {
	return comment.Range.To.Line + 1
}
