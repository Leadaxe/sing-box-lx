//go:build with_lxd && windows

package lxd

import (
	"golang.org/x/sys/windows"
)

// foreignTempDirectory says why an existing component under <temp> is not the
// daemon's, "" when it is: its owner is neither the daemon's account nor an
// administrative one (SPEC 180 §3.2 step 5).
func foreignTempDirectory(path string) string {
	facts, err := readSecurityFacts(path)
	if err != nil {
		return path + " cannot be read: " + err.Error()
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return path + " cannot be checked: " + err.Error()
	}
	if daemonOwnedSID(facts.Owner.SID, user.User.Sid.String()) {
		return ""
	}
	return path + " belongs to " + principalName(facts.Owner) + ", not to the daemon's account"
}
