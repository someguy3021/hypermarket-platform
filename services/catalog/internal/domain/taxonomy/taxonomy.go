// Package taxonomy is the catalog domain for the Ozon-style category tree
// and its attribute templates. Like every domain package it imports only
// the standard library.
package taxonomy

import (
	"errors"
	"fmt"
	"strings"
)

// Merchant is a seller entity owning products (seller platform).
type Merchant struct {
	ID          string
	Slug        string
	Title       string
	Description string
	Status      string
	UserID      string
}

// AttributeType enumerates the typed attribute values a definition accepts.
type AttributeType string

const (
	TypeString AttributeType = "string"
	TypeNumber AttributeType = "number"
	TypeEnum   AttributeType = "enum"
	TypeBool   AttributeType = "bool"
)

// AttributeValue is one typed value; exactly one field is meaningful,
// selected by Kind. The zero value is invalid (Kind is empty).
type AttributeValue struct {
	Kind   AttributeType
	String string
	Number float64
	Bool   bool
}

// NewStringValue wraps a string/enum value.
func NewStringValue(v string) AttributeValue {
	return AttributeValue{Kind: TypeString, String: v}
}

// NewNumberValue wraps a numeric value.
func NewNumberValue(v float64) AttributeValue {
	return AttributeValue{Kind: TypeNumber, Number: v}
}

// NewBoolValue wraps a boolean value.
func NewBoolValue(v bool) AttributeValue {
	return AttributeValue{Kind: TypeBool, Bool: v}
}

var (
	// ErrInvalidValue means a value does not fit its definition.
	ErrInvalidValue = errors.New("taxonomy: invalid attribute value")
)

// Category is one node of the category tree; roots have ParentID == "".
type Category struct {
	ID       string
	ParentID string
	Slug     string
	Title    string
	Children []Category
}

// ProductAttribute is the display form of one product attribute: the
// definition key, its localized title, the type, the typed value and the
// storefront-ready display string (value formatted with its unit).
type ProductAttribute struct {
	Key     string
	Title   string
	Type    AttributeType
	Unit    string
	Value   AttributeValue
	Display string
}

// AttributeDef is a template attribute attached to one category node and
// inherited by the node's subtree.
type AttributeDef struct {
	ID         string
	CategoryID string
	Key        string
	Title      string
	Type       AttributeType
	Unit       string
	Required   bool
	Filterable bool
	// EnumValues lists the allowed labels for TypeEnum, in display order.
	EnumValues []string
}

// Validate checks the value against the definition's type (and enum
// whitelist). Filters and writes both pass through here — bad input never
// reaches SQL.
func (d AttributeDef) Validate(v AttributeValue) error {
	switch d.Type {
	case TypeString:
		if v.Kind != TypeString {
			return fmt.Errorf("%w: %s expects a string value", ErrInvalidValue, d.Key)
		}
	case TypeEnum:
		if v.Kind != TypeString {
			return fmt.Errorf("%w: %s expects an enum label", ErrInvalidValue, d.Key)
		}
		for _, allowed := range d.EnumValues {
			if allowed == v.String {
				return nil
			}
		}
		return fmt.Errorf("%w: %q is not an allowed %s value", ErrInvalidValue, v.String, d.Key)
	case TypeNumber:
		if v.Kind != TypeNumber {
			return fmt.Errorf("%w: %s expects a number value", ErrInvalidValue, d.Key)
		}
	case TypeBool:
		if v.Kind != TypeBool {
			return fmt.Errorf("%w: %s expects a bool value", ErrInvalidValue, d.Key)
		}
	default:
		return fmt.Errorf("%w: unknown type %q", ErrInvalidValue, string(d.Type))
	}
	return nil
}

// Label renders a value for display (enum labels come from the definition).
func (d AttributeDef) Label(v AttributeValue) string {
	switch d.Type {
	case TypeNumber:
		return strings.TrimSpace(fmt.Sprintf("%g %s", v.Number, d.Unit))
	case TypeBool:
		if v.Bool {
			return "да"
		}
		return "нет"
	default:
		return v.String
	}
}
