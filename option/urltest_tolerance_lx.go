package option

// lx:begin SPEC 168 urltest tolerance
//
// The `tolerance` key of a urltest group is a number of milliseconds or false.
// The number is upstream's threshold of a switch to a faster node; false tells
// the group not to switch by speed at all and to hold the node until it fails
// (SPEC 116). true has no meaning and is rejected.

import (
	"github.com/sagernet/sing-box/schema"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
)

// URLTestTolerance is the value of the `tolerance` key. The field that holds it
// is a pointer: a nil pointer is an absent key, and false survives the re-marshal
// of the options, which drops zero values.
type URLTestTolerance struct {
	// Value is the threshold in milliseconds; 0 is upstream's default.
	Value uint16
	// Never is set by false: no switch by speed.
	Never bool
}

// Milliseconds is the threshold for upstream; an absent key and false give 0,
// which upstream reads as its default.
func (t *URLTestTolerance) Milliseconds() uint16 {
	if t == nil || t.Never {
		return 0
	}
	return t.Value
}

// Hold reports `tolerance: false`.
func (t *URLTestTolerance) Hold() bool {
	return t != nil && t.Never
}

func (t URLTestTolerance) MarshalJSON() ([]byte, error) {
	if t.Never {
		return []byte("false"), nil
	}
	return json.Marshal(t.Value)
}

func (t *URLTestTolerance) UnmarshalJSON(content []byte) error {
	var never bool
	if err := json.Unmarshal(content, &never); err == nil {
		if never {
			return E.New("urltest tolerance: true has no meaning; use a number of milliseconds, or false to hold the node until it fails")
		}
		*t = URLTestTolerance{Never: true}
		return nil
	}
	var value uint16
	if err := json.Unmarshal(content, &value); err != nil {
		return E.Cause(err, "urltest tolerance: a number of milliseconds or false")
	}
	*t = URLTestTolerance{Value: value}
	return nil
}

// DescribeSchema describes the value for `sing-box schema`: a number of
// milliseconds or false, mirroring UnmarshalJSON. A custom JSON type must
// describe itself, otherwise the generator aborts on the field.
func (t URLTestTolerance) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return builder.Define("URLTestTolerance", func() (*schema.Node, error) {
		return schema.AnyOf(
			schema.UnsignedNode(16),
			&schema.Node{Type: "boolean", Enum: []any{false}},
		), nil
	})
}

// lx:end SPEC 168
