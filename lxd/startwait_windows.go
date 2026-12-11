//go:build with_lxd && windows

package lxd

import (
	"errors"
	"syscall"
)

// WSAEADDRINUSE and WSAEADDRNOTAVAIL: the port is held, the address does
// not exist yet.
const (
	wsaAddressInUse        = syscall.Errno(10048)
	wsaAddressNotAvailable = syscall.Errno(10049)
)

func listenErrorWaits(err error) bool {
	return errors.Is(err, wsaAddressInUse) || errors.Is(err, wsaAddressNotAvailable)
}
