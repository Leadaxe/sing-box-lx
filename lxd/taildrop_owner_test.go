//go:build with_lxd

package lxd

import (
	"errors"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
)

// fakeUsers is a user database for the key's table.
func fakeUsers(users map[string]user.User, groups map[string]user.Group) taildropLookup {
	return taildropLookup{
		user: func(name string) (*user.User, error) {
			if found, ok := users[name]; ok {
				return &found, nil
			}
			return nil, user.UnknownUserError(name)
		},
		userID: func(uid string) (*user.User, error) {
			for _, found := range users {
				if found.Uid == uid {
					return &found, nil
				}
			}
			return nil, user.UnknownUserIdError(0)
		},
		group: func(name string) (*user.Group, error) {
			if found, ok := groups[name]; ok {
				return &found, nil
			}
			return nil, user.UnknownGroupError(name)
		},
		groupID: func(gid string) (*user.Group, error) {
			for _, found := range groups {
				if found.Gid == gid {
					return &found, nil
				}
			}
			return nil, user.UnknownGroupIdError(gid)
		},
	}
}

func TestTaildropOwnerKey(t *testing.T) {
	linux := fakeUsers(map[string]user.User{
		"root":   {Username: "root", Uid: "0", Gid: "0"},
		"nobody": {Username: "nobody", Uid: "65534", Gid: "65534"},
		"alice":  {Username: "alice", Uid: "1000", Gid: "1000"},
		"zero":   {Username: "zero", Uid: "1001", Gid: "0"},
	}, map[string]user.Group{
		"root":    {Name: "root", Gid: "0"},
		"nogroup": {Name: "nogroup", Gid: "65534"},
		"alice":   {Name: "alice", Gid: "1000"},
		"media":   {Name: "media", Gid: "1500"},
	})
	for _, test := range []struct {
		value    string
		lookup   taildropLookup
		uid, gid uint32
		group    string
		off      string
		warn     bool
	}{
		{"", linux, 65534, 65534, "nogroup", "", false},
		{"alice", linux, 1000, 1000, "alice", "", false},
		{"alice:media", linux, 1000, 1500, "media", "", false},
		{"1234", linux, 1234, 65534, "nogroup", "", false},
		{"1234:1500", linux, 1234, 1500, "media", "", false},
		{"zero", linux, 1001, 65534, "nogroup", "", false},
		{"root", linux, 0, 0, "", `lxd: tailscale.taildrop_owner "root": received files must not belong to root; Taildrop is off on all nodes`, false},
		{"0", linux, 0, 0, "", `lxd: tailscale.taildrop_owner "0": received files must not belong to root; Taildrop is off on all nodes`, false},
		{"bob", linux, 0, 0, "", `lxd: tailscale.taildrop_owner "bob": no such user; Taildrop is off on all nodes`, false},
		{"alice:staff", linux, 0, 0, "", `lxd: tailscale.taildrop_owner "alice:staff": no such group; Taildrop is off on all nodes`, false},
		{"alice:0", linux, 0, 0, "", `lxd: tailscale.taildrop_owner "alice:0": the group must not be root's; Taildrop is off on all nodes`, false},
		{"alice:root", linux, 0, 0, "", `lxd: tailscale.taildrop_owner "alice:root": the group must not be root's; Taildrop is off on all nodes`, false},
		// No nobody (minimal images): 65534 without a lookup, Taildrop on.
		{"", fakeUsers(nil, nil), 65534, 65534, "65534", "", true},
		// macOS: nobody is -2.
		{"", fakeUsers(map[string]user.User{"nobody": {Username: "nobody", Uid: "-2", Gid: "-2"}},
			map[string]user.Group{"nobody": {Name: "nobody", Gid: "-2"}}), 4294967294, 4294967294, "nobody", "", false},
	} {
		owner := lookupTaildropOwner(test.value, test.lookup)
		if test.off != "" {
			if owner.off != test.off {
				t.Fatalf("%q: off %q, want %q", test.value, owner.off, test.off)
			}
			continue
		}
		if owner.off != "" || owner.uid != test.uid || owner.gid != test.gid || owner.groupName != test.group || (len(owner.warnings) > 0) != test.warn {
			t.Fatalf("%q: %+v", test.value, owner)
		}
	}
}

