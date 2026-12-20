package html

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxHexEscapeDigits = 6

// ClassSet holds the class names a project's stylesheets define.
type ClassSet struct {
	names  map[string]bool
	sorted []string
}

// NewClassSet builds a set from class names.
func NewClassSet(names []string) ClassSet {
	set := ClassSet{names: map[string]bool{}}
	for _, name := range names {
		set.names[name] = true
	}

	set.sorted = slices.Sorted(maps.Keys(set.names))

	return set
}

// LoadClassSet collects every class selector of the given stylesheets.
func LoadClassSet(paths []string) (ClassSet, error) {
	var names []string
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			return ClassSet{}, fmt.Errorf("read stylesheet %s: %w", path, err)
		}

		names = append(names, StylesheetClasses(string(content))...)
	}

	return NewClassSet(names), nil
}

// IsConfigured reports whether the set was built from stylesheets at all. The
// zero set disables the class check.
func (s ClassSet) IsConfigured() bool {
	return s.names != nil
}

// Has reports whether the stylesheets define the class.
func (s ClassSet) Has(name string) bool {
	return s.names[name]
}

// Names returns every class, sorted.
func (s ClassSet) Names() []string {
	return s.sorted
}

// StylesheetClasses returns the class names used in the selectors of a
// stylesheet, unescaped: .md\:gap-0 yields md:gap-0. Declarations and at-rule
// preludes are skipped, so values like 1.5rem never count as classes.
func StylesheetClasses(source string) []string {
	scanner := stylesheetScanner{source: source}

	return scanner.scan()
}

// stylesheetScanner splits a stylesheet into the text between {, } and ;.
// The text before a { is a selector or an at-rule prelude; the text before a
// ; or } is a declaration. This holds for nested rules and at-rules too.
type stylesheetScanner struct {
	source       string
	offset       int
	segmentStart int
	classes      []string
}

func (s *stylesheetScanner) scan() []string {
	for s.offset < len(s.source) {
		switch {
		case strings.HasPrefix(s.source[s.offset:], "/*"):
			s.skipComment()
		case s.source[s.offset] == '"' || s.source[s.offset] == '\'':
			s.skipString()
		case s.source[s.offset] == '\\':
			s.offset = min(s.offset+2, len(s.source))
		case s.source[s.offset] == '{':
			s.collectSelector(s.source[s.segmentStart:s.offset])
			s.startSegment()
		case s.source[s.offset] == '}' || s.source[s.offset] == ';':
			s.startSegment()
		default:
			s.offset++
		}
	}

	return s.classes
}

func (s *stylesheetScanner) startSegment() {
	s.offset++
	s.segmentStart = s.offset
}

func (s *stylesheetScanner) skipComment() {
	end := strings.Index(s.source[s.offset+2:], "*/")
	if end < 0 {
		s.offset = len(s.source)
		return
	}

	s.offset += 2 + end + 2
}

func (s *stylesheetScanner) skipString() {
	quote := s.source[s.offset]
	s.offset++

	for s.offset < len(s.source) {
		switch s.source[s.offset] {
		case '\\':
			s.offset += 2
		case quote:
			s.offset++
			return
		default:
			s.offset++
		}
	}

	s.offset = min(s.offset, len(s.source))
}

func (s *stylesheetScanner) collectSelector(prelude string) {
	if strings.HasPrefix(strings.TrimSpace(prelude), "@") {
		return
	}

	s.classes = append(s.classes, selectorClasses(prelude)...)
}

// selectorClasses returns the classes of a selector list. Comments, strings
// and attribute selectors were already skipped or are skipped here, since
// their contents may contain dots.
func selectorClasses(selector string) []string {
	var classes []string

	for offset := 0; offset < len(selector); {
		switch selector[offset] {
		case '\\':
			offset += 2
		case '"', '\'':
			offset = skipQuoted(selector, offset)
		case '[':
			offset = skipAttributeSelector(selector, offset)
		case '/':
			offset = skipSelectorComment(selector, offset)
		case '.':
			name, length := readIdentifier(selector[offset+1:])
			if length > 0 {
				classes = append(classes, name)
			}

			offset += 1 + length
		default:
			offset++
		}
	}

	return classes
}

func skipQuoted(text string, offset int) int {
	quote := text[offset]

	for offset++; offset < len(text); offset++ {
		switch text[offset] {
		case '\\':
			offset++
		case quote:
			return offset + 1
		}
	}

	return len(text)
}

func skipAttributeSelector(text string, offset int) int {
	for offset++; offset < len(text); offset++ {
		switch text[offset] {
		case '"', '\'':
			offset = skipQuoted(text, offset) - 1
		case ']':
			return offset + 1
		}
	}

	return len(text)
}

func skipSelectorComment(text string, offset int) int {
	if !strings.HasPrefix(text[offset:], "/*") {
		return offset + 1
	}

	end := strings.Index(text[offset+2:], "*/")
	if end < 0 {
		return len(text)
	}

	return offset + 2 + end + 2
}

// readIdentifier reads a CSS identifier at the start of text, resolving
// escapes. It returns the unescaped name and how many bytes it spans, or a
// length of 0 when text does not start with an identifier.
func readIdentifier(text string) (string, int) {
	if !startsIdentifier(text) {
		return "", 0
	}

	var name strings.Builder
	offset := 0

	for offset < len(text) {
		character, size := utf8.DecodeRuneInString(text[offset:])

		switch {
		case character == '\\':
			escaped, escapeLength := readEscape(text[offset:])
			name.WriteRune(escaped)
			offset += escapeLength
		case isIdentifierRune(character):
			name.WriteRune(character)
			offset += size
		default:
			return name.String(), offset
		}
	}

	return name.String(), offset
}

func startsIdentifier(text string) bool {
	if text == "" {
		return false
	}

	first, size := utf8.DecodeRuneInString(text)
	if first == '-' {
		rest := text[size:]
		if rest == "" {
			return false
		}

		second, _ := utf8.DecodeRuneInString(rest)

		return second == '-' || second == '\\' || isIdentifierStartRune(second)
	}

	return first == '\\' || isIdentifierStartRune(first)
}

// readEscape decodes the escape at the start of text: up to six hex digits and
// one optional whitespace, or any other single character taken literally.
func readEscape(text string) (rune, int) {
	if len(text) < 2 {
		return utf8.RuneError, len(text)
	}

	digits := 0
	for digits < maxHexEscapeDigits && 1+digits < len(text) && isHexDigit(text[1+digits]) {
		digits++
	}

	if digits == 0 {
		character, size := utf8.DecodeRuneInString(text[1:])
		return character, 1 + size
	}

	codePoint, _ := strconv.ParseUint(text[1:1+digits], 16, 32)
	length := 1 + digits
	if length < len(text) && isWhitespace(text[length]) {
		length++
	}

	return rune(codePoint), length
}

func isIdentifierStartRune(character rune) bool {
	return character == '_' ||
		(character >= 'a' && character <= 'z') ||
		(character >= 'A' && character <= 'Z') ||
		character >= utf8.RuneSelf
}

func isIdentifierRune(character rune) bool {
	return isIdentifierStartRune(character) || character == '-' || (character >= '0' && character <= '9')
}

func isHexDigit(character byte) bool {
	return (character >= '0' && character <= '9') ||
		(character >= 'a' && character <= 'f') ||
		(character >= 'A' && character <= 'F')
}

func isWhitespace(character byte) bool {
	return character == ' ' || character == '\t' || character == '\n' || character == '\r' || character == '\f'
}
