//go:build with_lxd

package lxd

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
)

// DaemonConfig is the daemon's own base configuration, living in ITS state
// directory (<state-dir>/daemon.json, 0600) — not in the service unit and not
// in any client's directory. The service unit degenerates to
// `sing-box lxd --state-dir <dir>`: changing the listen address or the secret
// is a file edit + restart, and the Bearer secret is owned by the daemon.
//
// The file is grouped by the owner of each setting (SPEC 180 §2): api, daemon,
// core, resources, tailscale, security, clients, commands, hooks. In memory the values
// stay flat: every reader works with the effective value whichever form the
// file had. The flat keys of older versions are still read and converted
// (SPEC 180 §7); Moved, Dropped and Original describe that conversion.
//
// This file is the ONLY source of the daemon's connection settings — the lxd
// command has no connection flags at all. Absent file = fixed dev defaults.
type DaemonConfig struct {
	// Listen is api.listen: one "host:port" string, or an object with several
	// addresses sharing one port (see ListenConfig).
	Listen ListenConfig
	// TLS is api.tls: the mTLS control plane with client enrollment.
	TLS bool
	// Secret is api.secret: the Bearer secret of the operator routes.
	Secret string

	// LogFile is daemon.log.file: where the daemon-owned rotated log lives.
	// Absent = DefaultLogPath. Relative = from the state dir; the old flat
	// log_file was taken from the start directory and is made absolute when
	// it is read.
	LogFile string
	// Rotation limits of the daemon's log (daemon.log.*); 0 = the defaults.
	LogMaxSizeMB   int
	LogMaxBackups  int
	LogMaxAgeHours int

	// CoreDir is core.dir: the core's working directory. Empty = "core".
	CoreDir string
	// Limits of the core's own log file (core.log.*, SPEC 180 §5); 0 = the
	// defaults (3 MB, 1 backup, 24 h).
	CoreLogMaxSizeMB   int
	CoreLogMaxBackups  int
	CoreLogMaxAgeHours int

	// ResourcesDir is resources.dir. Empty = "resources".
	ResourcesDir string

	// TailscaleDir is tailscale.dir, the Tailscale zone. Empty = "tailscale".
	TailscaleDir string
	// TaildropDir is tailscale.taildrop_dir. Empty = <temp>/sing-box-lxd/taildrop.
	TaildropDir string
	// TaildropOwner is tailscale.taildrop_owner: "user" or "user:group", the
	// owner of received files (SPEC 181 §2). Empty = nobody.
	TaildropOwner string
	// TailscaleStateGC is tailscale.state_gc; nil = on.
	TailscaleStateGC *bool
	// TailscaleStateRetentionDays is tailscale.state_retention_days: days of
	// the daemon's running time an unused state directory is kept (SPEC 176).
	// 0 = 7; negative refuses to start.
	TailscaleStateRetentionDays int
	// TaildropRetentionDays is tailscale.taildrop_retention_days. 0 = 7;
	// negative refuses to start.
	TaildropRetentionDays int

	// AllowedFeatures is security.allowed_features (SPEC 219): what the config
	// of the core may use beyond carrying traffic. Empty = nothing.
	AllowedFeatures []string

	// DHCPLeaseFiles is clients.dhcp_lease_files (SPEC 066). Absent = the
	// distro conventions in defaultLeaseFiles().
	DHCPLeaseFiles []string

	// Commands are the operator's named root commands (SPEC 128): name →
	// shell command line. Absent = no such routes at all.
	Commands map[string]string

	// Hooks enables the admin's lifecycle scripts (SPEC 135).
	Hooks *HooksConfig

	// Extra are top-level keys the daemon does not know, kept as they are
	// when the file is rewritten.
	Extra map[string]json.RawMessage
	// Moved lists the old flat keys read from the file, as "old → new";
	// Dropped the old keys whose section key was set too. Either non-empty =
	// the file is in the old form and is rewritten once the core has started
	// (SPEC 180 §7). Original is the file as LoadDaemonConfig read it.
	Moved    []string
	Dropped  []string
	Original []byte
}

