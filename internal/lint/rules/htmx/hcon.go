package htmx

import "strings"

// HCON is htmx 4's config syntax for hx-swap, hx-trigger and friends: tokens
// separated by whitespace or commas, "key:value" pairs, values quoted with
// '…' or "…", or written as <…/>.
const (
	hyperscriptOpening = "<"
	hyperscriptClosing = "/>"
	modifierSeparator  = ':'
	listSeparator      = ','
)

// bracketPairs are the brackets HCON.split keeps commas inside of.
var bracketPairs = map[rune]rune{
	'[': ']',
	'(': ')',
}

// splitModifiers splits a modifier list at whitespace and commas outside
// quotes and <…/> values, like HCON.parse.
func splitModifiers(modifiers string) []string {
	var tokens []string
	var current strings.Builder
	scanner := hconScanner{}

	characters := []rune(modifiers)

	for index, character := range characters {
		isSeparator := isWhitespace(character) || character == listSeparator
		if scanner.isAtTopLevel() && isSeparator {
			if !isInsidePair(character, current.String(), characters[index+1:]) {
				tokens = appendToken(tokens, &current)
			}

			continue
		}

		scanner.advance(character, current.String())
		current.WriteRune(character)
	}

	return appendToken(tokens, &current)
}

// isInsidePair reports whether a separator sits around the colon of a
// "key : value" pair, which HCON allows, so it must not split the pair.
func isInsidePair(character rune, scanned string, rest []rune) bool {
	if character == listSeparator || scanned == "" {
		return false
	}

	if strings.HasSuffix(scanned, string(modifierSeparator)) {
		return true
	}

	next := strings.TrimLeftFunc(string(rest), isWhitespace)

	return strings.HasPrefix(next, string(modifierSeparator))
}

func isWhitespace(character rune) bool {
	return character == ' ' || character == '\t' || character == '\n'
}

// splitTopLevel splits a list at commas outside quotes, brackets and <…/>
// values, like HCON.split.
func splitTopLevel(list string) []string {
	var parts []string
	var current strings.Builder
	scanner := hconScanner{trackBrackets: true}

	for _, character := range list {
		if scanner.isAtTopLevel() && character == listSeparator {
			parts = append(parts, current.String())
			current.Reset()

			continue
		}

		scanner.advance(character, current.String())
		current.WriteRune(character)
	}

	return append(parts, current.String())
}

// hconScanner tracks whether the scanned position is inside a quoted value,
// a <…/> value or, when trackBrackets is set, a bracket pair.
type hconScanner struct {
	trackBrackets bool
	openQuote     rune
	isHyperscript bool
	openBrackets  []rune
}

func (s *hconScanner) isAtTopLevel() bool {
	return s.openQuote == 0 && !s.isHyperscript && len(s.openBrackets) == 0
}

// advance updates the state for character, which follows scanned.
func (s *hconScanner) advance(character rune, scanned string) {
	switch {
	case s.openQuote != 0:
		if character == s.openQuote {
			s.openQuote = 0
		}
	case s.isHyperscript:
		s.isHyperscript = !strings.HasSuffix(scanned+string(character), hyperscriptClosing)
	case character == '"' || character == '\'':
		s.openQuote = character
	case string(character) == hyperscriptOpening && strings.HasSuffix(scanned, string(modifierSeparator)):
		s.isHyperscript = true
	case s.trackBrackets:
		s.advanceBrackets(character)
	}
}

func (s *hconScanner) advanceBrackets(character rune) {
	if closing, isOpening := bracketPairs[character]; isOpening {
		s.openBrackets = append(s.openBrackets, closing)
		return
	}

	lastIndex := len(s.openBrackets) - 1
	if lastIndex >= 0 && character == s.openBrackets[lastIndex] {
		s.openBrackets = s.openBrackets[:lastIndex]
	}
}

func appendToken(tokens []string, current *strings.Builder) []string {
	if current.Len() > 0 {
		tokens = append(tokens, current.String())
		current.Reset()
	}

	return tokens
}

func unquote(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}

	return value
}
