package dialer

// lx: SPEC 187 — the interface lx.fast_fail.auto judges a direct outbound by
// (ALGORITHM §10, AU1).

// BindInterfaceLx is the interface the dialer binds to: its bind_interface,
// or route.default_interface; empty when it follows the default interface.
func (d *DefaultDialer) BindInterfaceLx() string {
	return d.bindInterface
}