// Converted reports a file read in the old flat form.
func (c DaemonConfig) Converted() bool {
	return len(c.Moved) > 0 || len(c.Dropped) > 0
}

// StateGCEnabled is tailscale.state_gc with its default.
func (c DaemonConfig) StateGCEnabled() bool {
	return c.TailscaleStateGC == nil || *c.TailscaleStateGC
}

// The sections of daemon.json. Pointers tell an absent key from a zero one:
// a key set both in its section and the old way takes the section's value.
type daemonAPISection struct {
	Listen *ListenConfig `json:"listen,omitempty"`
	TLS    *bool         `json:"tls,omitempty"`
	Secret *string       `json:"secret,omitempty"`
}

type daemonLogSection struct {
	File        *string `json:"file,omitempty"`
	MaxSizeMB   *int    `json:"max_size_mb,omitempty"`
	MaxBackups  *int    `json:"max_backups,omitempty"`
	MaxAgeHours *int    `json:"max_age_hours,omitempty"`
}

type daemonDaemonSection struct {
	Log *daemonLogSection `json:"log,omitempty"`
}

type daemonCoreSection struct {
	Dir *string           `json:"dir,omitempty"`
	Log *daemonLogSection `json:"log,omitempty"`
}

type daemonResourcesSection struct {
	Dir *string `json:"dir,omitempty"`
}

type daemonTailscaleSection struct {
	Dir                   *string `json:"dir,omitempty"`
	TaildropDir           *string `json:"taildrop_dir,omitempty"`
	TaildropOwner         *string `json:"taildrop_owner,omitempty"`
	StateGC               *bool   `json:"state_gc,omitempty"`
	StateRetentionDays    *int    `json:"state_retention_days,omitempty"`
	TaildropRetentionDays *int    `json:"taildrop_retention_days,omitempty"`
}

type daemonSecuritySection struct {
	AllowedFeatures []string `json:"allowed_features,omitempty"`
}

type daemonClientsSection struct {
	DHCPLeaseFiles []string `json:"dhcp_lease_files,omitempty"`
}

// daemonConfigKnownKeys are the top-level keys of the sectioned form.
var daemonConfigKnownKeys = []string{"api", "daemon", "core", "resources", "tailscale", "security", "clients", "commands", "hooks"}

// daemonConfigLegacyKeys are the flat keys of the old form, in the order the
// conversion reports them, with their place in the sections.
var daemonConfigLegacyKeys = []struct{ old, new string }{
	{"listen", "api.listen"},
	{"tls", "api.tls"},
	{"secret", "api.secret"},
	{"log_file", "daemon.log.file"},
	{"log_max_size_mb", "daemon.log.max_size_mb"},
	{"log_max_backups", "daemon.log.max_backups"},
	{"log_max_age_hours", "daemon.log.max_age_hours"},
	{"tailscale_state_retention_days", "tailscale.state_retention_days"},
	{"taildrop_retention_days", "tailscale.taildrop_retention_days"},
	{"dhcp_lease_files", "clients.dhcp_lease_files"},
}

