//go:build with_lxd

package lxd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	E "github.com/sagernet/sing/common/exceptions"
)

// EnsureDaemonSecret returns the operator secret the daemon runs with. With
// api.tls and an empty api.secret it makes one and writes it into daemon.json
// (SPEC 218 §2); note says so for the log, without the value. When the file
// cannot be written the secret holds in memory until the next start: the
// launchers come in by certificate and work as before, only the host's own
// `lxd client` commands wait for a secret in the file.
func EnsureDaemonSecret(stateDir string, config DaemonConfig) (secret string, note string, err error) {
	if !config.TLS || config.Secret != "" {
		return config.Secret, "", nil
	}
	if secret, err = GenerateSecret(); err != nil {
		return "", "", err
	}
	path := daemonConfigPath(stateDir)
	if writeErr := writeDaemonSecret(path, config.Original, secret); writeErr != nil {
		return secret, E.Cause(writeErr, "lxd: api.secret is empty and a new one cannot be written into ", path,
			"; it holds in memory only, and the `lxd client` commands do not work until the file has a secret").Error(), nil
	}
	return secret, "lxd: api.secret was empty, a new one is written into " + path, nil
}

// writeDaemonSecret puts the secret into the file and changes nothing else:
// neither the other bytes, nor the form (sections or the old flat one, which
// the daemon converts later, SPEC 180 §7), nor the owner. The mode stays too,
// except that other users lose access to a file that now carries a secret.
func writeDaemonSecret(path string, content []byte, secret string) error {
	updated, err := insertDaemonSecret(content, secret)
	if err != nil {
		return err
	}
	return replaceDaemonConfig(path, updated)
}

// replaceDaemonConfig writes the new text of daemon.json with the owner and the
// mode of the old one, less the access of other users.
func replaceDaemonConfig(path string, updated []byte) error {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return (&store{dir: filepath.Dir(path)}).writeAtomicAs(path, updated, func(temp *os.File) error {
		if ownerErr := keepOwner(temp, info); ownerErr != nil {
			return ownerErr
		}
		return temp.Chmod(info.Mode().Perm() &^ 0o007)
	})
}

// insertDaemonSecret sets api.secret in the text of daemon.json, or the flat
// `secret` of a file in the old form.
func insertDaemonSecret(content []byte, secret string) ([]byte, error) {
	top, err := jsonMembers(content)
	if err != nil {
		return nil, err
	}
	var api, flat *jsonMember
	for index := range top {
		switch top[index].key {
		case "api":
			api = &top[index]
		case "secret":
			flat = &top[index]
		}
	}
	var updated []byte
	switch {
	case api != nil && content[api.start] == '{':
		section := content[api.start:api.end]
		members, err := jsonMembers(section)
		if err != nil {
			return nil, err
		}
		var own *jsonMember
		for index := range members {
			if strings.EqualFold(members[index].key, "secret") {
				own = &members[index]
			}
		}
		switch {
		case own != nil:
			updated = replaceBytes(content, api.start+own.start, api.start+own.end, `"`+secret+`"`)
		case flat != nil:
			updated = replaceBytes(content, flat.start, flat.end, `"`+secret+`"`)
		default:
			updated = replaceBytes(content, api.start, api.end, string(addMember(section, len(members) > 0, `"secret": "`+secret+`"`)))
		}
	case flat != nil:
		updated = replaceBytes(content, flat.start, flat.end, `"`+secret+`"`)
	default:
		updated = addMember(content, len(top) > 0, `"secret": "`+secret+`"`)
	}
	// The result must read as the same settings with the secret set.
	var before, after DaemonConfig
	if err = json.Unmarshal(content, &before); err != nil {
		return nil, err
	}
	if err = json.Unmarshal(updated, &after); err != nil {
		return nil, err
	}
	before.Secret = secret
	before.Moved, before.Dropped, after.Moved, after.Dropped = nil, nil, nil, nil
	if !reflect.DeepEqual(before, after) {
		return nil, E.New("cannot place api.secret in ", daemonConfigFile, ", set it by hand")
	}
	return updated, nil
}

// jsonMember is a member of a JSON object: its key and the bounds of its value
// in the text.
type jsonMember struct {
	key        string
	start, end int
}

func jsonMembers(object []byte) ([]jsonMember, error) {
	decoder := json.NewDecoder(bytes.NewReader(object))
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if token != json.Delim('{') {
		return nil, E.New(daemonConfigFile, ": not a JSON object")
	}
	var members []jsonMember
	for decoder.More() {
		if token, err = decoder.Token(); err != nil {
			return nil, err
		}
		key, _ := token.(string)
		start := int(decoder.InputOffset())
		start += len(object[start:]) - len(bytes.TrimLeft(object[start:], " \t\r\n:"))
		var value json.RawMessage
		if err = decoder.Decode(&value); err != nil {
			return nil, err
		}
		members = append(members, jsonMember{key: key, start: start, end: int(decoder.InputOffset())})
	}
	return members, nil
}

// addMember puts the member first in the object, spaced as the member it goes
// before.
func addMember(object []byte, hasMembers bool, member string) []byte {
	open := bytes.IndexByte(object, '{') + 1
	if hasMembers {
		rest := object[open:]
		space := rest[:len(rest)-len(bytes.TrimLeft(rest, " \t\r\n"))]
		member = string(space) + member + ","
	}
	return replaceBytes(object, open, open, member)
}

func replaceBytes(content []byte, start, end int, text string) []byte {
	updated := make([]byte, 0, len(content)-(end-start)+len(text))
	updated = append(updated, content[:start]...)
	updated = append(updated, text...)
	return append(updated, content[end:]...)
}
