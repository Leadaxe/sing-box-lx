package option

import (
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/json"
)

// lx: SPEC 156 — an explicit `"record_fragment": false` is the node's choice of
// a whole ClientHello, which lx.sniff_guard (SPEC 060) respects; an absent key
// leaves the split to the guard. Upstream folded `record_fragment` into the
// `fragment` method (`"record"`) and reads the old key as a plain bool, so the
// explicit false is kept in RecordFragmentSetLx and written back by
// MarshalJSON: the options go through a marshal and an unmarshal before the
// client is built.

// FragmentChosenLx reports whether the node chose its ClientHello split itself:
// any `fragment` method, or `record_fragment` present, false included.
func (o OutboundTLSOptions) FragmentChosenLx() bool {
	return o.Fragment != "" || o.RecordFragmentSetLx
}

// RecordFragmentChosenLx reports whether the node set record fragmentation
// explicitly: `fragment: "record"`, or `record_fragment` present.
func (o OutboundTLSOptions) RecordFragmentChosenLx() bool {
	return o.Fragment == C.TLSFragmentRecord || o.RecordFragmentSetLx
}

// MarshalJSON writes an explicit `"record_fragment": false` back, so that the
// choice survives the round trip.
func (o OutboundTLSOptions) MarshalJSON() ([]byte, error) {
	if !o.RecordFragmentSetLx || o.Fragment == C.TLSFragmentRecord {
		return json.Marshal((*_OutboundTLSOptions)(&o))
	}
	return json.Marshal(struct {
		*_OutboundTLSOptions
		RecordFragment bool `json:"record_fragment"`
	}{_OutboundTLSOptions: (*_OutboundTLSOptions)(&o)})
}
