//go:build !with_quic

package trusttunnel

import "context"

// QUICIncluded reports whether the build carries the HTTP/3 half (with_quic).
const QUICIncluded = false

func validateCongestionControl(string) error {
	return nil
}

func (c *Client) connectQUIC(context.Context) (sessionConn, error) {
	return nil, ErrQUICNotIncluded
}
