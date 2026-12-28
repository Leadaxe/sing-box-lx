package wireguard

// IPv4FirstForTest reports whether a handshake begins with IPv4 now (SPEC 212).
func (w *Endpoint) IPv4FirstForTest() bool {
	return w.overWireGuardLx()
}
