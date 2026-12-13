// Package formkeys holds key-addressing cases shared by the form decoder's
// tests and `thx lint`'s key matching tests, so both agree on which keys reach
// a field.
package formkeys

import "time"

// Input exercises every rule of the decoder's key addressing.
type Input struct {
	Name       string `thx:"name"`
	Untagged   int
	Skipped    string             `thx:"-"`
	unexported string             //nolint:unused // the decoder must skip unexported fields
	Optional   *int               `thx:"optional"`
	Tags       []string           `thx:"tags"`
	Raw        []byte             `thx:"raw"`
	Fixed      [2]int             `thx:"fixed"`
	When       time.Time          `thx:"when"`
	Choice     Choice             `thx:"choice"`
	Address    Address            `thx:"address"`
	Contact    *Address           `thx:"contact"`
	Items      []Item             `thx:"items"`
	Attributes map[string]string  `thx:"attrs"`
	Places     map[string]Address `thx:"places"`
	Tree       Node               `thx:"tree"`
	Dotted     string             `thx:"a.b"`
	Embedded
	*PointerEmbedded
	Tagged `thx:"tagged"`
}

type Address struct {
	Street string `thx:"street"`
	City   string `thx:"city"`
}

type Item struct {
	Quantity int      `thx:"qty"`
	Notes    []string `thx:"notes"`
}

// Node is recursive.
type Node struct {
	Label    string `thx:"label"`
	Children []Node `thx:"children"`
}

type Embedded struct {
	Inner string `thx:"inner"`
}

type PointerEmbedded struct {
	Deep string `thx:"deep"`
}

type Tagged struct {
	Value string `thx:"value"`
}

// Choice is a struct decoded from a single value.
type Choice struct {
	Selected string
}

func (c *Choice) UnmarshalText(text []byte) error {
	c.Selected = string(text)
	return nil
}

// Case is a key with a value valid for its field, and whether decoding it
// into Input succeeds.
type Case struct {
	Key        string
	Value      string
	IsAccepted bool
}

// Cases agree between the decoder and the lint matcher. The matcher may accept
// more where the type alone cannot tell, so those keys are not listed: array
// indices beyond the array length, and any key below a recursive type.
var Cases = []Case{
	{Key: "name", Value: "x", IsAccepted: true},
	{Key: "Name", Value: "x", IsAccepted: false},
	{Key: "Untagged", Value: "1", IsAccepted: true},
	{Key: "Skipped", Value: "x", IsAccepted: false},
	{Key: "unexported", Value: "x", IsAccepted: false},
	{Key: "optional", Value: "1", IsAccepted: true},
	{Key: "tags", Value: "x", IsAccepted: true},
	{Key: "tags.3", Value: "x", IsAccepted: true},
	{Key: "tags.x", Value: "x", IsAccepted: false},
	{Key: "tags.1000", Value: "x", IsAccepted: false},
	{Key: "raw", Value: "x", IsAccepted: true},
	{Key: "raw.0", Value: "1", IsAccepted: false},
	{Key: "fixed", Value: "1", IsAccepted: false},
	{Key: "fixed.1", Value: "1", IsAccepted: true},
	{Key: "when", Value: "2024-01-02T15:04:05Z", IsAccepted: true},
	{Key: "when.year", Value: "1", IsAccepted: false},
	{Key: "choice", Value: "x", IsAccepted: true},
	{Key: "choice.Selected", Value: "x", IsAccepted: false},
	{Key: "address", Value: "x", IsAccepted: false},
	{Key: "address.street", Value: "x", IsAccepted: true},
	{Key: "address.zip", Value: "x", IsAccepted: false},
	{Key: "contact.city", Value: "x", IsAccepted: true},
	{Key: "items", Value: "x", IsAccepted: false},
	{Key: "items.0", Value: "x", IsAccepted: false},
	{Key: "items.2.qty", Value: "1", IsAccepted: true},
	{Key: "items.2.notes", Value: "x", IsAccepted: true},
	{Key: "items.2.notes.1", Value: "x", IsAccepted: true},
	{Key: "items.qty", Value: "1", IsAccepted: false},
	{Key: "attrs.color", Value: "x", IsAccepted: true},
	{Key: "attrs", Value: "x", IsAccepted: false},
	{Key: "places.home.street", Value: "x", IsAccepted: true},
	{Key: "places.home", Value: "x", IsAccepted: false},
	{Key: "tree.label", Value: "x", IsAccepted: true},
	{Key: "tree.children.0.label", Value: "x", IsAccepted: true},
	{Key: "a.b", Value: "x", IsAccepted: false},
	{Key: "Dotted", Value: "x", IsAccepted: false},
	{Key: "inner", Value: "x", IsAccepted: true},
	{Key: "Embedded.inner", Value: "x", IsAccepted: false},
	{Key: "deep", Value: "x", IsAccepted: true},
	{Key: "tagged.value", Value: "x", IsAccepted: true},
	{Key: "value", Value: "x", IsAccepted: false},
}
