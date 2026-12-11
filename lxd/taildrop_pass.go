//go:build with_lxd

package lxd

import (
	"os"
	"path/filepath"

	"github.com/sagernet/sing-box/common/lxtaildrop"
	"github.com/sagernet/sing-box/log"
)

// installTaildropOwner sets the core's hook: every file the core creates in
// a Taildrop folder goes to taildrop_owner with mode 0600, by descriptor
// (SPEC 181 §5.1). Without a usable owner the hook stays nil.
func installTaildropOwner(owner taildropOwner) {
	if !owner.active || owner.off != "" {
		lxtaildrop.FileCreated = nil
		return
	}
	uid, gid := int(owner.uid), int(owner.gid)
	lxtaildrop.FileCreated = func(file *os.File) error {
		if err := file.Chown(uid, gid); err != nil {
			return err
		}
		return file.Chmod(0o600)
	}
}

// taildropStartPass gives the daemon's own Taildrop folders their shape and
// the received files in them their owner, on every start before the core
// starts (SPEC 181 §5.2): <taildrop_dir>/<node name> and the old default
// <tailscale_dir>/<node>/taildrop of the nodes of the active and last-good
// config. A connection's explicit folder and an operator's taildrop_dir are
// never walked: an operator's root file there must not be given away.
func (c *controller) taildropStartPass() {
	if !c.taildrop.rootShaped() || c.taildrop.allOff() != "" {
		return
	}
	nodes, err := c.tailscaleStateNodes()
	if err != nil {
		log.Warn("lxd: Taildrop: the received files are not given to ", userName(c.taildrop.owner.uid), ": ", err)
		return
	}
	seen := map[string]bool{}
	for _, node := range nodes {
		var folders []string
		if c.taildrop.off == "" && c.infoTaildropDir != "" {
			folders = append(folders, filepath.Join(c.infoTaildropDir, tailscaleNodeName(node.tag)))
		}
		if node.name != "" && c.infoTailscaleDir != "" {
			folders = append(folders, filepath.Join(c.infoTailscaleDir, node.name, defaultTaildropDirName))
		}
		for _, folder := range folders {
			key := foldPath(folder)
			if seen[key] {
				continue
			}
			seen[key] = true
			shapeTaildropFolder(folder, c.taildrop.owner)
		}
	}
}
