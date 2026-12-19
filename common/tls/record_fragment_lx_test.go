// lx: SPEC 156 — the node's record_fragment tells "not set" from an explicit
// false; lx.sniff_guard (SPEC 060, P6) relies on it.
package tls

import (
	"context"
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
)

// TestRecordFragmentJSON: an explicit `false` must survive decoding as a set
// value, distinct from an absent key — that is the whole opt-out. lx: SPEC 156.
func TestRecordFragmentJSON(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		input      string
		wantSet    bool
		wantRecord bool
		output     string
	}{
		{`{}`, false, false, `{}`},
		{`{"record_fragment":false}`, true, false, `{"record_fragment":false}`},
		// Upstream folded record_fragment into the fragment method.
		{`{"record_fragment":true}`, true, true, `{"fragment":"record"}`},
		{`{"fragment":"segment","record_fragment":false}`, true, false, `{"fragment":"segment","record_fragment":false}`},
	} {
		var options option.OutboundTLSOptions
		if err := json.UnmarshalContext(context.Background(), []byte(tc.input), &options); err != nil {
			t.Fatalf("%s: %v", tc.input, err)
		}
		if options.RecordFragmentChosenLx() != tc.wantSet || (options.Fragment == C.TLSFragmentRecord) != tc.wantRecord {
			t.Errorf("%s: fragment = %q (set %v)", tc.input, options.Fragment, options.RecordFragmentSetLx)
		}
		// Round trip keeps the explicit false: re-serialised configs (running
		// config export, lxd) must not lose the opt-out.
		encoded, err := json.Marshal(options)
		if err != nil {
			t.Fatal(err)
		}
		if string(encoded) != tc.output {
			t.Errorf("round trip: got %s, want %s", encoded, tc.output)
		}
	}
}

// lxFragmentMethod maps the helpers' pair of flags onto the fragment method:
// record_fragment wins, as only one method can be set since upstream folded
// it into `fragment`.
func lxFragmentMethod(fragment bool, recordFragment *bool) option.TLSFragment {
	switch {
	case recordFragment != nil && *recordFragment:
		return C.TLSFragmentRecord
	case fragment:
		return C.TLSFragmentSegment
	default:
		return ""
	}
}

func lxBoolPtr(b bool) *bool {
	return &b
}
