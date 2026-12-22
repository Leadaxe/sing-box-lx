package http2client

import "context"

// waitSettingsLx is waitSettings with the bound of SPEC 161: a proxy that
// finished TLS and never sends its SETTINGS would hold every CONNECT but the
// first one for ever. Zero Config.SettingsTimeoutLx waits as upstream does.
func (cc *clientConn) waitSettingsLx(ctx context.Context) error {
	if cc.config.SettingsTimeoutLx <= 0 {
		return cc.waitSettings(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, cc.config.SettingsTimeoutLx)
	defer cancel()
	return cc.waitSettings(ctx)
}