// UnmarshalJSON reads both forms. Every section key is applied; an old flat
// key is applied only when its section key is absent, and is recorded in
// Moved or Dropped either way.
func (c *DaemonConfig) UnmarshalJSON(content []byte) error {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(content, &top); err != nil {
		return err
	}
	*c = DaemonConfig{}
	var (
		api       daemonAPISection
		daemon    daemonDaemonSection
		core      daemonCoreSection
		resources daemonResourcesSection
		tailscale daemonTailscaleSection
		security  daemonSecuritySection
		clients   daemonClientsSection
	)
	sections := map[string]any{
		"api": &api, "daemon": &daemon, "core": &core, "resources": &resources,
		"tailscale": &tailscale, "security": &security, "clients": &clients, "commands": &c.Commands, "hooks": &c.Hooks,
	}
	for key, value := range sections {
		if raw, found := top[key]; found {
			if err := json.Unmarshal(raw, value); err != nil {
				return E.Cause(err, key)
			}
		}
	}
	if daemon.Log == nil {
		daemon.Log = &daemonLogSection{}
	}
	if core.Log == nil {
		core.Log = &daemonLogSection{}
	}
	sectionSet := map[string]bool{
		"api.listen":                        api.Listen != nil,
		"api.tls":                           api.TLS != nil,
		"api.secret":                        api.Secret != nil,
		"daemon.log.file":                   daemon.Log.File != nil,
		"daemon.log.max_size_mb":            daemon.Log.MaxSizeMB != nil,
		"daemon.log.max_backups":            daemon.Log.MaxBackups != nil,
		"daemon.log.max_age_hours":          daemon.Log.MaxAgeHours != nil,
		"tailscale.state_retention_days":    tailscale.StateRetentionDays != nil,
		"tailscale.taildrop_retention_days": tailscale.TaildropRetentionDays != nil,
		"clients.dhcp_lease_files":          clients.DHCPLeaseFiles != nil,
	}
	var legacy struct {
		Listen                      *ListenConfig `json:"listen"`
		TLS                         *bool         `json:"tls"`
		Secret                      *string       `json:"secret"`
		LogFile                     *string       `json:"log_file"`
		LogMaxSizeMB                *int          `json:"log_max_size_mb"`
		LogMaxBackups               *int          `json:"log_max_backups"`
		LogMaxAgeHours              *int          `json:"log_max_age_hours"`
		TailscaleStateRetentionDays *int          `json:"tailscale_state_retention_days"`
		TaildropRetentionDays       *int          `json:"taildrop_retention_days"`
		DHCPLeaseFiles              []string      `json:"dhcp_lease_files"`
	}
	hasLegacy := false
	for _, key := range daemonConfigLegacyKeys {
		if _, found := top[key.old]; !found {
			continue
		}
		hasLegacy = true
		if sectionSet[key.new] {
			c.Dropped = append(c.Dropped, key.old+" dropped, "+key.new+" is set")
		} else {
			c.Moved = append(c.Moved, key.old+" → "+key.new)
		}
	}
	if hasLegacy {
		if err := json.Unmarshal(content, &legacy); err != nil {
			return err
		}
		// The old log_file was taken from the start directory: keep it
		// pointing where it did (SPEC 180 §2).
		if legacy.LogFile != nil && *legacy.LogFile != "" && !filepath.IsAbs(*legacy.LogFile) {
			if abs, err := filepath.Abs(*legacy.LogFile); err == nil {
				legacy.LogFile = &abs
			}
		}
	}
	pick := func(section, old any) any {
		if !reflectNil(section) {
			return section
		}
		return old
	}
	if v, _ := pick(api.Listen, legacy.Listen).(*ListenConfig); v != nil {
		c.Listen = *v
	}
	c.TLS = derefBool(pick(api.TLS, legacy.TLS))
	c.Secret = derefString(pick(api.Secret, legacy.Secret))
	c.LogFile = derefString(pick(daemon.Log.File, legacy.LogFile))
	c.LogMaxSizeMB = derefInt(pick(daemon.Log.MaxSizeMB, legacy.LogMaxSizeMB))
	c.LogMaxBackups = derefInt(pick(daemon.Log.MaxBackups, legacy.LogMaxBackups))
	c.LogMaxAgeHours = derefInt(pick(daemon.Log.MaxAgeHours, legacy.LogMaxAgeHours))
	c.TailscaleStateRetentionDays = derefInt(pick(tailscale.StateRetentionDays, legacy.TailscaleStateRetentionDays))
	c.TaildropRetentionDays = derefInt(pick(tailscale.TaildropRetentionDays, legacy.TaildropRetentionDays))
	c.DHCPLeaseFiles = clients.DHCPLeaseFiles
	if c.DHCPLeaseFiles == nil {
		c.DHCPLeaseFiles = legacy.DHCPLeaseFiles
	}
	c.CoreDir = derefString(core.Dir)
	c.CoreLogMaxSizeMB = derefInt(core.Log.MaxSizeMB)
	c.CoreLogMaxBackups = derefInt(core.Log.MaxBackups)
	c.CoreLogMaxAgeHours = derefInt(core.Log.MaxAgeHours)
	c.ResourcesDir = derefString(resources.Dir)
	c.TailscaleDir = derefString(tailscale.Dir)
	c.TaildropDir = derefString(tailscale.TaildropDir)
	c.TaildropOwner = derefString(tailscale.TaildropOwner)
	c.TailscaleStateGC = tailscale.StateGC
	c.AllowedFeatures = security.AllowedFeatures
	for key, raw := range top {
		if slices.Contains(daemonConfigKnownKeys, key) || slices.ContainsFunc(daemonConfigLegacyKeys, func(legacyKey struct{ old, new string }) bool {
			return legacyKey.old == key
		}) {
			continue
		}
		if c.Extra == nil {
			c.Extra = make(map[string]json.RawMessage)
		}
		c.Extra[key] = raw
	}
	return nil
}

