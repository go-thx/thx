package config

import "bytes"

const (
	lineCommentStart  = "//"
	blockCommentStart = "/*"
	blockCommentEnd   = "*/"
	jsonWhitespace    = " \t\r\n"
)

// standardize turns JSON with comments and trailing commas into plain JSON. It
// overwrites them with spaces, so offsets in decoder errors still point into
// the original file. Malformed input is left for the decoder to reject.
func standardize(source []byte) []byte {
	text := bytes.Clone(source)
	blankComments(text)
	blankTrailingCommas(text)

	return text
}

func blankComments(text []byte) {
	offset := 0
	for offset < len(text) {
		rest := text[offset:]

		switch {
		case rest[0] == '"':
			offset += stringLength(rest)
		case bytes.HasPrefix(rest, []byte(lineCommentStart)):
			length := lineLength(rest)
			blank(rest[:length])
			offset += length
		case bytes.HasPrefix(rest, []byte(blockCommentStart)):
			length, isTerminated := blockCommentLength(rest)
			if !isTerminated {
				return
			}

			blank(rest[:length])
			offset += length
		default:
			offset++
		}
	}
}

// blankTrailingCommas expects comments to be blanked already.
func blankTrailingCommas(text []byte) {
	var previous byte

	offset := 0
	for offset < len(text) {
		rest := text[offset:]
		current := rest[0]

		if current == '"' {
			previous = current
			offset += stringLength(rest)

			continue
		}

		if current == ',' && !isOpeningBracket(previous) && closesAfter(rest[1:]) {
			rest[0] = ' '
		}

		if !bytes.ContainsRune([]byte(jsonWhitespace), rune(current)) {
			previous = current
		}

		offset++
	}
}

// stringLength measures the string literal text starts with, quotes included.
func stringLength(text []byte) int {
	for offset := 1; offset < len(text); offset++ {
		switch text[offset] {
		case '\\':
			offset++
		case '"':
			return offset + 1
		}
	}

	return len(text)
}

func lineLength(text []byte) int {
	if length := bytes.IndexByte(text, '\n'); length >= 0 {
		return length
	}

	return len(text)
}

func blockCommentLength(text []byte) (length int, isTerminated bool) {
	body := text[len(blockCommentStart):]
	end := bytes.Index(body, []byte(blockCommentEnd))
	if end < 0 {
		return 0, false
	}

	return len(blockCommentStart) + end + len(blockCommentEnd), true
}

// blank keeps line breaks, so line numbers stay correct.
func blank(text []byte) {
	for offset, character := range text {
		if character != '\n' {
			text[offset] = ' '
		}
	}
}

func isOpeningBracket(character byte) bool {
	return character == '{' || character == '['
}

func closesAfter(text []byte) bool {
	next := bytes.TrimLeft(text, jsonWhitespace)

	return len(next) > 0 && (next[0] == '}' || next[0] == ']')
}
