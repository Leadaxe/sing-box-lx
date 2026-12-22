package cachefile

// lx: SPEC 201 — a corrupted database that cannot be created anew. resetDB
// then leaves the instance without a database for the rest of its life and
// says so in the log. Upstream's Flush keeps a failed batch for the next try,
// which is right for a passing write error, but here every try fails: the
// queue would grow without limit and, once over the buffer size, be flushed
// again on every DNS answer.

// dropPendingWithoutDatabase empties the write queue of an instance that has
// no database left. A failed write to an open database is not its business.
func (c *CacheFile) dropPendingWithoutDatabase() bool {
	if c.database() != nil {
		return false
	}
	c.pendingAccess.Lock()
	defer c.pendingAccess.Unlock()
	c.pending = newPendingWrites()
	return true
}
