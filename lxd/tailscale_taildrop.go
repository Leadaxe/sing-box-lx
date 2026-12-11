//go:build with_lxd

package lxd

// The Taildrop inbox term (SPEC 176 §6а, ALGORITHM §4а). A received file the
// client never deleted would stay on the daemon's disk for good: downloading
// does not remove it. The pass removes a file that has lain in a node's inbox
// for taildrop_retention_days of the daemon's running time, counted from the
// pass that first saw it. Delivery to the user is the client's: it downloads
// through the core's API.

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
)

// The core's names for a file still being received and for a removal it
// could not finish (Windows). They are unexported in protocol/tailscale
// (taildrop.go: taildropPartialSuffix, taildropDeletedSuffix), so they are
// repeated here; the core cleans such files up itself.
const (
	taildropPartialSuffix = ".partial"
	taildropDeletedSuffix = ".deleted"
)

// taildropDeleteTimeout bounds the core call: it runs under applyAccess.
const taildropDeleteTimeout = 10 * time.Second

// taildropFileDeleter removes a received file through the running core, the
// call DeleteTaildropFile serves: the core removes it and tells the inbox
// subscribers. A removal behind the core's back would leave their list stale
// until the next change.
type taildropFileDeleter interface {
	DeleteTaildropFile(ctx context.Context, endpointTag string, name string) error
}

func (s observableService) DeleteTaildropFile(ctx context.Context, endpointTag string, name string) error {
	_, err := s.StartedService.DeleteTaildropFile(ctx, &daemon.DeleteTaildropFileRequest{EndpointTag: endpointTag, Name: name})
	return err
}

// taildropInbox is one node's inbox as the pass sees it.
type taildropInbox struct {
	key  string // foldPath of the inbox's path under taildrop_dir
	tag  string
	path string // absolute
	// throughCore: the core runs this node now (active config, core up).
	throughCore bool
}

// tailscaleTaildropInboxes lists the inboxes under taildrop_dir of the nodes
// of the active and last-good config, the active one first for an inbox both
// name. An inbox the config sets elsewhere is not the daemon's (SPEC 180 §6).
func (c *controller) tailscaleTaildropInboxes() ([]taildropInbox, error) {
	c.stateAccess.Lock()
	active, running := c.activeContent, c.running
	c.stateAccess.Unlock()
	activeNodes, err := c.tailscaleNodesOf(active)
	if err != nil {
		return nil, err
	}
	nodes, err := c.tailscaleStateNodes()
	if err != nil {
		return nil, err
	}
	var inboxes []taildropInbox
	seen := map[string]bool{}
	for index, node := range append(activeNodes, nodes...) {
		relative, inside := taildropRelative(c.infoTaildropDir, node.taildropDir)
		if !inside {
			continue
		}
		key := foldPath(relative)
		if seen[key] {
			continue
		}
		seen[key] = true
		inboxes = append(inboxes, taildropInbox{
			key:         key,
			tag:         node.tag,
			path:        node.taildropDir,
			throughCore: running && index < len(activeNodes),
		})
	}
	return inboxes, nil
}

// taildropRelative is path relative to the Taildrop root, when it lies
// strictly inside it.
func taildropRelative(root string, path string) (string, bool) {
	if root == "" || path == "" {
		return "", false
	}
	relative, err := filepath.Rel(foldPath(filepath.Clean(root)), foldPath(filepath.Clean(path)))
	if err != nil || relative == "." || !filepath.IsLocal(relative) {
		return "", false
	}
	return relative, true
}

