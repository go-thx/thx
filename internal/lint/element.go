package lint

import (
	"strings"

	parser "github.com/a-h/templ/parser/v2"
)

// StaticAttribute is an attribute whose name is known without evaluating Go
// code.
type StaticAttribute struct {
	// Name is lowercased, as HTML attribute names are case-insensitive.
	Name      string
	NameRange parser.Range
	// Value is only meaningful when HasStaticValue is set; expression and
	// boolean attributes carry no static value.
	Value          string
	ValueRange     parser.Range
	HasStaticValue bool
}

// StaticAttributeOf converts a single attribute. It reports false for
// attributes with a dynamic name, spreads and conditional blocks.
func StaticAttributeOf(attribute parser.Attribute) (StaticAttribute, bool) {
	switch typed := attribute.(type) {
	case *parser.ConstantAttribute:
		static, ok := staticFromKey(typed.Key)
		static.Value = typed.Value
		static.ValueRange = typed.ValueRange
		static.HasStaticValue = true

		return static, ok
	case *parser.BoolConstantAttribute:
		return staticFromKey(typed.Key)
	case *parser.ExpressionAttribute:
		return staticFromKey(typed.Key)
	case *parser.BoolExpressionAttribute:
		return staticFromKey(typed.Key)
	default:
		return StaticAttribute{}, false
	}
}

// StaticAttributes returns every statically named attribute of the element,
// including those inside both branches of conditional attribute blocks.
func StaticAttributes(element *parser.Element) []StaticAttribute {
	return collectStatic(element.Attributes, nil)
}

func collectStatic(attributes []parser.Attribute, collected []StaticAttribute) []StaticAttribute {
	for _, attribute := range attributes {
		if conditional, isConditional := attribute.(*parser.ConditionalAttribute); isConditional {
			collected = collectStatic(conditional.Then, collected)
			collected = collectStatic(conditional.Else, collected)

			continue
		}

		if static, ok := StaticAttributeOf(attribute); ok {
			collected = append(collected, static)
		}
	}

	return collected
}

func staticFromKey(key parser.AttributeKey) (StaticAttribute, bool) {
	constantKey, isConstant := key.(parser.ConstantAttributeKey)
	if !isConstant {
		return StaticAttribute{}, false
	}

	return StaticAttribute{
		Name:      strings.ToLower(constantKey.Name),
		NameRange: constantKey.NameRange,
	}, true
}

// HasAttr reports whether the element statically declares an attribute with the
// given (lowercased) name, in any conditional branch.
func HasAttr(element *parser.Element, name string) bool {
	for _, attribute := range StaticAttributes(element) {
		if attribute.Name == name {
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
