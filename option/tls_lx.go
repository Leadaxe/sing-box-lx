package option

// RecordFragmentEnabled reports whether `record_fragment` is set to true.
//
// The field is a pointer so that an explicit `false` stays distinguishable from
// an absent key: an absent key leaves the split of the ClientHello to
// lx.sniff_guard (SPEC 060), a set one, `false` included, is the node's own
// choice. Everything that only needs the
// effective on/off value reads it through here. lx: SPEC 156.
func (o OutboundTLSOptions) RecordFragmentEnabled() bool {
	return o.RecordFragment != nil && *o.RecordFragment
}
