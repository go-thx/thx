package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Tool is a read-only operation the client's model can call.
type Tool struct {
	Name        string
	Title       string
	Description string
	Input       Schema
	// Call receives the raw arguments object and returns one or more blocks of
	// text. Its error is shown to the model, so it should say how to recover.
	Call func(arguments json.RawMessage) ([]string, error)
}

// Schema lists the arguments of a tool. All of them are optional.
type Schema map[string]Property

// Property describes one tool argument.
type Property struct {
	Type        PropertyType `json:"type"`
	Description string       `json:"description"`
	Items       *Items       `json:"items,omitempty"`
}

// PropertyType is the JSON type of a tool argument.
type PropertyType string

const (
	TypeString PropertyType = "string"
	TypeArray  PropertyType = "array"
)

// Items describes the elements of an array argument.
type Items struct {
	Type PropertyType `json:"type"`
}

// String declares a string argument.
func String(description string) Property {
	return Property{Type: TypeString, Description: description}
}

// StringList declares an argument holding a list of strings.
func StringList(description string) Property {
	return Property{Type: TypeArray, Description: description, Items: &Items{Type: TypeString}}
}

// DecodeArguments decodes a tool's arguments and rejects unknown names, so a
// misspelled argument is reported instead of ignored.
func DecodeArguments[T any](arguments json.RawMessage) (T, error) {
	var decoded T
	if len(arguments) == 0 {
		return decoded, nil
	}

	decoder := json.NewDecoder(bytes.NewReader(arguments))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&decoded); err != nil {
		return decoded, fmt.Errorf("decode arguments: %w", err)
	}

	return decoded, nil
}
