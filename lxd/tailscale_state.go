//go:build with_lxd

package lxd

// Tailscale state directories (SPEC 176): the launcher deletes the state of a
// node it removed, and in daemon mode that directory belongs to the daemon's
// user (root, SYSTEM), so the launcher cannot remove it itself. The daemon
// lists and removes directories one level under <state_dir>/tailscale, its
// zone; a directory outside it is never reachable through these routes.
//
// The root may still be swapped for a symlink, so every operation goes
// through an os.Root opened on the root and checked after the open: no
// component of the path is a symlink the user could have placed, and the
// opened directory is the one the path names. The os.Root keeps the removal
// inside that directory whatever happens to the path.
//
// A directory in use is refused: one that is, contains or lies inside the
// state or Taildrop directory of a Tailscale endpoint in the active or the
// last-good config (rollback would bring that endpoint back), with the paths
// as the daemon sets them for the core. A config that cannot be read refuses
// the delete instead of green-lighting it.

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	E "github.com/sagernet/sing/common/exceptions"
)

const tailscaleStateRootName = "tailscale"

// errTailscaleStateName marks a request error (400), as opposed to an I/O
// error of the daemon (500).
var errTailscaleStateName = E.New("bad tailscale state directory name")

type tailscaleStateEntry struct {
	Name   string   `json:"name"`
	InUse  bool     `json:"in_use"`
	UsedBy []string `json:"used_by,omitempty"`
	// Tags are the tags the daemon saw the directory under (SPEC 176 §6).
	Tags []string `json:"tags,omitempty"`
	// ExpiresInSeconds is the daemon running time left before collection
	// removes the directory; absent while its term does not run.
	ExpiresInSeconds *int64 `json:"expires_in_seconds,omitempty"`
}

type tailscaleStateList struct {
	Root             string                `json:"root"`
	RetentionSeconds int64                 `json:"retention_seconds"`
	Directories      []tailscaleStateEntry `json:"directories"`
}

// tailscaleStateUse is one directory a config's Tailscale endpoint uses.
type tailscaleStateUse struct {
	path string
	tag  string
}

// tailscaleStateRoot is the zone: tailscale.dir, <state_dir>/tailscale by
// default (SPEC 180 §3).
func (c *controller) tailscaleStateRoot() (string, error) {
	if c.infoTailscaleDir == "" {
		return "", E.New("the daemon has no Tailscale directory")
	}
	return c.infoTailscaleDir, nil
}

// handleTailscaleStateList: GET /admin/tailscale-state. A missing root is an
// empty list: no Tailscale node has started under it yet.
func (c *controller) handleTailscaleStateList(writer http.ResponseWriter, request *http.Request) {
	rootPath, err := c.tailscaleStateRoot()
	if err != nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": err.Error()})
		return
	}
	c.applyAccess.Lock()
	defer c.applyAccess.Unlock()
	uses, err := c.tailscaleStateUses()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	result := tailscaleStateList{Root: rootPath, Directories: []tailscaleStateEntry{}}
	if c.tailscaleGC != nil {
		result.RetentionSeconds = c.tailscaleGC.retention
	}
	root, err := openTailscaleStateRoot(rootPath)
	if errors.Is(err, fs.ErrNotExist) {
		writeJSON(writer, http.StatusOK, result)
		return
	} else if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	defer root.Close()
	directory, err := root.Open(".")
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	entries, err := directory.ReadDir(-1)
	directory.Close()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		// Only real directories: files are no node's state, and a symlink is
		// not offered for deletion.
		if entry.Type()&fs.ModeType != fs.ModeDir {
			continue
		}
		usedBy := tailscaleStateUsedBy(filepath.Join(rootPath, entry.Name()), uses)
		listed := tailscaleStateEntry{
			Name:   entry.Name(),
			InUse:  len(usedBy) > 0,
			UsedBy: usedBy,
		}
		if gc := c.tailscaleGC; gc != nil {
			key := foldPath(entry.Name())
			if record := gc.records[key]; record != nil {
				listed.Tags = record.Tags
			}
			if expires, runs := gc.expiresIn(key); runs && !listed.InUse {
				listed.ExpiresInSeconds = &expires
			}
		}
		result.Directories = append(result.Directories, listed)
	}
	writeJSON(writer, http.StatusOK, result)
}

