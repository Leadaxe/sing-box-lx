//go:build with_lxd

package lxd

// The daemon sets the Tailscale paths (SPEC 176 §3, SPEC 180 §6): a node
// without a state directory gets one directly under the zone (tailscale.dir),
// a node without a Taildrop directory gets <taildrop_dir>/<name from the
// tag>. A path the config sets is the user's and is kept, with a warning when
// it lies outside the zone. The paths are set in the copy of the config the
// core gets, never in the stored text: active_sha256, last-good and the
// config download stay the client's bytes, and the launcher compares
// active_sha256 with its own config.
//
// Only the two keys of a Tailscale endpoint are edited, in place, in the
// original text: the rest of the config (comments, unknown fields, empty
// lists) is not decoded into option structs and reaches the core as it was.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
)

// tailscaleNodeNameMax caps the part of a directory name taken from the tag.
const tailscaleNodeNameMax = 40

// tailscaleNode is one Tailscale endpoint of a config as the core runs it.
type tailscaleNode struct {
	tag string
	// name is the state directory's segment under the zone; empty for a
	// state directory the config sets outside the zone, which the
	// collection does not see.
	name string
	// stateDir and taildropDir are absolute.
	stateDir    string
	taildropDir string
}

// tailscaleStateConflict: two endpoints of one config resolve to the same
// state or Taildrop directory. A verdict on the config (422), not an I/O
// error.
type tailscaleStateConflict struct {
	first, second, directory string
	// kind names the directory: "state" or "Taildrop".
	kind string
}

func (e *tailscaleStateConflict) Error() string {
	return "tailscale endpoints " + e.first + " and " + e.second + " share the " + e.kind + " directory " + e.directory
}

// taildropDirectoryRejected: a connection's taildrop_directory is or holds
// one of the daemon's directories, or lies inside one (SPEC 181 §4.3). A
// verdict on the config (422).
type taildropDirectoryRejected struct {
	text string
}

func (e *taildropDirectoryRejected) Error() string {
	return e.text
}

// tailscalePaths are the directories the path rules work with, absolute.
type tailscalePaths struct {
	// zone is tailscale.dir; taildrop is tailscale.taildrop_dir.
	zone     string
	taildrop string
	// workDir is the directory a relative path of the config resolves
	// against: the process's working directory, core.dir.
	workDir string
	// The daemon's other directories, for the 422 of a connection's
	// taildrop_directory (SPEC 181 §4.3); empty ones are skipped.
	stateDir, coreDir, resourcesDir, executableDir string
	// taildropOff: tailscale.taildrop_dir cannot be used, Taildrop is off
	// on the nodes without their own taildrop_directory; allOff:
	// taildrop_owner cannot be used, Taildrop is off on every node. The
	// texts are the start's; "" = on (SPEC 181 §2, §4.2).
	taildropOff string
	allOff      string
	// checkFolder checks a connection's taildrop_directory on the disk
	// (§4.2) and returns the node's WARN, "" when the folder may be used.
	// nil = no check: the listings, the collection and the busyness
	// checks read the paths only.
	checkFolder func(tag string, path string) string
}

// tailscaleNodeName is the directory name the daemon gives a node (SPEC 176
// §3.3): the tag's characters from A-Z a-z 0-9 . _ -, leading dots dropped,
// at most 40 of them, then "-" and the first 8 hex digits of the SHA-256 of
// the original tag. Nothing left of the tag: the hash alone. The rule is part
// of the contract: changing it would make every node log in again.
func tailscaleNodeName(tag string) string {
	var clean strings.Builder
	for _, char := range []byte(tag) {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9',
			char == '_', char == '-':
			clean.WriteByte(char)
		case char == '.':
			if clean.Len() > 0 {
				clean.WriteByte(char)
			}
		}
		if clean.Len() == tailscaleNodeNameMax {
			break
		}
	}
	sum := sha256.Sum256([]byte(tag))
	hash := hex.EncodeToString(sum[:4])
	if clean.Len() == 0 {
		return hash
	}
	return clean.String() + "-" + hash
}

