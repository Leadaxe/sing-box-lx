package chain

import (
	"slices"
	"strings"
	"unicode"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/service"
)

// lx: SPEC 220 — the fields the `rewrite` of a chain leaves alone (ALGORITHM П5):
// where a node connects, what it logs in with and how it checks the server.
// Everything else is open to the patch: mtu, keepalive, timeouts, multiplex,
// padding, the AmneziaWG parameters, ALPN, uTLS.

// fixedNames are such fields under their name, at any depth.
var fixedNames = foldedSet(
	// where
	"server", "server_port", "server_ports", "servers",
	"override_address", "override_port", "nat_traversal_port", "tcp_fallback_port",
	"peers", "host", "obfs_host", "path", "service_name", "uri",
	"detour", "handshake_detour", "domain_resolver",
	"control_url", "management_url", "derp_map_url", "derp_region", "derp_servers",
	"disable_control_derp_servers", "derp_dialer", "relay_dialer", "wireguard_dialer",
	"relay_server_port", "relay_server_static_endpoints", "exit_node",
	"http_client", "realm",
	"plugin", "plugin_opts", "executable_path", "extra_args", "torrc", "data_directory",
	// what with
	"uuid", "alter_id", "username", "user", "userkey", "password", "psk",
	"private_key", "private_key_path", "private_key_passphrase",
	"pre_shared_key", "auth", "auth_str", "auth_key", "auth_group", "auth_methods",
	"setup_key", "state_directory", "token", "cookie", "authorization", "proxy-authorization",
	"identity", "local_id", "eap_tls", "form_entries", "csd", "hip", "tncc", "fortinet_host_check",
	"static_key", "static_key_path", "key_direction", "static_challenge", "static_challenge_echo",
	"external_auth_disabled", "password_authentication_disabled",
	"client_certificate", "client_certificate_path", "client_key", "client_key_path", "client_key_password",
	"mca_certificate", "mca_certificate_path", "mca_key", "mca_key_path", "mca_key_password",
	"control_wrap", "encryption",
	// what the node opens on this device
	"ssh_server",
	// how the server is checked
	"public_key", "server_public_key", "server_disco_key", "host_key", "host_key_algorithms", "remote_id",
	"insecure", "skip_cert_verify", "allow_insecure_crypto", "disable_sni", "sni", "server_name", "server_name_type",
	"certificate", "certificate_path", "certificate_sha256", "certificate_public_key_sha256",
	"certificate_authority", "certificate_authority_path", "certificate_profile", "system_trust_disabled",
	"peer_fingerprint", "crl_path", "remote_certificate_ku", "remote_certificate_eku", "remote_certificate_tls",
	"ns_certificate_type", "reality", "ech",
)

// fixedPaths are the fields whose name alone says too little.
var fixedPaths = foldedSet("tls.enabled", "obfs.type", "method")

// fixedTypePaths are the fields that mean this in one node type only.
var fixedTypePaths = map[string]map[string]bool{
	"hysteria":      foldedSet("obfs"),    // the password of the obfuscation; an object in hysteria2
	"masque":        foldedSet("profile"), // picks how the server is checked
	"masque-client": foldedSet("profile"),
}

func isFixed(typeName, path, name string) bool {
	path, name = foldKey(path), foldKey(name)
	return fixedNames[name] || fixedPaths[path] || fixedTypePaths[typeName][path]
}

// allowedPatch returns the part of patch that may be applied to target, the
// options of a node, and calls skip with the dotted path of every other field.
// Neither argument is changed.
//
// A value that is not an object replaces what is in its place or, being null,
// deletes it, so it is also skipped when that holds a fixed field: `"tls": null`
// takes the server name and the certificates along.
func allowedPatch(typeName string, target, patch map[string]any, skip func(field string)) map[string]any {
	var walk func(prefix string, target, patch map[string]any) map[string]any
	walk = func(prefix string, target, patch map[string]any) map[string]any {
		allowed := make(map[string]any, len(patch))
		keys := make([]string, 0, len(patch))
		for key := range patch {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			value := patch[key]
			// The options decoder ignores the case of the keys: "Server" is
			// "server", and goes into the patch as the node spells it.
			name, current := lookupKey(target, key)
			path := joinPath(prefix, key)
			if isFixed(typeName, path, key) {
				skip(path)
				continue
			}
			patchObject, isObject := value.(map[string]any)
			currentObject, currentIsObject := current.(map[string]any)
			if !isObject || current != nil && !currentIsObject {
				if foldKey(path) == foldKey("tls") || holdsFixed(typeName, path, current) || holdsFixed(typeName, path, value) {
					skip(path)
					continue
				}
				allowed[name] = value
				continue
			}
			nested := walk(path, currentObject, patchObject)
			if len(nested) > 0 || len(patchObject) == 0 {
				allowed[name] = nested
			}
		}
		return allowed
	}
	return walk("", target, patch)
}

// holdsFixed reports whether value, found at path, has a fixed field inside.
func holdsFixed(typeName, path string, value any) bool {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			childPath := joinPath(path, key)
			if isFixed(typeName, childPath, key) || holdsFixed(typeName, childPath, child) {
				return true
			}
		}
	case []any:
		for _, item := range typed {
			if holdsFixed(typeName, path, item) {
				return true
			}
		}
	}
	return false
}

func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

// lookupKey finds key in object regardless of case; an absent one keeps its
// spelling and has the value nil.
func lookupKey(object map[string]any, key string) (string, any) {
	if value, has := object[key]; has {
		return key, value
	}
	folded := foldKey(key)
	for name, value := range object {
		if foldKey(name) == folded {
			return name, value
		}
	}
	return key, nil
}

// foldKey is the case folding of the JSON decoder: every rune becomes the
// smallest one of those that differ from it in case only.
func foldKey(key string) string {
	return strings.Map(func(r rune) rune {
		for {
			next := unicode.SimpleFold(r)
			if next <= r {
				return next
			}
			r = next
		}
	}, key)
}

func foldedSet(names ...string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[foldKey(name)] = true
	}
	return set
}

// skippedFields collects the skipped fields per chain and node type, in order.
type skippedFields []skippedRewrite

type skippedRewrite struct {
	chain    string
	nodeType string
	fields   []string
}

func (s *skippedFields) add(chain, nodeType, field string) {
	index := slices.IndexFunc(*s, func(entry skippedRewrite) bool {
		return entry.chain == chain && entry.nodeType == nodeType
	})
	if index < 0 {
		index = len(*s)
		*s = append(*s, skippedRewrite{chain: chain, nodeType: nodeType})
	}
	if entry := &(*s)[index]; !slices.Contains(entry.fields, field) {
		entry.fields = append(entry.fields, field)
	}
}

// warnSkipped writes one line per chain and node type, without the values.
func (r *rewriter) warnSkipped() {
	if len(r.skipped) == 0 {
		return
	}
	factory := service.FromContext[log.Factory](r.ctx)
	if factory == nil {
		return
	}
	logger := factory.NewLogger("lx")
	for _, entry := range r.skipped {
		logger.Warn("chain ", entry.chain, ": rewrite[", entry.nodeType, "] does not change where a node connects, its credentials and the check of the server, skipped: ",
			strings.Join(entry.fields, ", "))
	}
}
