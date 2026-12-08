//go:build linux

package tun

import (
	"github.com/sagernet/sing-tun"
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/sys/unix"
)

func openFileDescriptorTUN(options tun.Options) (tun.Tun, string, error) {
	inheritedFd := options.FileDescriptor
	dupFd, err := unix.FcntlInt(uintptr(inheritedFd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, "", E.Cause(err, "duplicate file descriptor")
	}
	options.FileDescriptor = dupFd
	tunInterface, err := tun.New(options)
	if err != nil {
		_ = unix.Close(dupFd)
		return nil, "", err
	}
	tunName, err := tunInterface.Name()
	if err != nil {
		_ = tunInterface.Close()
		return nil, "", E.Cause(err, "query tun name")
	}
	unix.CloseOnExec(inheritedFd)
	return tunInterface, tunName, nil
}