// tailscaleCoreConfig returns the text the core gets for content, the
// Tailscale nodes in it and the warnings about the paths kept outside the
// zone, one per endpoint and key (SPEC 180 §6). A config with nothing to
// change is returned as the same string. An empty zone (no directory known)
// changes nothing.
func tailscaleCoreConfig(content string, paths tailscalePaths) (string, []tailscaleNode, []string, error) {
	if paths.zone == "" || strings.TrimSpace(content) == "" {
		return content, nil, nil, nil
	}
	if paths.workDir == "" {
		paths.workDir = paths.zone
	}
	blanked, err := blankJSONComments([]byte(content))
	if err != nil {
		return "", nil, nil, err
	}
	endpoints, err := findTailscaleEndpoints(blanked)
	if err != nil {
		return "", nil, nil, err
	}
	var (
		nodes    []tailscaleNode
		edits    []textEdit
		warnings []string
	)
	for _, endpoint := range endpoints {
		node := tailscaleNode{tag: endpoint.tag}
		stateDirectory := expandConfigPath(endpoint.stateDirectory.value, paths.workDir)
		switch {
		case stateDirectory == "":
			node.name = tailscaleNodeName(endpoint.tag)
			node.stateDir = filepath.Join(paths.zone, node.name)
			edits = append(edits, endpoint.stateDirectory.set("state_directory", node.stateDir, endpoint.start))
		case sameDirectory(filepath.Dir(stateDirectory), paths.zone) && validStateSegment(filepath.Base(stateDirectory)):
			node.name, node.stateDir = filepath.Base(stateDirectory), stateDirectory
		default:
			node.stateDir = stateDirectory
			warnings = append(warnings, "lxd: tailscale \""+endpoint.tag+"\": state_directory "+stateDirectory+" is outside "+paths.zone+"; kept as set")
		}
		taildropDirectory := expandConfigPath(endpoint.taildropDirectory.value, paths.workDir)
		turnOff := func(warning string) {
			edits = append(edits, endpoint.disableTaildrop.setTrue(endpoint.start))
			warnings = append(warnings, warning)
		}
		switch {
		case endpoint.disableTaildrop.on:
			// lx: SPEC 181 §4.2 — Taildrop off by the user: the folder
			// is not resolved, checked or compared, and no WARN.
		case paths.allOff != "":
			turnOff("lxd: tailscale \"" + endpoint.tag + "\": Taildrop is off (no receiving, no sending): tailscale.taildrop_owner cannot be used, see the start of the daemon")
		case taildropDirectory == "" && paths.taildropOff != "":
			turnOff("lxd: tailscale \"" + endpoint.tag + "\": Taildrop is off (no receiving, no sending): " + taildropDirKey + " " + paths.taildrop + " cannot be used, see the start of the daemon")
		case taildropDirectory == "":
			node.taildropDir = filepath.Join(paths.taildrop, tailscaleNodeName(endpoint.tag))
			edits = append(edits, endpoint.taildropDirectory.set("taildrop_directory", node.taildropDir, endpoint.start))
		default:
			if rejected := rejectTaildropDirectory(endpoint.tag, taildropDirectory, node.stateDir, paths); rejected != nil {
				return "", nil, nil, rejected
			}
			inTaildrop := paths.taildrop != "" && pathWithin(taildropDirectory, paths.taildrop) && !sameDirectory(taildropDirectory, paths.taildrop)
			inNode := pathWithin(taildropDirectory, node.stateDir) && !sameDirectory(taildropDirectory, node.stateDir)
			if !inTaildrop && !inNode {
				warnings = append(warnings, "lxd: tailscale \""+endpoint.tag+"\": taildrop_directory "+taildropDirectory+" is outside "+paths.taildrop+" and "+node.stateDir+"; kept as set")
			}
			if paths.checkFolder != nil {
				if warning := paths.checkFolder(endpoint.tag, taildropDirectory); warning != "" {
					turnOff(warning)
					break
				}
			}
			node.taildropDir = taildropDirectory
		}
		for _, other := range nodes {
			if sameDirectory(other.stateDir, node.stateDir) {
				return "", nil, nil, &tailscaleStateConflict{first: other.tag, second: node.tag, directory: node.stateDir, kind: "state"}
			}
			if node.taildropDir != "" && sameDirectory(other.taildropDir, node.taildropDir) {
				return "", nil, nil, &tailscaleStateConflict{first: other.tag, second: node.tag, directory: node.taildropDir, kind: "Taildrop"}
			}
		}
		nodes = append(nodes, node)
	}
	if len(edits) == 0 {
		return content, nodes, warnings, nil
	}
	return applyTextEdits(content, edits), nodes, warnings, nil
}