// MarshalJSON writes the sectioned form only, sections in the order of
// SPEC 180 §2, the unknown keys after them.
func (c DaemonConfig) MarshalJSON() ([]byte, error) {
	var buffer bytes.Buffer
	buffer.WriteByte('{')
	first := true
	write := func(key string, value any, skipEmpty bool) error {
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if skipEmpty && (string(encoded) == "{}" || string(encoded) == "null") {
			return nil
		}
		if !first {
			buffer.WriteByte(',')
		}
		first = false
		keyEncoded, _ := json.Marshal(key)
		buffer.Write(keyEncoded)
		buffer.WriteByte(':')
		buffer.Write(encoded)
		return nil
	}
	api := daemonAPISection{TLS: nonZero(c.TLS), Secret: nonZero(c.Secret)}
	if !c.Listen.IsZero() {
		api.Listen = &c.Listen
	}
	daemonLog := daemonLogSection{File: nonZero(c.LogFile), MaxSizeMB: nonZero(c.LogMaxSizeMB), MaxBackups: nonZero(c.LogMaxBackups), MaxAgeHours: nonZero(c.LogMaxAgeHours)}
	daemon := daemonDaemonSection{}
	if daemonLog != (daemonLogSection{}) {
		daemon.Log = &daemonLog
	}
	coreLog := daemonLogSection{MaxSizeMB: nonZero(c.CoreLogMaxSizeMB), MaxBackups: nonZero(c.CoreLogMaxBackups), MaxAgeHours: nonZero(c.CoreLogMaxAgeHours)}
	core := daemonCoreSection{Dir: nonZero(c.CoreDir)}
	if coreLog != (daemonLogSection{}) {
		core.Log = &coreLog
	}
	tailscale := daemonTailscaleSection{
		Dir: nonZero(c.TailscaleDir), TaildropDir: nonZero(c.TaildropDir), TaildropOwner: nonZero(c.TaildropOwner), StateGC: c.TailscaleStateGC,
		StateRetentionDays: nonZero(c.TailscaleStateRetentionDays), TaildropRetentionDays: nonZero(c.TaildropRetentionDays),
	}
	steps := []struct {
		key   string
		value any
	}{
		{"api", api},
		{"daemon", daemon},
		{"core", core},
		{"resources", daemonResourcesSection{Dir: nonZero(c.ResourcesDir)}},
		{"tailscale", tailscale},
		{"security", daemonSecuritySection{AllowedFeatures: c.AllowedFeatures}},
	}
	if c.DHCPLeaseFiles != nil {
		// An empty list is kept: it means no lease files, not the defaults.
		steps = append(steps, struct {
			key   string
			value any
		}{"clients", map[string][]string{"dhcp_lease_files": c.DHCPLeaseFiles}})
	}
	if len(c.Commands) > 0 {
		steps = append(steps, struct {
			key   string
			value any
		}{"commands", c.Commands})
	}
	if c.Hooks != nil {
		steps = append(steps, struct {
			key   string
			value any
		}{"hooks", c.Hooks})
	}
	for _, step := range steps {
		if err := write(step.key, step.value, true); err != nil {
			return nil, err
		}
	}
	extraKeys := make([]string, 0, len(c.Extra))
	for key := range c.Extra {
		extraKeys = append(extraKeys, key)
	}
	sort.Strings(extraKeys)
	for _, key := range extraKeys {
		// An unknown key is kept as it was, whatever its value.
		if err := write(key, c.Extra[key], false); err != nil {
			return nil, err
		}
	}
	buffer.WriteByte('}')
	return buffer.Bytes(), nil
}

