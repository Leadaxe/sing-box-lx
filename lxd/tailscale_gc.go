//go:build with_lxd

package lxd

// Collection of unused Tailscale state directories (SPEC 176 §6, rules in
// ALGORITHM.md). A directory under <state_dir>/tailscale that no node of the
// active or last-good config uses is removed after the retention term, which
// runs on the daemon's own clock: the seconds it has been running, kept in
// tailscale_gc.json. A router without a clock shows any date after a reboot;
// nothing here reads the time of day.
//
// Every method runs under applyAccess: the pass, touch, delete and apply never
// overlap.

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
)

const (
	tailscaleGCFile                    = "tailscale_gc.json"
	defaultTailscaleStateRetentionDays = 7
	tailscaleGCInterval                = time.Hour
	tailscaleTouchBodyLimit            = 64 << 10
)

type tailscaleGCRecord struct {
	// Tags are the tags under which the directory was a node's state
	// directory in an applied config.
	Tags []string `json:"tags,omitempty"`
	// IdleSince is the counter value from which the directory is not in use;
	// absent = in use or not evaluated yet.
	IdleSince *int64 `json:"idle_since,omitempty"`
}

type tailscaleGCState struct {
	// T is the daemon's running seconds over its whole life.
	T           int64                         `json:"t"`
	Directories map[string]*tailscaleGCRecord `json:"directories"`
	// Inboxes are the received Taildrop files: the inbox's path under
	// taildrop_dir → file name → T of the pass that first saw the file
	// (ALGORITHM §4а).
	Inboxes map[string]map[string]int64 `json:"taildrop_inboxes,omitempty"`
}

type tailscaleGC struct {
	store     *store
	retention int64
	// taildropRetention is the term of a received Taildrop file, seconds.
	taildropRetention int64
	// base is T as loaded; elapsed is the monotonic time since the load.
	base    int64
	elapsed func() time.Duration
	// records are keyed by foldPath(name): one directory, however a config
	// spells its case on macOS and Windows.
	records map[string]*tailscaleGCRecord
	// inboxes are keyed by foldPath of the inbox's path under taildrop_dir.
	inboxes map[string]map[string]int64
}

// tailscaleStateRetention turns daemon.json's tailscale_state_retention_days
// into seconds: 0 = 7 days.
func tailscaleStateRetention(days int) int64 {
	if days <= 0 {
		days = defaultTailscaleStateRetentionDays
	}
	return int64(days) * 24 * 60 * 60
}

// newTailscaleGC loads the records. A file that cannot be read or decoded
// starts the records afresh with T = 0 (G9): every directory then gets the
// full term again. elapsed nil = the monotonic clock of the process.
func newTailscaleGC(stateStore *store, retentionDays int, taildropRetentionDays int, elapsed func() time.Duration) *tailscaleGC {
	if elapsed == nil {
		start := time.Now()
		elapsed = func() time.Duration { return time.Since(start) }
	}
	gc := &tailscaleGC{
		store:     stateStore,
		retention: tailscaleStateRetention(retentionDays),
		// The same rule: 0 = 7 days.
		taildropRetention: tailscaleStateRetention(taildropRetentionDays),
		elapsed:           elapsed,
		records:           map[string]*tailscaleGCRecord{},
		inboxes:           map[string]map[string]int64{},
	}
	content, found, err := readOptional(gc.path())
	if err == nil && found {
		var state tailscaleGCState
		err = json.Unmarshal([]byte(content), &state)
		if err == nil && state.T < 0 {
			err = E.New("negative counter")
		}
		if err == nil {
			gc.base = state.T
			for name, record := range state.Directories {
				if record != nil {
					gc.records[foldPath(name)] = record
				}
			}
			for name, files := range state.Inboxes {
				if len(files) > 0 {
					gc.inboxes[foldPath(name)] = files
				}
			}
		}
	}
	if err != nil {
		log.Warn(E.Cause(err, "lxd: ", tailscaleGCFile, " unreadable, Tailscale state collection starts afresh"))
	}
	return gc
}