// tailscalePaths are the controller's directories for the path rules.
func (c *controller) tailscalePaths() tailscalePaths {
	paths := tailscalePaths{
		zone: c.infoTailscaleDir, taildrop: c.infoTaildropDir, workDir: c.workDir,
		stateDir: c.infoStateDir, coreDir: c.infoCoreDir, resourcesDir: c.infoResourcesDir,
		taildropOff: c.taildrop.off, allOff: c.taildrop.allOff(),
	}
	if c.executable != nil && c.executable.path != "" {
		paths.executableDir = filepath.Dir(c.executable.path)
	}
	return paths
}

// rejectTaildropDirectory is the 422 of SPEC 181 §4.3 for a connection's
// taildrop_directory, nil when the path may be used. Paths are compared
// with links resolved.
func rejectTaildropDirectory(tag string, path string, nodeState string, paths tailscalePaths) error {
	resolved := resolveLinks(path)
	prefix := "tailscale \"" + tag + "\": taildrop_directory " + path
	type named struct{ key, path string }
	contain := []named{{"the state directory of the node", nodeState}}
	if paths.stateDir != "" {
		contain = append(contain, named{"the state directory", paths.stateDir}, named{"<state_dir>/hooks", filepath.Join(paths.stateDir, "hooks")})
	}
	contain = append(contain, named{"core.dir", paths.coreDir}, named{"resources.dir", paths.resourcesDir},
		named{"tailscale.dir", paths.zone}, named{"the directory of sing-box", paths.executableDir})
	for _, other := range contain {
		if other.path != "" && pathWithin(resolveLinks(other.path), resolved) {
			return &taildropDirectoryRejected{text: prefix + " must not contain " + other.key + " " + other.path}
		}
	}
	var inside []named
	if paths.stateDir != "" {
		inside = append(inside, named{"<state_dir>/hooks", filepath.Join(paths.stateDir, "hooks")})
	}
	inside = append(inside, named{"resources.dir", paths.resourcesDir}, named{"core.dir", paths.coreDir})
	for _, other := range inside {
		if other.path != "" && pathWithin(resolved, resolveLinks(other.path)) {
			return &taildropDirectoryRejected{text: prefix + " must not lie inside " + other.key + " " + other.path}
		}
	}
	if paths.zone != "" && pathWithin(resolved, resolveLinks(paths.zone)) && !pathWithin(resolved, resolveLinks(nodeState)) {
		return &taildropDirectoryRejected{text: prefix + " must not lie inside tailscale.dir " + paths.zone}
	}
	return nil
}

// tailscaleNodesOf is the nodes of content, without the warnings: the
// busyness checks, the collection and the listing do not repeat them.
func (c *controller) tailscaleNodesOf(content string) ([]tailscaleNode, error) {
	_, nodes, _, err := tailscaleCoreConfig(content, c.tailscalePaths())
	return nodes, err
}

// expandConfigPath resolves a directory the way the Tailscale endpoint does
// (protocol/tailscale NewEndpoint): environment variables expanded, a
// relative path made absolute. Empty stays empty.
func expandConfigPath(value string, workDir string) string {
	if value == "" {
		return ""
	}
	path := os.ExpandEnv(value)
	if path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(workDir, path)
	}
	return filepath.Clean(path)
}

// validStateSegment: a name the routes accept (tailscaleStatePath).
func validStateSegment(name string) bool {
	_, err := tailscaleStatePath(string(filepath.Separator), name)
	return err == nil
}

// sameDirectory compares two clean paths; without case on macOS and Windows,
// whose default file systems ignore it.
func sameDirectory(a string, b string) bool {
	return foldPath(filepath.Clean(a)) == foldPath(filepath.Clean(b))
}