// handleTailscaleStateDelete: DELETE /admin/tailscale-state/{name}.
func (c *controller) handleTailscaleStateDelete(writer http.ResponseWriter, request *http.Request) {
	rootPath, err := c.tailscaleStateRoot()
	if err != nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": err.Error()})
		return
	}
	if text := c.tailscaleZoneUnavailable(); text != "" {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": text})
		return
	}
	c.applyAccess.Lock()
	defer c.applyAccess.Unlock()
	if c.closed {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "daemon is shutting down"})
		return
	}
	c.removeTailscaleState(writer, rootPath, request.PathValue("name"))
}

// handleTailscaleStateDeleteByTag: DELETE /admin/tailscale-state?tag=<tag>.
// The daemon finds the node's directory itself (ALGORITHM §4).
func (c *controller) handleTailscaleStateDeleteByTag(writer http.ResponseWriter, request *http.Request) {
	rootPath, err := c.tailscaleStateRoot()
	if err != nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": err.Error()})
		return
	}
	if text := c.tailscaleZoneUnavailable(); text != "" {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": text})
		return
	}
	tag := request.URL.Query().Get("tag")
	if tag == "" {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "neither a name nor a tag"})
		return
	}
	c.applyAccess.Lock()
	defer c.applyAccess.Unlock()
	if c.closed {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "daemon is shutting down"})
		return
	}
	inUse, err := c.tailscaleStateInUse()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	root, err := c.openTailscaleStateZone()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	directories, err := tailscaleStateDirectories(root)
	if root != nil {
		root.Close()
	}
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	key := c.tailscaleStateByTag(tag, directories, inUse)
	if key == "" {
		writeJSON(writer, http.StatusNotFound, map[string]any{"error": "no directory for the tag"})
		return
	}
	c.removeTailscaleState(writer, rootPath, directories[key])
}

// removeTailscaleState removes one directory under the root (G6). Caller
// holds applyAccess.
func (c *controller) removeTailscaleState(writer http.ResponseWriter, rootPath string, name string) {
	target, err := tailscaleStatePath(rootPath, name)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	root, err := openTailscaleStateRoot(rootPath)
	if errors.Is(err, fs.ErrNotExist) {
		writeJSON(writer, http.StatusNotFound, map[string]any{"error": "no such directory"})
		return
	} else if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		writeJSON(writer, http.StatusNotFound, map[string]any{"error": "no such directory"})
		return
	} else if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "a symlink is not removed"})
		return
	}
	if !info.IsDir() {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "not a directory"})
		return
	}
	uses, err := c.tailscaleStateUses()
	if err != nil {
		// An unreadable config must not be treated as "not in use".
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if usedBy := tailscaleStateUsedBy(target, uses); len(usedBy) > 0 {
		writeJSON(writer, http.StatusConflict, map[string]any{
			"error":   "the directory is used by a Tailscale endpoint of the active or last-good config",
			"used_by": usedBy,
		})
		return
	}
	err = root.RemoveAll(name)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if gc := c.tailscaleGC; gc != nil {
		if record, recorded := gc.records[foldPath(name)]; recorded {
			c.removeTaildropFolders(record.Tags, uses)
			delete(gc.records, foldPath(name))
			gc.save()
		}
	}
	writeJSON(writer, http.StatusOK, map[string]any{"removed": true, "name": name})
}

