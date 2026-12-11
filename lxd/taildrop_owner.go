//go:build with_lxd

package lxd

// The owner of received Taildrop files (SPEC 181 §2). The daemon runs as
// root and the core inside it: a file a peer sends would belong to root and
// pass every "owned by root" check. Under a root daemon on unix every received
// file goes to tailscale.taildrop_owner with mode 0600, and the Taildrop
// folders stay root's, group the owner's group, mode 0750: only root writes
// them, the owner lists them and reads the files through the group.

import (
	"os"
	"os/user"
	"runtime"
	"strconv"
	"strings"
)

// taildropFallbackID is uid and gid when there is no user nobody.
const taildropFallbackID = 65534

// taildropOwner is tailscale.taildrop_owner as the daemon uses it.
type taildropOwner struct {
	// active: the daemon gives files and folders away (root on unix).
	active bool
	uid    uint32
	gid    uint32
	// groupName names the group in the advice (chgrp <group>).
	groupName string
	// off is the WARN text when the value cannot be used: Taildrop is off
	// on every node.
	off string
	// value is the key as daemon.json gives it, for /admin/info.
	value string
	// warnings are logged at start and change nothing else.
	warnings []string
}

// resolveTaildropOwner reads the key. value is "", "user" or "user:group";
// a number is taken as is, a name is looked up.
func resolveTaildropOwner(value string) taildropOwner {
	if runtime.GOOS == "windows" {
		if value != "" {
			return taildropOwner{warnings: []string{"lxd: tailscale.taildrop_owner has no effect on Windows"}}
		}
		return taildropOwner{}
	}
	if os.Geteuid() != 0 {
		if value != "" {
			return taildropOwner{warnings: []string{"lxd: tailscale.taildrop_owner has no effect: the daemon does not run as root"}}
		}
		return taildropOwner{}
	}
	return lookupTaildropOwner(value, taildropLookup{user: user.Lookup, userID: user.LookupId, group: user.LookupGroup, groupID: user.LookupGroupId})
}

// taildropLookup is the user database; tests replace it.
type taildropLookup struct {
	user    func(name string) (*user.User, error)
	userID  func(uid string) (*user.User, error)
	group   func(name string) (*user.Group, error)
	groupID func(gid string) (*user.Group, error)
}

func lookupTaildropOwner(value string, lookup taildropLookup) taildropOwner {
	owner := taildropOwner{active: true}
	turnOff := func(reason string) taildropOwner {
		return taildropOwner{active: true, value: value, off: "lxd: tailscale.taildrop_owner " + strconv.Quote(value) + ": " + reason + "; " + taildropAllOffTail}
	}
	if value == "" {
		nobody, err := lookup.user("nobody")
		if err != nil {
			owner.uid, owner.gid = taildropFallbackID, taildropFallbackID
			owner.groupName = strconv.Itoa(taildropFallbackID)
			owner.warnings = append(owner.warnings, "lxd: tailscale.taildrop_owner is not set and there is no user nobody; received files go to uid 65534, gid 65534")
			return owner
		}
		owner.uid, _ = parseID(nobody.Uid)
		gid, _ := parseID(nobody.Gid)
		owner.gid, owner.groupName = primaryTaildropGroup(gid, lookup)
		return owner
	}
	userPart, groupPart, hasGroup := strings.Cut(value, ":")
	var primary uint32
	primaryKnown := false
	if uid, isNumber := parseID(userPart); isNumber {
		owner.uid = uid
		if found, err := lookup.userID(userPart); err == nil {
			primary, primaryKnown = parseID(found.Gid)
		}
	} else {
		found, err := lookup.user(userPart)
		if err != nil || userPart == "" {
			return turnOff("no such user")
		}
		owner.uid, _ = parseID(found.Uid)
		primary, primaryKnown = parseID(found.Gid)
	}
	if owner.uid == 0 {
		return turnOff("received files must not belong to root")
	}
	if hasGroup {
		if gid, isNumber := parseID(groupPart); isNumber {
			owner.gid, owner.groupName = gid, groupPart
			if found, err := lookup.groupID(groupPart); err == nil {
				owner.groupName = found.Name
			}
		} else {
			found, err := lookup.group(groupPart)
			if err != nil || groupPart == "" {
				return turnOff("no such group")
			}
			owner.gid, _ = parseID(found.Gid)
			owner.groupName = groupPart
		}
		if owner.gid == 0 {
			return turnOff("the group must not be root's")
		}
		return owner
	}
	if !primaryKnown {
		primary = 0
	}
	owner.gid, owner.groupName = primaryTaildropGroup(primary, lookup)
	return owner
}

// primaryTaildropGroup is the primary group when it is not root's, else the
// group of nobody, else 65534 (SPEC 181 §2).
func primaryTaildropGroup(gid uint32, lookup taildropLookup) (uint32, string) {
	if gid != 0 {
		name := strconv.FormatUint(uint64(gid), 10)
		for _, id := range idSpellings(gid) {
			if found, err := lookup.groupID(id); err == nil {
				return gid, found.Name
			}
		}
		return gid, name
	}
	if nobody, err := lookup.user("nobody"); err == nil {
		if nobodyGID, _ := parseID(nobody.Gid); nobodyGID != 0 {
			return primaryTaildropGroup(nobodyGID, lookup)
		}
	}
	for _, name := range []string{"nogroup", "nobody"} {
		if found, err := lookup.group(name); err == nil {
			if foundGID, _ := parseID(found.Gid); foundGID != 0 {
				return foundGID, name
			}
		}
	}
	return taildropFallbackID, strconv.Itoa(taildropFallbackID)
}

// parseID reads a uid or gid; macOS writes nobody as -2, which is
// 4294967294 in a stat result.
func parseID(value string) (uint32, bool) {
	number, err := strconv.ParseInt(value, 10, 64)
	if err != nil || number < -1<<31 || number > 1<<32-1 {
		return 0, false
	}
	if number < 0 {
		return uint32(int32(number)), true
	}
	return uint32(number), true
}

// lookupGroupID is the name of a group, for the texts.
func lookupGroupID(gid string) (string, error) {
	found, err := user.LookupGroupId(gid)
	if err != nil {
		return "", err
	}
	return found.Name, nil
}

// idSpellings are the ways the user database may write an id: macOS writes
// nobody's -2, a stat result reads 4294967294.
func idSpellings(id uint32) []string {
	spellings := []string{strconv.FormatUint(uint64(id), 10)}
	if int32(id) < 0 {
		spellings = append(spellings, strconv.FormatInt(int64(int32(id)), 10))
	}
	return spellings
}