func nonZero[T comparable](value T) *T {
	var zero T
	if value == zero {
		return nil
	}
	return &value
}

func reflectNil(value any) bool {
	switch v := value.(type) {
	case *ListenConfig:
		return v == nil
	case *bool:
		return v == nil
	case *string:
		return v == nil
	case *int:
		return v == nil
	}
	return value == nil
}

func derefBool(value any) bool {
	if v, _ := value.(*bool); v != nil {
		return *v
	}
	return false
}

func derefString(value any) string {
	if v, _ := value.(*string); v != nil {
		return *v
	}
	return ""
}

func derefInt(value any) int {
	if v, _ := value.(*int); v != nil {
		return *v
	}
	return 0
}

// ListenConfig is the control channel's bind spec. Two JSON forms, one
// meaning — a list of "host:port" addresses to serve the same two planes on:
//
//	"listen": "127.0.0.1:19091"
//	"listen": {"address": ["192.168.10.1", "127.0.0.1"], "port": 19091}
//
// The string form is the original one and stays exact — daemon.json files
// written before this existed keep working, and a single address needs no
// object. The object form exists because one address is genuinely not enough:
// a daemon reachable from a LAN interface AND from loopback cannot be
// expressed as one bind, and 0.0.0.0 is not the answer — it also exposes every
// other interface the host happens to have.
//
// Addresses are bind targets, not filters: each becomes its own listener on a
// shared http.Server. There is deliberately no netmask syntax ("192.168.10.1/32")
// — a mask cannot be honoured (the kernel binds one address, never a range),
// so accepting one would only let the file claim something the daemon does not
// do. Restricting WHO may connect is the firewall's job, not this field's.
type ListenConfig struct {
	// Address holds one or more bind hosts. In the string form it is the whole
	// "host:port" (Port stays zero); in the object form the hosts are bare and
	// share Port.
	Address []string `json:"address,omitempty"`
	// Port is the shared port of the object form, unset in the string form.
	Port uint16 `json:"port,omitempty"`
}

// listenConfigObject mirrors ListenConfig for JSON without inheriting its
// custom marshalling — decoding the object form into ListenConfig itself would
// recurse through UnmarshalJSON forever.
type listenConfigObject struct {
	Address []string `json:"address,omitempty"`
	Port    uint16   `json:"port,omitempty"`
}

// UnmarshalJSON accepts the string and the object form. Both are validated
// here rather than at bind time: a daemon.json that cannot produce a single
// address must fail while the operator is looking at the error, not later as a
// daemon listening nowhere.
func (l *ListenConfig) UnmarshalJSON(content []byte) error {
	var single string
	if err := json.Unmarshal(content, &single); err == nil {
		if single == "" {
			return E.New("listen: empty address")
		}
		*l = ListenConfig{Address: []string{single}}
		return l.validate()
	}
	var object listenConfigObject
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&object); err != nil {
		return E.Cause(err, "listen: expected \"host:port\" or {\"address\": [...], \"port\": N}")
	}
	*l = ListenConfig{Address: object.Address, Port: object.Port}
	return l.validate()
}

