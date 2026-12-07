//go:build with_lxd

package lxd

// Tailscale state directories (SPEC 176): the launcher deletes the state of a
// node it removed, and in daemon mode that directory belongs to the daemon's
// user (root, SYSTEM), so the launcher cannot remove it itself. The daemon
// lists and removes directories one level under its roots: <state_dir>/tailscale
// — the root the launcher stamps into the state_directory of a node it targets
// at a daemon — and the roots the operator lists in daemon.json
// (tailscale_state_roots), such as the launcher's own data folder on macOS. A
// request picks one of these roots and never names a root of its own; a
// directory outside them (an explicit state_directory of the user) is never
// reachable through these routes.
//
// A root under a folder the user owns can be swapped for a symlink at any
// moment, so every operation goes through an os.Root opened on the root and
// checked after the open: no component of the path is a symlink the user could
// have placed, and the opened directory is the one the path names. The os.Root
// keeps the removal inside that directory whatever happens to the path.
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

type tailscaleStateRootList struct {
	Root        string                `json:"root"`
	Directories []tailscaleStateEntry `json:"directories"`
	// Error is set when the root exists but cannot be opened safely.
	Error string `json:"error,omitempty"`
}

// tailscaleStateList keeps root and directories of the first root, the shape
// of v1.14.7-lx.50, and lists every root in roots.
type tailscaleStateList struct {
	Root        string                   `json:"root"`
	Directories []tailscaleStateEntry    `json:"directories"`
	Roots       []tailscaleStateRootList `json:"roots"`
}

// tailscaleStateUse is one directory a config's Tailscale endpoint uses.
type tailscaleStateUse struct {
	path string
	tag  string
}

// tailscaleStateRoots is <state_dir>/tailscale first, then the roots of
// daemon.json.
func (c *controller) tailscaleStateRoots() ([]string, error) {
	if c.infoStateDir == "" {
		return nil, E.New("the daemon has no state directory")
	}
	roots := []string{filepath.Join(c.infoStateDir, tailscaleStateRootName)}
	for _, root := range c.extraTailscaleStateRoots {
		if !slices.Contains(roots, root) {
			roots = append(roots, root)
		}
	}
	return roots, nil
}

// cleanTailscaleStateRoots takes the tailscale_state_roots of daemon.json: an
// absolute path, cleaned; anything else is reported and dropped.
func cleanTailscaleStateRoots(paths []string, warn func(args ...any)) []string {
	var roots []string
	for _, path := range paths {
		if path == "" || !filepath.IsAbs(path) {
			warn("lxd: daemon.json tailscale_state_roots: not an absolute path, ignored: ", path)
			continue
		}
		path = filepath.Clean(path)
		if filepath.Dir(path) == path {
			warn("lxd: daemon.json tailscale_state_roots: a filesystem root is not a state root, ignored: ", path)
			continue
		}
		if !slices.Contains(roots, path) {
			roots = append(roots, path)
		}
	}
	return roots
}

// handleTailscaleStateList: GET /admin/tailscale-state. A missing root is an
// empty list: no Tailscale node has started under it yet.
func (c *controller) handleTailscaleStateList(writer http.ResponseWriter, request *http.Request) {
	roots, err := c.tailscaleStateRoots()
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
	list := tailscaleStateList{Roots: make([]tailscaleStateRootList, 0, len(roots))}
	for _, root := range roots {
		list.Roots = append(list.Roots, listTailscaleStateRoot(root, uses))
	}
	list.Root, list.Directories = list.Roots[0].Root, list.Roots[0].Directories
	writeJSON(writer, http.StatusOK, list)
}

func listTailscaleStateRoot(rootPath string, uses []tailscaleStateUse) tailscaleStateRootList {
	result := tailscaleStateRootList{Root: rootPath, Directories: []tailscaleStateEntry{}}
	root, err := openTailscaleStateRoot(rootPath)
	if errors.Is(err, fs.ErrNotExist) {
		return result
	} else if err != nil {
		result.Error = err.Error()
		return result
	}
	defer root.Close()
	directory, err := root.Open(".")
	if err != nil {
		result.Error = err.Error()
		return result
	}
	entries, err := directory.ReadDir(-1)
	directory.Close()
	if err != nil {
		result.Error = err.Error()
		return result
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		// Only real directories: files are no node's state, and a symlink is
		// not offered for deletion.
		if entry.Type()&fs.ModeType != fs.ModeDir {
			continue
		}
		usedBy := tailscaleStateUsedBy(filepath.Join(rootPath, entry.Name()), uses)
		result.Directories = append(result.Directories, tailscaleStateEntry{
			Name:   entry.Name(),
			InUse:  len(usedBy) > 0,
			UsedBy: usedBy,
		})
	}
	return result
}

// handleTailscaleStateDelete: DELETE /admin/tailscale-state/{name}[?root=<root>].
// root is one of the roots GET lists, exactly as it lists it; absent = the
// first root.
func (c *controller) handleTailscaleStateDelete(writer http.ResponseWriter, request *http.Request) {
	roots, err := c.tailscaleStateRoots()
	if err != nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": err.Error()})
		return
	}
	rootPath := roots[0]
	if requested := request.URL.Query().Get("root"); requested != "" {
		if !slices.Contains(roots, requested) {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "not a Tailscale state root of this daemon: " + requested})
			return
		}
		rootPath = requested
	}
	c.applyAccess.Lock()
	defer c.applyAccess.Unlock()
	if c.closed {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "daemon is shutting down"})
		return
	}
	name := request.PathValue("name")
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
