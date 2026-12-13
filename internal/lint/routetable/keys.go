package routetable

import (
	"go/ast"
	"strconv"
	"strings"

	"github.com/go-thx/thx/internal/codegen"
)

// maxIndex mirrors the decoder's bound on slice and array indices (form.go);
// a larger index fails to decode.
const maxIndex = 1000

// Keys are the key patterns a route's query or form decoder accepts, as
// recorded by the generator.
type Keys struct {
	patterns []string
}

// Patterns returns the accepted key patterns, e.g. "items.{n}.qty".
func (k *Keys) Patterns() []string {
	return k.patterns
}

// Accepts reports whether the decoder addresses a value with key.
func (k *Keys) Accepts(key string) bool {
	segments := strings.Split(key, codegen.KeySeparator)

	for _, pattern := range k.patterns {
		if patternAccepts(strings.Split(pattern, codegen.KeySeparator), segments) {
			return true
		}
	}

	return false
}

func patternAccepts(pattern, segments []string) bool {
	for index, patternSegment := range pattern {
		if patternSegment == codegen.KeyAnyTail {
			return len(segments) > index
		}

		if index >= len(segments) || !segmentAccepts(patternSegment, segments[index]) {
			return false
		}
	}

	return len(segments) == len(pattern)
}

func segmentAccepts(patternSegment, segment string) bool {
	switch patternSegment {
	case codegen.KeyIndex:
		return isIndex(segment)
	case codegen.KeyMapEntry:
		return true
	default:
		return patternSegment == segment
	}
}

// isIndex mirrors the decoder's index parsing.
func isIndex(segment string) bool {
	index, err := strconv.Atoi(segment)

	return err == nil && index >= 0 && index < maxIndex
}

// directiveKeys reads the key directives of a generated helper. It returns nil
// when the helper carries none, i.e. the decoded type is unknown.
func directiveKeys(doc *ast.CommentGroup, directive string) *Keys {
	if doc == nil {
		return nil
	}

	var keys *Keys
	for _, comment := range doc.List {
		rest, isDirective := strings.CutPrefix(comment.Text, directive)
		if !isDirective {
			continue
		}

		pattern, hasPattern := strings.CutPrefix(rest, " ")
		if rest != "" && !hasPattern {
			continue
		}

		if keys == nil {
			keys = &Keys{}
		}

		if hasPattern {
			keys.patterns = append(keys.patterns, pattern)
		}
	}

	return keys
}
