//go:build with_lxd && !windows

package lxd

import (
	"errors"
	"syscall"
)

// listenErrorWaits: the address does not exist yet, or the port is held.
func listenErrorWaits(err error) bool {
	return errors.Is(err, syscall.EADDRNOTAVAIL) || errors.Is(err, syscall.EADDRINUSE)
}