// tailscaleTaildropPass applies F1–F5 to every inbox under taildrop_dir.
// Caller holds applyAccess; the pass's config checks (G8) already passed.
func (c *controller) tailscaleTaildropPass() {
	gc := c.tailscaleGC
	// SPEC 181 §5.2: root does not act in a Taildrop folder that failed
	// its checks; the records wait until it passes.
	if c.taildrop.off != "" {
		return
	}
	inboxes, err := c.tailscaleTaildropInboxes()
	if err != nil {
		log.Warn(E.Cause(err, "lxd: Taildrop inbox term skipped"))
		return
	}
	var root *os.Root
	if c.infoTaildropDir != "" {
		root, err = openTailscaleStateRoot(c.infoTaildropDir)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				log.Warn(E.Cause(err, "lxd: Taildrop inbox term skipped"))
			}
			root = nil
		}
	}
	if root != nil {
		defer root.Close()
	}
	now := gc.now()
	live := map[string]bool{}
	for _, inbox := range inboxes {
		live[inbox.key] = true
		if c.taildropFolderOff(inbox.path) {
			continue
		}
		files, opened := openTaildropInbox(root, inbox.path)
		if opened == nil {
			// No inbox (yet): nothing received, nothing to keep (F3).
			delete(gc.inboxes, inbox.key)
			continue
		}
		record := gc.inboxes[inbox.key]
		if record == nil {
			record = map[string]int64{}
			gc.inboxes[inbox.key] = record
		}
		seen := map[string]bool{}
		for _, name := range files {
			seen[name] = true
			firstSeen, recorded := record[name]
			if !recorded {
				// F1: the term starts now, never removed in this pass.
				record[name] = now
				continue
			}
			if now-firstSeen < gc.taildropRetention {
				continue
			}
			// F2.
			if err = c.removeTaildropFile(opened, inbox, name); err != nil {
				log.Warn(E.Cause(err, "lxd: remove Taildrop file ", name, " of ", inbox.tag))
				continue
			}
			log.Info("lxd: removed Taildrop file ", name, " of ", inbox.tag, " past its term")
			delete(record, name)
		}
		opened.Close()
		for name := range record {
			if !seen[name] {
				// F3: the client deleted it, or the core did.
				delete(record, name)
			}
		}
		if len(record) == 0 {
			delete(gc.inboxes, inbox.key)
		}
	}
	for key := range gc.inboxes {
		if !live[key] {
			// The node left both configs: its inbox goes with its directory.
			delete(gc.inboxes, key)
		}
	}
}

// removeTaildropFile removes one received file: through the core when it runs
// the node, so subscribers see the change; otherwise, or when the core
// refuses, from disk inside the opened inbox, which never follows a symlink
// out of it.
func (c *controller) removeTaildropFile(inbox *os.Root, node taildropInbox, name string) error {
	if node.throughCore {
		if deleter, ok := c.service.(taildropFileDeleter); ok {
			ctx, cancel := context.WithTimeout(context.Background(), taildropDeleteTimeout)
			err := deleter.DeleteTaildropFile(ctx, node.tag, name)
			cancel()
			if err == nil {
				if _, statErr := inbox.Lstat(name); errors.Is(statErr, fs.ErrNotExist) {
					return nil
				}
			}
		}
	}
	err := inbox.Remove(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// openTaildropInbox opens a node's inbox inside the zone and lists the files
// the term applies to: regular files directly in it, not the core's partial
// or deleted ones (F4). No component of the inbox under the zone may be a
// symlink. nil when the inbox does not exist or is not reachable safely.
func openTaildropInbox(root *os.Root, path string) ([]string, *os.Root) {
	if root == nil {
		return nil, nil
	}
	// Folded like every path comparison here: on macOS and Windows a config
	// may spell the zone in another case, and those file systems accept it.
	relative, err := filepath.Rel(foldPath(filepath.Clean(root.Name())), foldPath(filepath.Clean(path)))
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return nil, nil
	}
	prefix := ""
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		prefix = filepath.Join(prefix, part)
		info, statErr := root.Lstat(prefix)
		if statErr != nil || !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
			return nil, nil
		}
	}
	inbox, err := root.OpenRoot(relative)
	if err != nil {
		return nil, nil
	}
	directory, err := inbox.Open(".")
	if err != nil {
		inbox.Close()
		return nil, nil
	}
	entries, err := directory.ReadDir(-1)
	directory.Close()
	if err != nil {
		inbox.Close()
		return nil, nil
	}
	var files []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || strings.HasSuffix(name, taildropPartialSuffix) || strings.HasSuffix(name, taildropDeletedSuffix) {
			continue
		}
		files = append(files, name)
	}
	sort.Strings(files)
	return files, inbox
}

// taildropFolderOff: a Taildrop folder that fails its check is not touched
// by the retention (SPEC 181 §4.2 under root, §6 under another user).
func (c *controller) taildropFolderOff(path string) bool {
	if c.taildrop.rootShaped() {
		return checkTaildropFolder(path, c.taildrop.owner) != nil
	}
	if runtime.GOOS == "windows" {
		return false
	}
	_, problem := trustedDir(path, daemonTrustRule())
	return problem != nil
}
