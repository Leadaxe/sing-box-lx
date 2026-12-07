//go:build with_lxd

package lxd

// Tailscale state directories (SPEC 176): the launcher deletes the state of a
// node it removed, and in daemon mode that directory belongs to the daemon's
// user (root, SYSTEM), so the launcher cannot remove it itself. The daemon
// lists and removes directories under ONE root, <state_dir>/tailscale — the
// root the launcher stamps into the state_directory of a node it targets at a
// daemon. A directory outside it (an explicit state_directory of the user) is
// never reachable through these routes.
//
// A directory in use is refused: one that is, contains or lies inside the
// state or Taildrop directory of a Tailscale endpoint in the active or the
// last-good config (rollback would bring that endpoint back). A config that
// cannot be read refuses the delete instead of green-lighting it.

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
	"github.com/sagernet/sing/common/json"
)

const tailscaleStateRootName = "tailscale"

// errTailscaleStateName marks a request error (400), as opposed to an I/O
// error of the daemon (500).
var errTailscaleStateName = E.New("bad tailscale state directory name")

type tailscaleStateEntry struct {
	Name   string   `json:"name"`
	InUse  bool     `json:"in_use"`
	UsedBy []string `json:"used_by,omitempty"`
}

type tailscaleStateList struct {
	Root        string                `json:"root"`
	Directories []tailscaleStateEntry `json:"directories"`
}

// tailscaleStateUse is one directory a config's Tailscale endpoint uses.
type tailscaleStateUse struct {
	path string
	tag  string
}

func (c *controller) tailscaleStateRoot() (string, error) {
	if c.infoStateDir == "" {
		return "", E.New("the daemon has no state directory")
	}
	return filepath.Join(c.infoStateDir, tailscaleStateRootName), nil
}

// handleTailscaleStateList: GET /admin/tailscale-state. A missing root is an
// empty list: no Tailscale node has started under this daemon yet.
func (c *controller) handleTailscaleStateList(writer http.ResponseWriter, request *http.Request) {
	root, err := c.tailscaleStateRoot()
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
	list := tailscaleStateList{Root: root, Directories: []tailscaleStateEntry{}}
	err = checkTailscaleStateRoot(root)
	if errors.Is(err, fs.ErrNotExist) {
		writeJSON(writer, http.StatusOK, list)
		return
	} else if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	for _, entry := range entries {
		// Only real directories: files are no node's state, and a symlink is
		// not offered for deletion.
		if entry.Type()&fs.ModeType != fs.ModeDir {
			continue
		}
		usedBy := tailscaleStateUsedBy(filepath.Join(root, entry.Name()), uses)
		list.Directories = append(list.Directories, tailscaleStateEntry{
			Name:   entry.Name(),
			InUse:  len(usedBy) > 0,
			UsedBy: usedBy,
		})
	}
	writeJSON(writer, http.StatusOK, list)
}

// handleTailscaleStateDelete: DELETE /admin/tailscale-state/{name}.
func (c *controller) handleTailscaleStateDelete(writer http.ResponseWriter, request *http.Request) {
	root, err := c.tailscaleStateRoot()
	if err != nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": err.Error()})
		return
	}
	c.applyAccess.Lock()
	defer c.applyAccess.Unlock()
	if c.closed {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "daemon is shutting down"})
		return
	}
	target, err := tailscaleStatePath(root, request.PathValue("name"))
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	err = checkTailscaleStateRoot(root)
	if errors.Is(err, fs.ErrNotExist) {
		writeJSON(writer, http.StatusNotFound, map[string]any{"error": "no such directory"})
		return
	} else if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	info, err := os.Lstat(target)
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
	err = os.RemoveAll(target)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"removed": true})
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

// checkTailscaleStateRoot requires the root to be a real directory: through a
// symlinked root a delete would land outside <state_dir>/tailscale.
func checkTailscaleStateRoot(root string) error {
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return E.New(root, " is not a directory")
	}
	return nil
}

// tailscaleStateUses reads the state and Taildrop directories of the
// Tailscale endpoints of the active and the last-good config. Must be called
// with applyAccess held.
func (c *controller) tailscaleStateUses() ([]tailscaleStateUse, error) {
	c.stateAccess.Lock()
	active := c.activeContent
	c.stateAccess.Unlock()
	uses, err := tailscaleStateUsesOf(active, c.infoStateDir)
	if err != nil {
		return nil, E.Cause(err, "read the active config")
	}
	lastGood, loaded, err := c.store.LoadLastGood()
	if err != nil {
		return nil, E.Cause(err, "read last-good for the in-use check")
	}
	if loaded {
		lastGoodUses, err := tailscaleStateUsesOf(lastGood, c.infoStateDir)
		if err != nil {
			return nil, E.Cause(err, "read the last-good config")
		}
		uses = append(uses, lastGoodUses...)
	}
	return uses, nil
}

// tailscaleStateUsesOf resolves the directories the way the endpoint does
// (protocol/tailscale NewEndpoint): the defaults "tailscale" and "Taildrop",
// environment variables expanded, a relative path taken against the working
// directory of the core, which lxd sets to its state directory.
func tailscaleStateUsesOf(content string, stateDir string) ([]tailscaleStateUse, error) {
	if strings.TrimSpace(content) == "" {
		return nil, nil
	}
	var config struct {
		Endpoints []struct {
			Type              string  `json:"type"`
			Tag               string  `json:"tag"`
			StateDirectory    *string `json:"state_directory"`
			TaildropDirectory *string `json:"taildrop_directory"`
		} `json:"endpoints"`
	}
	err := json.NewDecoder(json.NewCommentFilter(strings.NewReader(content))).Decode(&config)
	if err != nil {
		return nil, err
	}
	var uses []tailscaleStateUse
	for _, endpoint := range config.Endpoints {
		if endpoint.Type != "tailscale" {
			continue
		}
		for _, directory := range []struct {
			value    *string
			fallback string
		}{
			{endpoint.StateDirectory, "tailscale"},
			{endpoint.TaildropDirectory, "Taildrop"},
		} {
			path := directory.fallback
			if directory.value != nil && *directory.value != "" {
				path = *directory.value
			}
			path = os.ExpandEnv(path)
			if !filepath.IsAbs(path) {
				path = filepath.Join(stateDir, path)
			}
			uses = append(uses, tailscaleStateUse{path: filepath.Clean(path), tag: endpoint.Tag})
		}
	}
	return uses, nil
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

// pathWithin reports child == parent or child under parent. filepath.Rel
// compares case-insensitively on Windows.
func pathWithin(child string, parent string) bool {
	relative, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}