func foldPath(path string) string {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

// configKey is one key of an endpoint object: where its value lies in the
// text, if present, and the string it holds ("" for absent, null or empty).
type configKey struct {
	present    bool
	start, end int
	value      string
	// on is a boolean key's value.
	on bool
}

// set replaces the value, or inserts the key right after the object's "{".
func (k configKey) set(key string, value string, objectStart int) textEdit {
	encoded := encodeJSONString(value)
	if k.present {
		return textEdit{start: k.start, end: k.end, text: encoded}
	}
	return textEdit{start: objectStart + 1, end: objectStart + 1, text: encodeJSONString(key) + ": " + encoded + ","}
}

// setTrue sets a boolean key to true, or inserts it right after the
// object's "{".
func (k configKey) setTrue(objectStart int) textEdit {
	if k.present {
		return textEdit{start: k.start, end: k.end, text: "true"}
	}
	return textEdit{start: objectStart + 1, end: objectStart + 1, text: "\"disable_taildrop\": true,"}
}

type tailscaleEndpointText struct {
	start             int
	tag               string
	stateDirectory    configKey
	taildropDirectory configKey
	// disableTaildrop is disable_taildrop (SPEC 149); on = true.
	disableTaildrop configKey
}

// findTailscaleEndpoints walks the top-level "endpoints" list of a config
// whose comments are blanked and returns its Tailscale endpoints with byte
// offsets into the same text.
func findTailscaleEndpoints(content []byte) ([]tailscaleEndpointText, error) {
	decoder := json.NewDecoder(bytes.NewReader(content))
	if err := expectDelim(decoder, '{'); err != nil {
		return nil, err
	}
	var endpoints []tailscaleEndpointText
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		// The core matches keys as encoding/json does: exactly, else
		// without case, and the last occurrence wins.
		if name, _ := key.(string); !strings.EqualFold(name, "endpoints") {
			var skip json.RawMessage
			if err = decoder.Decode(&skip); err != nil {
				return nil, err
			}
			continue
		}
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		endpoints = nil
		if token == nil {
			continue
		}
		if token != json.Delim('[') {
			return nil, E.New("endpoints: expected a list")
		}
		for decoder.More() {
			var raw json.RawMessage
			if err = decoder.Decode(&raw); err != nil {
				return nil, err
			}
			start := int(decoder.InputOffset()) - len(raw)
			endpoint, isTailscale, err := parseTailscaleEndpoint(raw, start)
			if err != nil {
				return nil, err
			}
			if isTailscale {
				endpoints = append(endpoints, endpoint)
			}
		}
		if err = expectDelim(decoder, ']'); err != nil {
			return nil, err
		}
	}
	return endpoints, expectDelim(decoder, '}')
}

// parseTailscaleEndpoint reads one endpoint object starting at offset start
// of the config. An endpoint whose type, tag or directories are not strings
// is not a Tailscale endpoint the daemon can place: the core rejects it.
func parseTailscaleEndpoint(raw []byte, start int) (tailscaleEndpointText, bool, error) {
	endpoint := tailscaleEndpointText{start: start}
	if len(raw) == 0 || raw[0] != '{' {
		return endpoint, false, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if err := expectDelim(decoder, '{'); err != nil {
		return endpoint, false, err
	}
	var endpointType string
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return endpoint, false, err
		}
		var value json.RawMessage
		if err = decoder.Decode(&value); err != nil {
			return endpoint, false, err
		}
		end := int(decoder.InputOffset())
		key, _ := keyToken.(string)
		var target *configKey
		switch {
		case strings.EqualFold(key, "type"):
			if json.Unmarshal(value, &endpointType) != nil {
				return endpoint, false, nil
			}
			continue
		case strings.EqualFold(key, "tag"):
			if json.Unmarshal(value, &endpoint.tag) != nil {
				return endpoint, false, nil
			}
			continue
		case strings.EqualFold(key, "state_directory"):
			target = &endpoint.stateDirectory
		case strings.EqualFold(key, "taildrop_directory"):
			target = &endpoint.taildropDirectory
		case strings.EqualFold(key, "disable_taildrop"):
			var flag *bool
			if json.Unmarshal(value, &flag) != nil {
				return endpoint, false, nil
			}
			endpoint.disableTaildrop = configKey{present: true, start: start + end - len(value), end: start + end, on: flag != nil && *flag}
			continue
		default:
			continue
		}
		var text *string
		if json.Unmarshal(value, &text) != nil {
			return endpoint, false, nil
		}
		*target = configKey{present: true, start: start + end - len(value), end: start + end}
		if text != nil {
			target.value = *text
		}
	}
	return endpoint, endpointType == "tailscale", nil
}

func expectDelim(decoder *json.Decoder, delim json.Delim) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != delim {
		return E.New("config: expected ", delim.String())
	}
	return nil
}

func encodeJSONString(value string) string {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	return strings.TrimSuffix(buffer.String(), "\n")
}

type textEdit struct {
	start, end int
	text       string
}

func applyTextEdits(content string, edits []textEdit) string {
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	result := content
	for _, edit := range edits {
		result = result[:edit.start] + edit.text + result[edit.end:]
	}
	return result
}