// MarshalJSON writes back the form the value came in as: a lone "host:port"
// stays a string, so install/rewrite paths do not silently convert existing
// single-address files into the object form.
func (l ListenConfig) MarshalJSON() ([]byte, error) {
	if l.Port == 0 && len(l.Address) == 1 {
		return json.Marshal(l.Address[0])
	}
	return json.Marshal(listenConfigObject{Address: l.Address, Port: l.Port})
}

func (l *ListenConfig) validate() error {
	if len(l.Address) == 0 {
		return E.New("listen: no address")
	}
	seen := make(map[string]bool, len(l.Address))
	for _, address := range l.Address {
		if address == "" {
			return E.New("listen: empty address")
		}
		// A mask is the one wrong-shaped input worth naming explicitly: it
		// looks plausible and would otherwise fail as an opaque bind error.
		if strings.Contains(address, "/") {
			return E.New("listen: ", address, ": netmasks are not supported — give the bare address to bind")
		}
		resolved, err := l.addressOf(address)
		if err != nil {
			return err
		}
		if seen[resolved] {
			return E.New("listen: duplicate address ", resolved)
		}
		seen[resolved] = true
	}
	return nil
}

// addressOf renders one entry as the "host:port" net.Listen takes: with Port
// set the entry is a bare host, without it the entry already carries its port.
func (l ListenConfig) addressOf(address string) (string, error) {
	if l.Port != 0 {
		if _, _, err := net.SplitHostPort(address); err == nil {
			return "", E.New("listen: ", address, " already carries a port, but \"port\" is set too")
		}
		return net.JoinHostPort(address, strconv.Itoa(int(l.Port))), nil
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", E.Cause(err, "listen: ", address, ": expected \"host:port\" (or set \"port\" and list bare addresses)")
	}
	if port == "" {
		return "", E.New("listen: ", address, ": empty port")
	}
	return net.JoinHostPort(host, port), nil
}

// Addresses returns every "host:port" to bind, in file order.
func (l ListenConfig) Addresses() []string {
	addresses := make([]string, 0, len(l.Address))
	for _, address := range l.Address {
		resolved, err := l.addressOf(address)
		if err != nil {
			// Unreachable for a validated value; keeping the raw entry makes
			// the eventual bind error name what the file actually said.
			resolved = address
		}
		addresses = append(addresses, resolved)
	}
	return addresses
}

// Advertise returns the address clients are pointed at — enrollment invites,
// the local client, install's summary. It is the FIRST configured address:
// with several binds the file's order is the operator's own preference, and
// the daemon has no better ground to pick from (a loopback bind is not
// reachable for a remote launcher, a LAN bind is not for a local tool).
func (l ListenConfig) Advertise() string {
	addresses := l.Addresses()
	if len(addresses) == 0 {
		return ""
	}
	return addresses[0]
}

// IsZero reports the absent field, so callers can fall back to their defaults.
func (l ListenConfig) IsZero() bool {
	return len(l.Address) == 0
}

// ListenAddress builds the single-address form used by dev defaults, the
// install-time port scan, and tests.
func ListenAddress(address string) ListenConfig {
	return ListenConfig{Address: []string{address}}
}

const daemonConfigFile = "daemon.json"

func daemonConfigPath(stateDir string) string {
	return filepath.Join(stateDir, daemonConfigFile)
}

