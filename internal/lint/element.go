package lint

import (
	"strings"

	parser "github.com/a-h/templ/parser/v2"
)

// AttrName returns the lowercased static name of an attribute, or "" if the
// name is dynamic (expression key) and cannot be known statically.
func AttrName(attribute parser.Attribute) string {
	var key parser.AttributeKey

	switch typed := attribute.(type) {
	case *parser.ConstantAttribute:
		key = typed.Key
	case *parser.BoolConstantAttribute:
		key = typed.Key
	case *parser.ExpressionAttribute:
		key = typed.Key
	case *parser.BoolExpressionAttribute:
		key = typed.Key
	default:
		return ""
	}

	if _, isConstant := key.(parser.ConstantAttributeKey); isConstant {
		return strings.ToLower(key.String())
	}

	return ""
}

// HasAttr reports whether the element statically declares an attribute with the
// given (lowercased) name.
func HasAttr(element *parser.Element, name string) bool {
	for _, attribute := range element.Attributes {
		if AttrName(attribute) == name {
			return true
		}
	}

	return false
}

// HasSpread reports whether the element uses {...spread} attributes, which may
// supply attributes we cannot see statically. Rules use this to stay quiet
// rather than emit false positives.
func HasSpread(element *parser.Element) bool {
	for _, attribute := range element.Attributes {
		if _, isSpread := attribute.(*parser.SpreadAttributes); isSpread {
			return true
		}
	}

	return false
}