// blankJSONComments replaces the comments the core accepts in a config (#,
// // and /* */) with spaces, keeping line breaks, so every offset into the
// result is an offset into content. It follows the core's own stripping
// (sing/common/json contextjson stripJSONComments): strings are skipped with
// their escapes, and an unterminated block comment is a syntax error.
func blankJSONComments(content []byte) ([]byte, error) {
	result := bytes.Clone(content)
	blank := func(start, end int) {
		for index := start; index < end; index++ {
			if result[index] != '\n' && result[index] != '\r' {
				result[index] = ' '
			}
		}
	}
	toLineEnd := func(index int) int {
		for index < len(content) && content[index] != '\n' && content[index] != '\r' {
			index++
		}
		return index
	}
	for index := 0; index < len(content); {
		switch content[index] {
		case '"':
			index++
			for index < len(content) {
				if content[index] == '\\' {
					index += 2
					continue
				}
				index++
				if content[index-1] == '"' {
					break
				}
			}
		case '#':
			end := toLineEnd(index + 1)
			blank(index, end)
			index = end
		case '/':
			if index+1 >= len(content) {
				index++
				continue
			}
			switch content[index+1] {
			case '/':
				end := toLineEnd(index + 2)
				blank(index, end)
				index = end
			case '*':
				end := index + 2
				for end+1 < len(content) && (content[end] != '*' || content[end+1] != '/') {
					end++
				}
				if end+1 >= len(content) {
					return nil, E.New("unexpected end of JSON comment")
				}
				blank(index, end+2)
				index = end + 2
			default:
				index++
			}
		default:
			index++
		}
	}
	return result, nil
}

// coreContent is the text the core gets for content: the Tailscale paths set
// (SPEC 176 §3), Taildrop turned off on the nodes whose folder cannot be
// used (SPEC 181 §4.2). Two endpoints sharing a state directory, or a
// taildrop_directory among the daemon's directories (SPEC 181 §4.3), is an
// error, a verdict on the config. A config the walk cannot read goes to the
// core unchanged, which then names what is wrong with it. That loses no
// path: the walk reads with the core's own JSON package (trailing commas and
// comments accepted, keys matched as the core matches them), so it fails only
// on a config the core rejects as well.
func (c *controller) coreContent(content string) (string, error) {
	return c.coreContentLogged(content, true)
}

func (c *controller) coreContentLogged(content string, logWarnings bool) (string, error) {
	return c.coreContentFor(content, logWarnings, false)
}

// coreContentFor is coreContentLogged; start: the copy a core starts with,
// whose missing log file is created and whose result is recorded.
func (c *controller) coreContentFor(content string, logWarnings bool, start bool) (string, error) {
	paths := c.tailscalePaths()
	paths.checkFolder = c.checkTaildropFolder
	coreContent, _, warnings, err := tailscaleCoreConfig(content, paths)
	if logWarnings {
		for _, warning := range warnings {
			log.Warn(warning)
		}
	}
	if err != nil {
		var conflict *tailscaleStateConflict
		var rejected *taildropDirectoryRejected
		if errors.As(err, &conflict) || errors.As(err, &rejected) {
			return "", err
		}
		return content, nil
	}
	return c.coreLogEdited(coreContent, start), nil
}

// startContent is coreContent for a core about to start (apply, rollback,
// boot): the nodes' directories are prepared first, so a folder the daemon
// could not make or give its owner turns Taildrop off in the text the core
// gets. logWarnings is false for an apply, whose check already wrote them.
func (c *controller) startContent(content string) (string, error) {
	return c.startContentLogged(content, true)
}

func (c *controller) startContentLogged(content string, logWarnings bool) (string, error) {
	c.prepareNodeDirs(content)
	return c.coreContentFor(content, logWarnings, true)
}

// checkTaildropFolder checks a connection's taildrop_directory on the disk:
// SPEC 181 §4.2 under a root daemon on unix, the rule of SPEC 183 §2.1 for
// the folder and the chain above under a daemon of another user on unix,
// the check of SPEC 180 §3.2 step 5 on Windows (§6). The result is the
// node's WARN, "" when it passes.
func (c *controller) checkTaildropFolder(tag string, path string) string {
	if c.taildrop.rootShaped() {
		if problem := checkTaildropFolder(path, c.taildrop.owner); problem != nil {
			return taildropNodeWarning(tag, path, problem, c.taildrop.owner)
		}
		return ""
	}
	if runtime.GOOS != "windows" {
		if _, problem := trustedDir(path, daemonTrustRule()); problem != nil {
			return "lxd: tailscale " + strconv.Quote(tag) + ": taildrop_directory " + path + ": " + problem.text +
				"; Taildrop is off on this node (no receiving, no sending). " + problem.advice("set another taildrop_directory")
		}
		return ""
	}
	components, underTemp := taildropComponents(path)
	for _, component := range components {
		info, err := os.Lstat(component)
		if err != nil {
			return ""
		}
		if problem := taildropComponentProblem(component, info, underTemp); problem != "" {
			return "lxd: tailscale " + strconv.Quote(tag) + ": taildrop_directory " + path + ": " + problem +
				"; Taildrop is off on this node (no receiving, no sending). Remove " + component + " or set another taildrop_directory"
		}
	}
	return ""
}