// LoadDaemonConfig reads <stateDir>/daemon.json. Absence is not an error:
// (zero, false, nil) — callers fall back to flag defaults. A present but
// unreadable/corrupt file IS an error: silently ignoring it would boot the
// daemon with a different address/secret than the operator configured.
func LoadDaemonConfig(stateDir string) (DaemonConfig, bool, error) {
	content, found, err := readOptional(daemonConfigPath(stateDir))
	if err != nil || !found {
		return DaemonConfig{}, false, err
	}
	var config DaemonConfig
	if err = json.Unmarshal([]byte(content), &config); err != nil {
		return DaemonConfig{}, false, E.Cause(err, "parse ", daemonConfigFile)
	}
	// The file byte for byte: UnmarshalJSON sees the value without the
	// whitespace around it.
	config.Original = []byte(content)
	if err = validateCommands(config.Commands); err != nil {
		return DaemonConfig{}, false, err
	}
	if err = validateHooks(config.Hooks); err != nil {
		return DaemonConfig{}, false, err
	}
	if _, err = adapter.NewSecurityPolicyLx("", config.AllowedFeatures...); err != nil {
		return DaemonConfig{}, false, E.Cause(err, daemonConfigFile, ": security.allowed_features")
	}
	if config.TailscaleStateRetentionDays < 0 {
		return DaemonConfig{}, false, E.New(daemonConfigFile, ": tailscale.state_retention_days must not be negative")
	}
	if config.TaildropRetentionDays < 0 {
		return DaemonConfig{}, false, E.New(daemonConfigFile, ": tailscale.taildrop_retention_days must not be negative")
	}
	for _, limit := range []struct {
		name  string
		value int
	}{
		{"daemon.log.max_size_mb", config.LogMaxSizeMB}, {"daemon.log.max_backups", config.LogMaxBackups}, {"daemon.log.max_age_hours", config.LogMaxAgeHours},
		{"core.log.max_size_mb", config.CoreLogMaxSizeMB}, {"core.log.max_backups", config.CoreLogMaxBackups}, {"core.log.max_age_hours", config.CoreLogMaxAgeHours},
	} {
		if limit.value < 0 {
			return DaemonConfig{}, false, E.New(daemonConfigFile, ": ", limit.name, " must not be negative")
		}
	}
	return config, true, nil
}

// daemonConfigBackupFile keeps the file as it was before the conversion
// (SPEC 180 §7.3): a copy for the operator, never read by the daemon.
const daemonConfigBackupFile = "daemon.json.bak"

// WriteConvertedDaemonConfig rewrites a file read in the old flat form:
// the previous bytes to daemon.json.bak, then the sectioned form, both
// atomically with 0600. A config already in the new form is left alone.
func WriteConvertedDaemonConfig(stateDir string, config DaemonConfig) error {
	if !config.Converted() {
		return nil
	}
	stateStore, err := newStore(stateDir)
	if err != nil {
		return err
	}
	if err = stateStore.writeAtomic(filepath.Join(stateDir, daemonConfigBackupFile), config.Original); err != nil {
		return E.Cause(err, "write ", daemonConfigBackupFile)
	}
	return SaveDaemonConfig(stateDir, config)
}

// SaveDaemonConfig persists daemon.json atomically with 0600 (the file holds
// the Bearer secret), creating the state directory (0700) when needed.
func SaveDaemonConfig(stateDir string, config DaemonConfig) error {
	stateStore, err := newStore(stateDir)
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	return stateStore.writeAtomic(daemonConfigPath(stateDir), append(encoded, '\n'))
}

// GenerateSecret returns a fresh Bearer secret: 32 random bytes, lowercase
// hex. Brute force over the network is hopeless; the value lives only in
// daemon.json (0600, daemon-owned).
func GenerateSecret() (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", E.Cause(err, "generate secret")
	}
	return hex.EncodeToString(buf[:]), nil
}

// DefaultListen is where a daemon listens without api.listen, plain h2c and
// no secret: the CLI starts it there and `lxd update` asks it there.
const DefaultListen = "127.0.0.1:9091"

// FindServiceStateDir returns the state directory of an installed service:
// the first scope (system, then user) whose daemon.json exists. found=false
// when neither scope has one. Used by the `client` subcommands and uninstall
// paths so `sudo sing-box lxd client add` works with no flags on a host with
// an installed service.
func FindServiceStateDir() (string, bool) {
	for _, user := range []bool{false, true} {
		dir := DefaultServiceStateDir(user)
		if _, err := os.Stat(daemonConfigPath(dir)); err == nil {
			return dir, true
		}
	}
	return "", false
}
