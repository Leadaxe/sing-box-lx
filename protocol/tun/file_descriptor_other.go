//go:build !linux

package tun

import (
	"github.com/sagernet/sing-tun"
	E "github.com/sagernet/sing/common/exceptions"
)

func openFileDescriptorTUN(options tun.Options) (tun.Tun, string, error) {
	return nil, "", E.New("`file_descriptor` is only supported on Linux")
}
