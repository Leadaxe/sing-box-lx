//go:build with_lxd

package lxd

// The core's log file passes SPEC 183 §2.3 or leaves the core's copy of the
// config: the core opens log.output itself, as root, following a link
// (log/observable.go), so the daemon decides only which path it gets. A file
// that fails is replaced by "" — the core writes to its standard error, the
// daemon's own output.

import (
	"bytes"
	"path/filepath"
	"strings"

	"github.com/sagernet/sing/common/json"
)

// coreLogText is the top-level "log" object of a config: its output keys
// (every spelling the core matches) with their offsets, and disabled.
type coreLogText struct {
	disabled bool
	outputs  []configKey
}

// findCoreLog reads the last top-level "log" object of a config whose
// comments are blanked; ok is false when there is none or it is not an
// object.
func findCoreLog(content []byte) (coreLogText, bool, error) {
	decoder := json.NewDecoder(bytes.NewReader(content))
	if err := expectDelim(decoder, '{'); err != nil {
		return coreLogText{}, false, err
	}
	var (
		found  coreLogText
		exists bool
	)
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return coreLogText{}, false, err
		}
		var raw json.RawMessage
		if err = decoder.Decode(&raw); err != nil {
			return coreLogText{}, false, err
		}
		if name, _ := key.(string); !strings.EqualFold(name, "log") {
			continue
		}
		start := int(decoder.InputOffset()) - len(raw)
		found, exists, err = parseCoreLog(raw, start)
		if err != nil {
			return coreLogText{}, false, err
		}
	}
	return found, exists, expectDelim(decoder, '}')
}

func parseCoreLog(raw []byte, start int) (coreLogText, bool, error) {
	var result coreLogText
	if len(raw) == 0 || raw[0] != '{' {
		return result, false, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if err := expectDelim(decoder, '{'); err != nil {
		return result, false, err
	}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return result, false, err
		}
		var value json.RawMessage
		if err = decoder.Decode(&value); err != nil {
			return result, false, err
		}
		end := int(decoder.InputOffset())
		key, _ := keyToken.(string)
		switch {
		case strings.EqualFold(key, "disabled"):
			var flag *bool
			if json.Unmarshal(value, &flag) == nil {
				result.disabled = flag != nil && *flag
			}
		case strings.EqualFold(key, "output"):
			output := configKey{present: true, start: start + end - len(value), end: start + end}
			var text *string
			if json.Unmarshal(value, &text) == nil && text != nil {
				output.value = *text
			}
			result.outputs = append(result.outputs, output)
		}
	}
	return result, true, nil
}

// coreLogFile is the file log.output names, from workDir when relative;
// "" for none, stderr, stdout, or a disabled log.
func (l coreLogText) file(workDir string) string {
	if l.disabled || len(l.outputs) == 0 {
		return ""
	}
	return expandLogOutput(l.outputs[len(l.outputs)-1].value, workDir)
}

func expandLogOutput(value string, workDir string) string {
	output := strings.TrimSpace(value)
	switch output {
	case "", "stderr", "stdout":
		return ""
	}
	if !filepath.IsAbs(output) {
		if workDir == "" {
			return ""
		}
		output = filepath.Join(workDir, output)
	}
	return filepath.Clean(output)
}

// editCoreLog checks the core's log file of content and, when it fails,
// sets log.output to "" in the text. create makes a missing file first
// (right before the core starts). A config the walk cannot read is returned
// unchanged: the core rejects it as well.
func editCoreLog(content string, workDir string, create bool) (string, string, *pathProblem) {
	if strings.TrimSpace(content) == "" {
		return content, "", nil
	}
	blanked, err := blankJSONComments([]byte(content))
	if err != nil {
		return content, "", nil
	}
	logText, exists, err := findCoreLog(blanked)
	if err != nil || !exists {
		return content, "", nil
	}
	path := logText.file(workDir)
	if path == "" {
		return content, "", nil
	}
	if _, problem := checkLogFile(path, create); problem != nil {
		edits := make([]textEdit, 0, len(logText.outputs))
		for _, output := range logText.outputs {
			edits = append(edits, textEdit{start: output.start, end: output.end, text: `""`})
		}
		return applyTextEdits(content, edits), path, problem
	}
	return content, path, nil
}

// coreLogEdited is the core's copy with log.output checked (SPEC 183 §4.1).
// Only the copy a core starts with records the result: the WARN once when
// the core's log turns off, /admin/info.path_problems.
func (c *controller) coreLogEdited(text string, start bool) string {
	edited, path, problem := editCoreLog(text, c.workDir, start)
	if start {
		c.paths.record(gateCoreLog, path, problem, "")
	}
	return edited
}