// tailscaleStatePath turns a name into a directory one level under root. The
// name is a single path segment on every platform: no separator of either
// kind, not "." or "..", and on Windows no colon (a volume or a stream).
func tailscaleStatePath(root string, name string) (string, error) {
	switch {
	case name == "", name == ".", name == "..",
		strings.ContainsAny(name, `/\`+"\x00"),
		runtime.GOOS == "windows" && strings.ContainsRune(name, ':'),
		filepath.IsAbs(name), filepath.VolumeName(name) != "":
		return "", E.Extend(errTailscaleStateName, name)
	}
	target := filepath.Join(root, name)
	if filepath.Dir(target) != filepath.Clean(root) {
		return "", E.Extend(errTailscaleStateName, name)
	}
	return target, nil
}

// openTailscaleStateRoot opens rootPath as an os.Root and then checks it: the
// path has no symlink the user could have placed (trustedSymlink), and the
// opened directory is the directory the path names now. A swap of the path
// before the open is caught by the identity, one after it does not matter: the
// os.Root holds the directory, not the path.
func openTailscaleStateRoot(rootPath string) (*os.Root, error) {
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, err
	}
	err = checkTailscaleStateRoot(rootPath, root)
	if err != nil {
		root.Close()
		return nil, err
	}
	return root, nil
}

func checkTailscaleStateRoot(rootPath string, root *os.Root) error {
	for path := filepath.Clean(rootPath); ; {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 && !trustedSymlink(info) {
			return E.New(path, " is a symlink not owned by root; the state root is refused")
		}
		parent := filepath.Dir(path)
		if parent == path {
			break
		}
		path = parent
	}
	opened, err := root.Stat(".")
	if err != nil {
		return err
	}
	named, err := os.Stat(rootPath)
	if err != nil {
		return err
	}
	if !named.IsDir() {
		return E.New(rootPath, " is not a directory")
	}
	if !os.SameFile(opened, named) {
		return E.New(rootPath, " changed while it was opened; the state root is refused")
	}
	return nil
}

// tailscaleStateUses reads the state and Taildrop directories of the
// Tailscale endpoints of the active and the last-good config, as the core
// runs them: after the daemon set the paths (SPEC 176 §5). Must be called
// with applyAccess held.
func (c *controller) tailscaleStateUses() ([]tailscaleStateUse, error) {
	nodes, err := c.tailscaleStateNodes()
	if err != nil {
		return nil, err
	}
	var uses []tailscaleStateUse
	for _, node := range nodes {
		uses = append(uses,
			tailscaleStateUse{path: node.stateDir, tag: node.tag},
			tailscaleStateUse{path: node.taildropDir, tag: node.tag})
	}
	return uses, nil
}

// tailscaleStateNodes are the Tailscale nodes of the active and the last-good
// config after the paths are set. A config that cannot be read is an error:
// it must not be taken for "nothing in use".
func (c *controller) tailscaleStateNodes() ([]tailscaleNode, error) {
	c.stateAccess.Lock()
	active := c.activeContent
	c.stateAccess.Unlock()
	nodes, err := c.tailscaleNodesOf(active)
	if err != nil {
		return nil, E.Cause(err, "read the active config")
	}
	lastGood, loaded, err := c.store.LoadLastGood()
	if err != nil {
		return nil, E.Cause(err, "read last-good for the in-use check")
	}
	if loaded {
		lastGoodNodes, err := c.tailscaleNodesOf(lastGood)
		if err != nil {
			return nil, E.Cause(err, "read the last-good config")
		}
		nodes = append(nodes, lastGoodNodes...)
	}
	return nodes, nil
}

// tailscaleStateUsedBy names the endpoints whose directory is target, lies
// inside it, or contains it.
func tailscaleStateUsedBy(target string, uses []tailscaleStateUse) []string {
	var tags []string
	for _, use := range uses {
		if pathWithin(use.path, target) || pathWithin(target, use.path) {
			if !slices.Contains(tags, use.tag) {
				tags = append(tags, use.tag)
			}
		}
	}
	sort.Strings(tags)
	return tags
}

// pathWithin reports child == parent or child under parent. The default file
// systems of macOS and Windows ignore case, and so does the comparison there:
// a config that spells a directory in another case still uses it.
func pathWithin(child string, parent string) bool {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		child, parent = strings.ToLower(child), strings.ToLower(parent)
	}
	relative, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}