// rootDaemon: the daemon runs as root on a system with owners. Tests replace
// it.
var rootDaemon = func() bool {
	return runtime.GOOS != "windows" && daemonUID() == 0
}

// foreignStateDir: a root daemon does not act on this state directory by
// name, neither Mkdir nor Chmod: the config puts it outside the daemon's own
// folders, where another user may own the way to it (SPEC 183 §4.3). A
// daemon of a user acts with that user's rights and creates it as before.
func (c *controller) foreignStateDir(path string) bool {
	if path == "" || !rootDaemon() {
		return false
	}
	for _, own := range []string{c.infoStateDir, c.infoCoreDir, c.infoTailscaleDir} {
		if own != "" && pathWithin(path, own) {
			return false
		}
	}
	return true
}

// foreignStateDirMissing is the reason a node does not start: its foreign
// state directory does not exist. nil when the node may start.
func (c *controller) foreignStateDirMissing(path string) error {
	if !c.foreignStateDir(path) {
		return nil
	}
	_, err := os.Stat(path)
	if err == nil {
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return E.Cause(err, "state_directory ", path)
	}
	return E.New("state_directory ", path, " does not exist and lies outside the daemon's folders, where the daemon creates nothing; the node does not start. Create it (mkdir -p -m 700 ",
		path, ") or remove state_directory from the config")
}

// prepareNodeDirs creates the nodes' state and Taildrop directories before
// the core starts (apply, rollback, boot; not the check), so their mode does
// not depend on the umask the core inherits (SPEC 180 §7.4). A state
// directory outside the daemon's folders is not touched by a root daemon
// (foreignStateDir); the core's start asks the same question through
// lxtailscale, so a missing one fails that node alone. Under a root
// daemon on unix a Taildrop folder is root's, group the group of
// taildrop_owner, 0750 (SPEC 181 §3); one that fails §4.2 is not created. A
// directory that cannot be created is the core's or the check's to report.
func (c *controller) prepareNodeDirs(content string) {
	nodes, err := c.tailscaleNodesOf(content)
	if err != nil {
		return
	}
	// In a zone that is not trusted the core creates the nodes' folders
	// itself (SPEC 183 §4.3).
	zoneOff := c.tailscaleZoneUnavailable() != ""
	for _, node := range nodes {
		if missing := c.foreignStateDirMissing(node.stateDir); missing != nil {
			// The node will not start, so its Taildrop folder is not made
			// either: it may lie in the missing one.
			log.Warn("lxd: tailscale ", strconv.Quote(node.tag), ": ", missing)
			continue
		}
		if node.stateDir != "" && !c.foreignStateDir(node.stateDir) && !(zoneOff && pathWithin(node.stateDir, c.infoTailscaleDir)) {
			if mkdirErr := mkdirPrivate(node.stateDir); mkdirErr != nil {
				log.Warn("lxd: tailscale \"", node.tag, "\": create ", node.stateDir, ": ", mkdirErr)
			}
		}
		if node.taildropDir == "" {
			continue
		}
		if c.taildrop.rootShaped() {
			_, _ = prepareTaildropFolder(node.taildropDir, c.taildrop.owner)
			continue
		}
		if runtime.GOOS != "windows" {
			// SPEC 181 §6: created by the walk of SPEC 183 §2.1; a folder
			// that fails it is not created, the check reports it.
			_, _ = makeTrustedDir(node.taildropDir, daemonTrustRule(), 0o700, -1, -1)
			continue
		}
		if mkdirErr := mkdirPrivate(node.taildropDir); mkdirErr != nil {
			log.Warn("lxd: tailscale \"", node.tag, "\": create ", node.taildropDir, ": ", mkdirErr)
		}
	}
}
