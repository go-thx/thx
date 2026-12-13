package codegen

import (
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strings"
)

// Key patterns are dotted keys as the decoder addresses them. Besides field
// names, a segment may be one of these placeholders.
const (
	KeySeparator = "."
	// KeyIndex stands for a slice or array index.
	KeyIndex = "{n}"
	// KeyMapEntry stands for any map key.
	KeyMapEntry = "{key}"
	// KeyAnyTail ends the pattern of a recursive type and stands for one or
	// more further segments.
	KeyAnyTail = "**"
)

// Key directives carry a route's key patterns in the generated code, one
// pattern per line. A directive without a pattern marks a struct that accepts
// no keys at all.
const (
	QueryDirective = "//thx:query"
	FormDirective  = "//thx:form"
)

const (
	decoderTagName = "thx"
	skippedTag     = "-"
	tagOptionStart = ","
)

// KeySchema lists the key patterns a decoder accepts for a struct type.
type KeySchema struct {
	Patterns []string
}

// textUnmarshaler is encoding.TextUnmarshaler, built here because the
// analysed packages need not import encoding.
var textUnmarshaler = types.NewInterfaceType([]*types.Func{
	types.NewFunc(token.NoPos, nil, "UnmarshalText", types.NewSignatureType(nil, nil, nil,
		types.NewTuple(types.NewParam(token.NoPos, nil, "text", types.NewSlice(types.Typ[types.Byte]))),
		types.NewTuple(types.NewParam(token.NoPos, nil, "", types.Universe.Lookup("error").Type())),
		false,
	)),
}, nil).Complete()

// KeySchemaOf lists the keys thx's form and query decoder (form.go) accepts
// for typ, following the same rules: `thx` tags, flattened embedded structs,
// dotted paths through structs, slices, arrays and maps, and
// encoding.TextUnmarshaler types decoded from a single value. Only keys that
// can carry a value are listed: a key naming a whole struct fails to decode.
// It returns nil when typ is not a struct, which the decoder rejects.
func KeySchemaOf(typ types.Type) *KeySchema {
	root, isStruct := typ.Underlying().(*types.Struct)
	if !isStruct {
		return nil
	}

	collector := keyCollector{enclosing: []types.Type{typ}}
	collector.addStruct("", root)

	return &KeySchema{Patterns: collector.patterns}
}

type keyCollector struct {
	patterns []string
	// enclosing holds the struct types on the current path, so recursive
	// types end in KeyAnyTail instead of nesting forever.
	enclosing []types.Type
}

func (c *keyCollector) addStruct(prefix string, structType *types.Struct) {
	for index := range structType.NumFields() {
		field := structType.Field(index)

		tag := reflect.StructTag(structType.Tag(index)).Get(decoderTagName)
		if tag == skippedTag {
			continue
		}

		name, _, _ := strings.Cut(tag, tagOptionStart)
		if field.Anonymous() && name == "" && c.addEmbedded(prefix, field.Type()) {
			continue
		}

		if !field.Exported() {
			continue
		}

		if name == "" {
			name = field.Name()
		}

		if isAddressableName(name) {
			c.addValue(joinKey(prefix, name), field.Type())
		}
	}
}

// addEmbedded flattens an untagged embedded struct into the parent's keys, as
// the decoder does. It reports false for embedded types decoded as a value.
func (c *keyCollector) addEmbedded(prefix string, typ types.Type) bool {
	embedded := dereference(typ)

	structType, isStruct := embedded.Underlying().(*types.Struct)
	if !isStruct || isTextUnmarshaler(typ) {
		return false
	}

	if !c.isEnclosing(embedded) {
		c.withEnclosing(embedded, func() {
			c.addStruct(prefix, structType)
		})
	}

	return true
}

func (c *keyCollector) addValue(key string, typ types.Type) {
	if isSingleValue(typ) {
		c.add(key)
		return
	}

	element := dereference(typ)

	switch underlying := element.Underlying().(type) {
	case *types.Slice:
		if isSingleValue(underlying.Elem()) {
			c.add(key)
		}

		c.addValue(joinKey(key, KeyIndex), underlying.Elem())
	case *types.Array:
		c.addValue(joinKey(key, KeyIndex), underlying.Elem())
	case *types.Map:
		if isSingleValue(underlying.Key()) {
			c.addValue(joinKey(key, KeyMapEntry), underlying.Elem())
		}
	case *types.Struct:
		c.addNested(key, element, underlying)
	}
}

func (c *keyCollector) addNested(key string, typ types.Type, structType *types.Struct) {
	if c.isEnclosing(typ) {
		c.add(joinKey(key, KeyAnyTail))
		return
	}

	c.withEnclosing(typ, func() {
		c.addStruct(key, structType)
	})
}

func (c *keyCollector) isEnclosing(typ types.Type) bool {
	return slices.ContainsFunc(c.enclosing, func(enclosing types.Type) bool {
		return types.Identical(enclosing, typ)
	})
}

func (c *keyCollector) withEnclosing(typ types.Type, visit func()) {
	c.enclosing = append(c.enclosing, typ)
	visit()
	c.enclosing = c.enclosing[:len(c.enclosing)-1]
}

func (c *keyCollector) add(pattern string) {
	if !slices.Contains(c.patterns, pattern) {
		c.patterns = append(c.patterns, pattern)
	}
}

// isSingleValue reports whether the decoder fills typ from one raw value:
// strings, booleans, numbers, byte slices and text unmarshalers, also behind
// pointers.
func isSingleValue(typ types.Type) bool {
	if isTextUnmarshaler(typ) {
		return true
	}

	switch underlying := dereference(typ).Underlying().(type) {
	case *types.Basic:
		return underlying.Info()&(types.IsString|types.IsBoolean|types.IsInteger|types.IsFloat) != 0 &&
			underlying.Kind() != types.Uintptr
	case *types.Slice:
		return isByte(underlying.Elem())
	default:
		return false
	}
}

func isByte(typ types.Type) bool {
	basic, isBasic := typ.Underlying().(*types.Basic)

	return isBasic && basic.Kind() == types.Uint8
}

// isTextUnmarshaler mirrors the decoder: a value type counts when its pointer
// implements encoding.TextUnmarshaler.
func isTextUnmarshaler(typ types.Type) bool {
	if _, isPointer := typ.Underlying().(*types.Pointer); !isPointer {
		typ = types.NewPointer(typ)
	}

	return types.Implements(typ, textUnmarshaler)
}

func dereference(typ types.Type) types.Type {
	for {
		pointer, isPointer := typ.Underlying().(*types.Pointer)
		if !isPointer {
			return typ
		}

		typ = pointer.Elem()
	}
}

// isAddressableName reports whether a key can reach the field: the decoder
// splits keys on KeySeparator, and a directive line cannot hold a line break.
func isAddressableName(name string) bool {
	return !strings.ContainsAny(name, KeySeparator+"\r\n")
}

func joinKey(prefix, name string) string {
	if prefix == "" {
		return name
	}

	return prefix + KeySeparator + name
}
