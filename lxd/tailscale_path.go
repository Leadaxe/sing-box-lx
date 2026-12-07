//go:build with_lxd

package lxd

// The daemon sets the Tailscale state path (SPEC 176 §3): every node keeps its
// state in one directory directly under <state_dir>/tailscale, whatever the
// client wrote. The path is set in the copy of the config the core gets, never
// in the stored text: active_sha256, last-good and the config download stay
// the client's bytes, and the launcher compares active_sha256 with its own
// config.
//
// Only the two keys of a Tailscale endpoint are edited, in place, in the
// original text: the rest of the config (comments, unknown fields, empty
// lists) is not decoded into option structs and reaches the core as it was.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
)

// tailscaleNodeNameMax caps the part of a directory name taken from the tag.
const tailscaleNodeNameMax = 40

// tailscaleNode is one Tailscale endpoint of a config as the core runs it.
type tailscaleNode struct {
	tag string
	// name is the state directory's segment under <state_dir>/tailscale.
	name string
	// stateDir and taildropDir are absolute.
	stateDir    string
	taildropDir string
}

// tailscaleStateConflict: two endpoints of one config resolve to the same
// state directory. A verdict on the config (422), not an I/O error.
type tailscaleStateConflict struct {
	first, second, directory string
}

func (e *tailscaleStateConflict) Error() string {
	return "tailscale endpoints " + e.first + " and " + e.second + " share the state directory " + e.directory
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

// tailscaleCoreConfig returns the text the core gets for content and the
// Tailscale nodes in it. stateDir is the daemon's absolute state directory,
// workDir the directory a relative path of the config resolves against (the
// process's working directory: the core makes such a path absolute). A config
// with nothing to change is returned as the same string. Empty stateDir (no
// zone known) changes nothing.
func tailscaleCoreConfig(content string, stateDir string, workDir string) (string, []tailscaleNode, error) {
	if stateDir == "" || strings.TrimSpace(content) == "" {
		return content, nil, nil
	}
	if workDir == "" {
		workDir = stateDir
	}
	root := filepath.Join(stateDir, tailscaleStateRootName)
	blanked, err := blankJSONComments([]byte(content))
	if err != nil {
		return "", nil, err
	}
	endpoints, err := findTailscaleEndpoints(blanked)
	if err != nil {
		return "", nil, err
	}
	var (
		nodes []tailscaleNode
		edits []textEdit
	)
	for _, endpoint := range endpoints {
		node := tailscaleNode{tag: endpoint.tag}
		stateDirectory := expandConfigPath(endpoint.stateDirectory.value, workDir)
		if stateDirectory != "" && sameDirectory(filepath.Dir(stateDirectory), root) && validStateSegment(filepath.Base(stateDirectory)) {
			node.name, node.stateDir = filepath.Base(stateDirectory), stateDirectory
		} else {
			node.name = tailscaleNodeName(endpoint.tag)
			node.stateDir = filepath.Join(root, node.name)
			edits = append(edits, endpoint.stateDirectory.set("state_directory", node.stateDir, endpoint.start))
		}
		taildropDirectory := expandConfigPath(endpoint.taildropDirectory.value, workDir)
		if taildropDirectory != "" && pathWithin(taildropDirectory, node.stateDir) && !sameDirectory(taildropDirectory, node.stateDir) {
			node.taildropDir = taildropDirectory
		} else {
			node.taildropDir = filepath.Join(node.stateDir, "taildrop")
			edits = append(edits, endpoint.taildropDirectory.set("taildrop_directory", node.taildropDir, endpoint.start))
		}
		for _, other := range nodes {
			if sameDirectory(other.stateDir, node.stateDir) {
				return "", nil, &tailscaleStateConflict{first: other.tag, second: node.tag, directory: node.stateDir}
			}
		}
		nodes = append(nodes, node)
	}
	if len(edits) == 0 {
		return content, nodes, nil
	}
	return applyTextEdits(content, edits), nodes, nil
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
}

// set replaces the value, or inserts the key right after the object's "{".
func (k configKey) set(key string, value string, objectStart int) textEdit {
	encoded := encodeJSONString(value)
	if k.present {
		return textEdit{start: k.start, end: k.end, text: encoded}
	}
	return textEdit{start: objectStart + 1, end: objectStart + 1, text: encodeJSONString(key) + ": " + encoded + ","}
}

type tailscaleEndpointText struct {
	start             int
	tag               string
	stateDirectory    configKey
	taildropDirectory configKey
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
// (SPEC 176 §3). Two endpoints sharing a state directory is an error, a
// verdict on the config. A config the walk cannot read goes to the core
// unchanged, which then names what is wrong with it. That loses no path: the
// walk reads with the core's own JSON package (trailing commas and comments
// accepted, keys matched as the core matches them), so it fails only on a
// config the core rejects as well.
func (c *controller) coreContent(content string) (string, error) {
	coreContent, _, err := tailscaleCoreConfig(content, c.infoStateDir, c.workDir)
	if err != nil {
		var conflict *tailscaleStateConflict
		if errors.As(err, &conflict) {
			return "", err
		}
		return content, nil
	}
	return coreContent, nil
}
