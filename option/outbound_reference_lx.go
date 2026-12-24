package option

// OutboundTagsLx returns the tags of the references. lx: our passes over the
// config work on nodes; the peer or exit node a reference selects inside one
// does not change which node it is.
func OutboundTagsLx(references []OutboundReference) []string {
	tags := make([]string, len(references))
	for i, reference := range references {
		tags[i] = reference.Tag
	}
	return tags
}
