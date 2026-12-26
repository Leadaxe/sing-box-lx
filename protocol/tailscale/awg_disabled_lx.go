//go:build with_tailscale && (!with_awg || !with_tailscale_awg)

package tailscale

import (
	"errors"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
)

func compileTransportLx(_ option.TailscaleAWGOptions, _ int, _ log.ContextLogger) (transportConfigLx, error) {
	return transportConfigLx{}, errors.New("tailscale_awg_core_unsupported")
}
