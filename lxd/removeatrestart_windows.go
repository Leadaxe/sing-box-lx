//go:build with_lxd && windows

package lxd

import "golang.org/x/sys/windows"

func init() {
	removeAtRestart = func(path string) error {
		from, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return err
		}
		return windows.MoveFileEx(from, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
	}
}
