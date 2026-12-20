package daemon

// lx: SPEC 192 — holds *logLine, upstream holds *log.Entry
type logRing struct {
	entries  []*logLine // lx: SPEC 192
	maxLines int
	start    int
}

func (r *logRing) push(entry *logLine) { // lx: SPEC 192
	if r.maxLines <= 0 {
		return
	}
	if len(r.entries) < r.maxLines {
		r.entries = append(r.entries, entry)
		return
	}
	r.entries[r.start] = entry
	r.start++
	if r.start == len(r.entries) {
		r.start = 0
	}
}

func (r *logRing) array() []*logLine { // lx: SPEC 192
	result := make([]*logLine, 0, len(r.entries)) // lx: SPEC 192
	result = append(result, r.entries[r.start:]...)
	result = append(result, r.entries[:r.start]...)
	return result
}

func (r *logRing) reset() {
	clear(r.entries)
	r.entries = r.entries[:0]
	r.start = 0
}