func (gc *tailscaleGC) path() string {
	return filepath.Join(gc.store.dir, tailscaleGCFile)
}

// now is T: the running seconds of the daemon.
func (gc *tailscaleGC) now() int64 {
	return gc.base + int64(gc.elapsed()/time.Second)
}

// save writes the records and the counter. A failure is logged: collection
// must never stop the daemon.
func (gc *tailscaleGC) save() {
	encoded, err := json.MarshalIndent(tailscaleGCState{T: gc.now(), Directories: gc.records, Inboxes: gc.inboxes}, "", "  ")
	if err == nil {
		err = gc.store.writeAtomic(gc.path(), append(encoded, '\n'))
	}
	if err != nil {
		log.Warn(E.Cause(err, "lxd: write ", tailscaleGCFile))
	}
}

func (gc *tailscaleGC) record(key string) *tailscaleGCRecord {
	record := gc.records[key]
	if record == nil {
		record = &tailscaleGCRecord{}
		gc.records[key] = record
	}
	return record
}

// noteConfigs is G1: the nodes of the active and last-good config mark their
// directories in use under their tags; a recorded directory no node uses any
// more starts its term now. Reports whether a record changed.
func (gc *tailscaleGC) noteConfigs(inUse map[string][]string) bool {
	changed := false
	for key, tags := range inUse {
		record := gc.record(key)
		for _, tag := range tags {
			if !slices.Contains(record.Tags, tag) {
				record.Tags = append(record.Tags, tag)
				sort.Strings(record.Tags)
				changed = true
			}
		}
		if record.IdleSince != nil {
			record.IdleSince = nil
			changed = true
		}
	}
	now := gc.now()
	for key, record := range gc.records {
		if _, used := inUse[key]; !used && record.IdleSince == nil {
			record.IdleSince = &now
			changed = true
		}
	}
	return changed
}

// expiresIn is the running time left before a pass removes the directory;
// ok=false for a directory whose term does not run.
func (gc *tailscaleGC) expiresIn(key string) (int64, bool) {
	record := gc.records[key]
	if record == nil || record.IdleSince == nil {
		return 0, false
	}
	return max(0, gc.retention-(gc.now()-*record.IdleSince)), true
}

// tailscaleStateInUse maps the folded directory name of every node of the
// active and last-good config to its tags.
func (c *controller) tailscaleStateInUse() (map[string][]string, error) {
	nodes, err := c.tailscaleStateNodes()
	if err != nil {
		return nil, err
	}
	inUse := make(map[string][]string, len(nodes))
	for _, node := range nodes {
		if node.name == "" {
			// A state directory outside the zone: not the collection's.
			continue
		}
		key := foldPath(node.name)
		if !slices.Contains(inUse[key], node.tag) {
			inUse[key] = append(inUse[key], node.tag)
			sort.Strings(inUse[key])
		}
	}
	return inUse, nil
}

// tailscaleGCApplied is G1 after a config was applied (apply, rollback, start,
// boot). Caller holds applyAccess.
func (c *controller) tailscaleGCApplied() {
	if c.tailscaleGC == nil {
		return
	}
	inUse, err := c.tailscaleStateInUse()
	if err != nil {
		log.Warn(E.Cause(err, "lxd: Tailscale state records not updated"))
		return
	}
	if c.tailscaleGC.noteConfigs(inUse) {
		c.tailscaleGC.save()
	}
}

// tailscaleGCSave persists the counter at a clean stop. Caller holds
// applyAccess.
func (c *controller) tailscaleGCSave() {
	if c.tailscaleGC != nil {
		c.tailscaleGC.save()
	}
}

// tailscaleStateDirectories lists the directories directly under the root:
// folded name → name on disk. Files and symlinks are no node's directory. A
// missing root is an empty list.
func tailscaleStateDirectories(root *os.Root) (map[string]string, error) {
	directories := map[string]string{}
	if root == nil {
		return directories, nil
	}
	directory, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	entries, err := directory.ReadDir(-1)
	directory.Close()
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Type()&fs.ModeType == fs.ModeDir {
			directories[foldPath(entry.Name())] = entry.Name()
		}
	}
	return directories, nil
}

