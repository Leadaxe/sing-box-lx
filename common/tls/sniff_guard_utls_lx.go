//go:build with_utls

package tls

import "net"

// lx: SPEC 060 — the uTLS engines under lx.sniff_guard; REALITY writes its
// ClientHello through the wrapper of its uTLS config (SPEC 088).

func (c *UTLSClientConfig) sniffGuardNodeLx() sniffGuardNode {
	return c.clientHello.sniffGuardNodeLx(c.ctx, c.fragmentChosen)
}

// wrapClientConn puts the ClientHello wrappers the config asked for around the
// raw connection; REALITY builds its UConn by hand and takes them from here
// (SPEC 088).
func (c *UTLSClientConfig) wrapClientConn(conn net.Conn) (net.Conn, error) {
	return c.clientHello.wrapConnLx(c.ctx, conn)
}

func (e *RealityClientConfig) sniffGuardNodeLx() sniffGuardNode {
	return e.uClient.sniffGuardNodeLx()
}