// A connection's taildrop_directory among the daemon's directories: 422
// (SPEC 181 §4.3).
func TestTaildropDirectoryRejected(t *testing.T) {
	stateDir, zone := tailscaleTestDirs(t)
	paths := testTailscalePaths(stateDir, stateDir)
	paths.stateDir = stateDir
	paths.coreDir = filepath.Join(stateDir, "core")
	paths.resourcesDir = filepath.Join(stateDir, "resources")
	paths.executableDir = filepath.Join(filepath.Dir(stateDir), "bin")
	node := filepath.Join(zone, "mine")
	for _, test := range []struct {
		name, value, want string
	}{
		{"the node's state directory", node, "must not contain the state directory of the node " + node},
		{"above the node", zone, "must not contain the state directory of the node"},
		{"the state dir", stateDir, "must not contain the state directory of the node"},
		{"core.dir", paths.coreDir, "must not contain core.dir " + paths.coreDir},
		{"resources.dir", paths.resourcesDir, "must not contain resources.dir"},
		{"the hooks", filepath.Join(stateDir, "hooks"), "must not contain <state_dir>/hooks"},
		{"the directory of sing-box", paths.executableDir, "must not contain the directory of sing-box"},
		{"inside the hooks", filepath.Join(stateDir, "hooks", "x"), "must not lie inside <state_dir>/hooks"},
		{"inside resources", filepath.Join(paths.resourcesDir, "x"), "must not lie inside resources.dir"},
		{"inside core.dir", filepath.Join(paths.coreDir, "x"), "must not lie inside core.dir"},
		{"inside another node", filepath.Join(zone, "other", "taildrop"), "must not lie inside tailscale.dir " + zone},
	} {
		t.Run(test.name, func(t *testing.T) {
			content := tailscaleConfigJSON(t, map[string]any{"type": "tailscale", "tag": "ts", "state_directory": node, "taildrop_directory": test.value})
			_, _, _, err := tailscaleCoreConfig(content, paths)
			var rejected *taildropDirectoryRejected
			if !errors.As(err, &rejected) || !strings.Contains(err.Error(), test.want) ||
				!strings.HasPrefix(err.Error(), `tailscale "ts": taildrop_directory `+test.value+" ") {
				t.Fatalf("%v, want %q", err, test.want)
			}
		})
	}
	// Strictly inside its own node: allowed.
	content := tailscaleConfigJSON(t, map[string]any{"type": "tailscale", "tag": "ts", "state_directory": node, "taildrop_directory": filepath.Join(node, "taildrop")})
	if _, _, _, err := tailscaleCoreConfig(content, paths); err != nil {
		t.Fatal(err)
	}
	// Taildrop off by the user: nothing is checked.
	content = tailscaleConfigJSON(t, map[string]any{"type": "tailscale", "tag": "ts", "disable_taildrop": true, "taildrop_directory": filepath.Join(stateDir, "hooks")})
	core, nodes, warnings, err := tailscaleCoreConfig(content, paths)
	if err != nil || len(warnings) != 0 || nodes[0].taildropDir != "" {
		t.Fatalf("%v %q %+v", err, warnings, nodes)
	}
	if got := coreEndpoint(t, core, "ts"); got["taildrop_directory"] != filepath.Join(stateDir, "hooks") || got["disable_taildrop"] != true {
		t.Fatalf("%v", got)
	}
}

// Taildrop off by the daemon: disable_taildrop in the core's copy, the
// node's WARN, the other nodes untouched (SPEC 181 §2, §4.2).
func TestTaildropOffInCoreCopy(t *testing.T) {
	stateDir, _ := tailscaleTestDirs(t)
	paths := testTailscalePaths(stateDir, stateDir)
	explicit := filepath.Join(stateDir, "inbox")
	content := tailscaleConfigJSON(t,
		map[string]any{"type": "tailscale", "tag": "default"},
		map[string]any{"type": "tailscale", "tag": "explicit", "taildrop_directory": explicit},
		map[string]any{"type": "tailscale", "tag": "false", "disable_taildrop": false},
	)
	// taildrop_dir cannot be used: the nodes without their own folder.
	paths.taildropOff = "start warning"
	core, _, warnings, err := tailscaleCoreConfig(content, paths)
	if err != nil {
		t.Fatal(err)
	}
	if got := coreEndpoint(t, core, "default"); got["disable_taildrop"] != true || got["taildrop_directory"] != nil {
		t.Fatalf("default %v", got)
	}
	if got := coreEndpoint(t, core, "false"); got["disable_taildrop"] != true {
		t.Fatalf("false %v", got)
	}
	if got := coreEndpoint(t, core, "explicit"); got["disable_taildrop"] != nil || got["taildrop_directory"] != explicit {
		t.Fatalf("explicit %v", got)
	}
	want := `lxd: tailscale "default": Taildrop is off (no receiving, no sending): tailscale.taildrop_dir ` + paths.taildrop + " cannot be used, see the start of the daemon"
	if len(warnings) != 3 || warnings[0] != want {
		t.Fatalf("%q", warnings)
	}
	// A connection's folder that fails: that node only.
	paths.taildropOff = ""
	paths.checkFolder = func(tag string, path string) string {
		if path == explicit {
			return "node warning " + tag
		}
		return ""
	}
	core, nodes, warnings, err := tailscaleCoreConfig(content, paths)
	if err != nil {
		t.Fatal(err)
	}
	if got := coreEndpoint(t, core, "explicit"); got["disable_taildrop"] != true {
		t.Fatalf("explicit %v", got)
	}
	if got := coreEndpoint(t, core, "default"); got["disable_taildrop"] != nil {
		t.Fatalf("default %v", got)
	}
	if len(warnings) != 2 || warnings[1] != "node warning explicit" || nodes[1].taildropDir != "" {
		t.Fatalf("%q %+v", warnings, nodes)
	}
	// taildrop_owner cannot be used: every node.
	paths.checkFolder = nil
	paths.allOff = "owner"
	core, _, _, err = tailscaleCoreConfig(content, paths)
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"default", "explicit", "false"} {
		if got := coreEndpoint(t, core, tag); got["disable_taildrop"] != true {
			t.Fatalf("%s %v", tag, got)
		}
	}
}