// openTailscaleStateZone opens the root; nil root and nil error when it does
// not exist.
func (c *controller) openTailscaleStateZone() (*os.Root, error) {
	rootPath, err := c.tailscaleStateRoot()
	if err != nil {
		return nil, err
	}
	root, err := openTailscaleStateRoot(rootPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return root, err
}

// tailscaleGCPass is one collection pass (G1, G2, G3, G7, G8). Caller holds
// applyAccess.
func (c *controller) tailscaleGCPass() {
	gc := c.tailscaleGC
	if gc == nil || c.infoTailscaleDir == "" {
		return
	}
	// The counter is saved whatever the pass does (I4).
	defer gc.save()
	// A zone that is not trusted: records and terms go on, nothing is
	// deleted until it is fixed (SPEC 183 §4.3).
	zoneOff := c.tailscaleZoneUnavailable() != ""
	inUse, err := c.tailscaleStateInUse()
	if err != nil {
		// G8: an unreadable config is not "nothing in use".
		log.Warn(E.Cause(err, "lxd: Tailscale state collection skipped"))
		return
	}
	// A node whose path the config sets is not keyed by name: one at the zone
	// itself or deeper keeps busy every directory it overlaps (SPEC 180 §6).
	uses, err := c.tailscaleStateUses()
	if err != nil {
		log.Warn(E.Cause(err, "lxd: Tailscale state collection skipped"))
		return
	}
	root, err := c.openTailscaleStateZone()
	if err != nil {
		log.Warn(E.Cause(err, "lxd: Tailscale state collection skipped"))
		return
	}
	if root != nil {
		defer root.Close()
	}
	directories, err := tailscaleStateDirectories(root)
	if err != nil {
		log.Warn(E.Cause(err, "lxd: Tailscale state collection skipped"))
		return
	}
	gc.noteConfigs(inUse)
	now := gc.now()
	keys := make([]string, 0, len(directories))
	for key := range directories {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, used := inUse[key]; used {
			continue
		}
		if len(tailscaleStateUsedBy(filepath.Join(c.infoTailscaleDir, directories[key]), uses)) > 0 {
			continue
		}
		record := gc.records[key]
		switch {
		case record == nil:
			// G2: first seen; its term starts now, never removed in this pass.
			gc.records[key] = &tailscaleGCRecord{IdleSince: &now}
		case record.IdleSince == nil:
			record.IdleSince = &now
		case now-*record.IdleSince >= gc.retention && !c.tailscaleGCOff && !zoneOff:
			// G3; tailscale.state_gc: false or a zone that is not trusted
			// deletes nothing here.
			name := directories[key]
			if err = root.RemoveAll(name); err != nil {
				log.Warn(E.Cause(err, "lxd: remove unused Tailscale state ", name))
				continue
			}
			log.Info("lxd: removed unused Tailscale state ", name, " (tags: ", strings.Join(record.Tags, ", "), ")")
			c.removeTaildropFolders(record.Tags, uses)
			delete(gc.records, key)
		}
	}
	for key := range gc.records {
		_, exists := directories[key]
		_, used := inUse[key]
		if !exists && !used {
			// G7.
			delete(gc.records, key)
		}
	}
	// F1–F5: the inboxes of the nodes, after the directory rules.
	c.tailscaleTaildropPass()
}

// removeTaildropFolders deletes <taildrop_dir>/<name from the tag> of every
// tag of a removed state directory (176 ALGORITHM G3, G6), unless a node of
// the active or last-good config uses the folder.
func (c *controller) removeTaildropFolders(tags []string, uses []tailscaleStateUse) {
	// SPEC 181 §5.2: root does not act in a Taildrop folder that failed
	// its checks.
	if c.infoTaildropDir == "" || c.taildrop.off != "" || len(tags) == 0 {
		return
	}
	root, err := openTailscaleStateRoot(c.infoTaildropDir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Warn(E.Cause(err, "lxd: Taildrop folders not removed"))
		}
		return
	}
	defer root.Close()
	for _, tag := range tags {
		name := tailscaleNodeName(tag)
		if len(tailscaleStateUsedBy(filepath.Join(c.infoTaildropDir, name), uses)) > 0 {
			continue
		}
		info, err := root.Lstat(name)
		if err != nil || !info.IsDir() {
			continue
		}
		if err = root.RemoveAll(name); err != nil {
			log.Warn(E.Cause(err, "lxd: remove the Taildrop folder ", name))
			continue
		}
		log.Info("lxd: removed the Taildrop folder ", name, " of ", tag)
	}
}

// runTailscaleGC runs a pass on every tick until ctx ends or the daemon
// closes.
func (c *controller) runTailscaleGC(ctx context.Context, tick <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
		if !c.tailscaleGCTick() {
			return
		}
	}
}

// tailscaleGCTick runs one pass under applyAccess; false once the daemon is
// closed.
func (c *controller) tailscaleGCTick() bool {
	c.applyAccess.Lock()
	defer c.applyAccess.Unlock()
	if c.closed {
		return false
	}
	c.tailscaleGCPass()
	return true
}

// tailscaleStateByTag finds the directory of a node by its tag (ALGORITHM
// §4): the recorded directory that has the tag — the one in use, else the
// one idle since the latest — and without a record the directory named from
// the tag. Returns the folded key; "" when nothing exists.
func (c *controller) tailscaleStateByTag(tag string, directories map[string]string, inUse map[string][]string) string {
	best, bestIdle := "", int64(-1)
	if gc := c.tailscaleGC; gc != nil {
		keys := make([]string, 0, len(gc.records))
		for key := range gc.records {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			record := gc.records[key]
			if _, exists := directories[key]; !exists || !slices.Contains(record.Tags, tag) {
				continue
			}
			if _, used := inUse[key]; used {
				return key
			}
			idle := int64(-1)
			if record.IdleSince != nil {
				idle = *record.IdleSince
			}
			if best == "" || idle > bestIdle {
				best, bestIdle = key, idle
			}
		}
	}
	if best != "" {
		return best
	}
	if key := foldPath(tailscaleNodeName(tag)); directories[key] != "" {
		return key
	}
	return ""
}

type tailscaleTouchRequest struct {
	Tags []string `json:"tags"`
}

type tailscaleTouchResponse struct {
	Touched map[string]string `json:"touched"`
	Missing []string          `json:"missing"`
}

// handleTailscaleStateTouch: POST /admin/tailscale-state/touch. The client
// names nodes it keeps although they are not in the config; their terms start
// again (G4). A tag without a directory is reported, not an error (G5).
func (c *controller) handleTailscaleStateTouch(writer http.ResponseWriter, request *http.Request) {
	var body tailscaleTouchRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, tailscaleTouchBodyLimit)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "body: " + err.Error()})
		return
	}
	if _, err := c.tailscaleStateRoot(); err != nil || c.tailscaleGC == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "the daemon has no state directory"})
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
	if root != nil {
		defer root.Close()
	}
	directories, err := tailscaleStateDirectories(root)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	response := tailscaleTouchResponse{Touched: map[string]string{}, Missing: []string{}}
	gc := c.tailscaleGC
	now := gc.now()
	changed := false
	for _, tag := range body.Tags {
		key := c.tailscaleStateByTag(tag, directories, inUse)
		if key == "" {
			if !slices.Contains(response.Missing, tag) {
				response.Missing = append(response.Missing, tag)
			}
			continue
		}
		response.Touched[tag] = directories[key]
		if _, used := inUse[key]; used {
			continue
		}
		record := gc.record(key)
		if !slices.Contains(record.Tags, tag) {
			record.Tags = append(record.Tags, tag)
			sort.Strings(record.Tags)
		}
		record.IdleSince = &now
		changed = true
	}
	if changed {
		gc.save()
	}
	writeJSON(writer, http.StatusOK, response)
}
