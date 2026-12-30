package chain

import (
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/service"
)

// lx: SPEC 220, ALGORITHM П5 — what the rewrite of a chain leaves alone.

func TestAllowedPatch(t *testing.T) {
	const vless = `{"server":"a.example","server_port":443,"uuid":"u","flow":"xtls-rprx-vision",
		"tls":{"enabled":true,"server_name":"a.example","utls":{"enabled":true,"fingerprint":"chrome"}},
		"transport":{"type":"ws","path":"/a","headers":{"Host":"a.example","User-Agent":"x"}},
		"multiplex":{"enabled":true}}`
	for name, testCase := range map[string]struct {
		nodeType, target, patch, allowed string
		skipped                          []string
	}{
		"open fields": {
			"vless", vless,
			`{"connect_timeout":"5s","multiplex":{"enabled":false},"tls":{"alpn":["h2"],"utls":{"fingerprint":"firefox"}}}`,
			`{"connect_timeout":"5s","multiplex":{"enabled":false},"tls":{"alpn":["h2"],"utls":{"fingerprint":"firefox"}}}`, nil,
		},
		"the corpus of the launcher": {"vless", vless, `{"flow":null}`, `{"flow":null}`, nil},
		"where and what with": {
			"vless", vless, `{"server":"b","server_port":1,"uuid":"v","flow":""}`, `{"flow":""}`,
			[]string{"server", "server_port", "uuid"},
		},
		"null deletes, so it is a change too": {
			"vless", vless, `{"server":null,"tls":{"server_name":null,"alpn":null}}`, `{"tls":{"alpn":null}}`,
			[]string{"server", "tls.server_name"},
		},
		"the check of the server": {
			"vless", vless,
			`{"tls":{"enabled":false,"insecure":true,"disable_sni":true,"certificate":["x"],"certificate_sha256":"x","reality":{"enabled":false},"ech":null,"max_version":"1.2"}}`,
			`{"tls":{"max_version":"1.2"}}`,
			[]string{"tls.certificate", "tls.certificate_sha256", "tls.disable_sni", "tls.ech", "tls.enabled", "tls.insecure", "tls.reality"},
		},
		"an object with fixed fields is not replaced": {
			"vless", vless, `{"tls":null,"transport":null,"multiplex":null}`, `{"multiplex":null}`,
			[]string{"tls", "transport"},
		},
		"nothing left of an object": {"vless", vless, `{"tls":{"insecure":true}}`, `{}`, []string{"tls.insecure"}},
		"tls of a node without it": {
			"vless", `{"server":"a"}`, `{"tls":{"insecure":true,"alpn":["h2"]}}`, `{"tls":{"alpn":["h2"]}}`,
			[]string{"tls.insecure"},
		},
		"transport": {
			"vless", vless, `{"transport":{"path":"/b","max_early_data":2048,"headers":{"host":"b","User-Agent":"y"}}}`,
			`{"transport":{"headers":{"User-Agent":"y"},"max_early_data":2048}}`,
			[]string{"transport.headers.host", "transport.path"},
		},
		"the case of the keys": {
			"vless", vless, `{"Server":"b","TLS":{"Insecure":true,"ALPN":["h2"]},"\u017ferver_port":1}`, `{"tls":{"ALPN":["h2"]}}`,
			[]string{"Server", "TLS.Insecure", "\u017ferver_port"},
		},
		"wireguard": {
			"wireguard", `{"mtu":1420,"private_key":"k","peers":[{"address":"1.2.3.4","port":1,"public_key":"p"}]}`,
			`{"mtu":1300,"jc":4,"s1":20,"peers":[],"private_key":null}`, `{"jc":4,"mtu":1300,"s1":20}`,
			[]string{"peers", "private_key"},
		},
		"hysteria2 obfs": {
			"hysteria2", `{"obfs":{"type":"gecko","password":"x"}}`,
			`{"obfs":{"password":"y","min_packet_size":600},"server_ports":["1:2"],"hop_interval":"30s"}`,
			`{"hop_interval":"30s","obfs":{"min_packet_size":600}}`, []string{"obfs.password", "server_ports"},
		},
		"hysteria2 obfs off": {"hysteria2", `{"obfs":{"type":"gecko","password":"x"}}`, `{"obfs":null}`, `{}`, []string{"obfs"}},
		"hysteria obfs":      {"hysteria", `{"obfs":"x"}`, `{"obfs":"y","up_mbps":10}`, `{"up_mbps":10}`, []string{"obfs"}},
	} {
		t.Run(name, func(t *testing.T) {
			target, patch := object(t, testCase.target), object(t, testCase.patch)
			var skipped []string
			allowed := allowedPatch(testCase.nodeType, target, patch, func(field string) { skipped = append(skipped, field) })
			slices.Sort(skipped)
			slices.Sort(testCase.skipped)
			if !slices.Equal(skipped, testCase.skipped) {
				t.Errorf("skipped %v, want %v", skipped, testCase.skipped)
			}
			if want := object(t, testCase.allowed); !reflect.DeepEqual(allowed, want) {
				t.Errorf("allowed %v, want %v", allowed, want)
			}
			if !reflect.DeepEqual(target, object(t, testCase.target)) || !reflect.DeepEqual(patch, object(t, testCase.patch)) {
				t.Error("the arguments were changed")
			}
		})
	}
}

func object(t *testing.T, content string) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(content), &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

type warnFactory struct {
	log.Factory
	lines *[]string
}

func (f warnFactory) NewLogger(string) log.ContextLogger {
	return warnLogger{f.Factory.NewLogger(""), f.lines}
}

type warnLogger struct {
	log.ContextLogger
	lines *[]string
}

func (l warnLogger) Warn(args ...any) { *l.lines = append(*l.lines, F.ToString(args...)) }

// The config loads, the open part is applied, one line names the rest once
// however many nodes there are.
func TestRewriteП5SkippedFields(t *testing.T) {
	s := newStand(t)
	var lines []string
	s.ctx = service.ContextWith[log.Factory](s.ctx, warnFactory{log.NewNOPFactory(), &lines})
	s.fake("in")
	for _, tag := range []string{"exit1", "exit2"} {
		s.fake(tag).TLS = &option.OutboundTLSOptions{Enabled: true, ServerName: tag}
	}
	s.selector("group", "exit1", "exit2")
	s.chain("virt", "in", "group").Rewrite = option.ChainRewrite{typeFake: map[string]any{
		"name": "new",
		"tls":  map[string]any{"server_name": "secret.example", "insecure": true, "max_version": "1.2"},
	}}
	s.mustRewrite()
	if len(lines) != 1 || !strings.Contains(lines[0], "chain virt: rewrite[fake]") ||
		!strings.HasSuffix(lines[0], "skipped: tls.insecure, tls.server_name") || strings.Contains(lines[0], "secret") {
		t.Fatalf("warnings %q", lines)
	}
	for _, item := range s.options.Outbounds {
		if fake, isFake := item.Options.(*fakeOptions); isFake && item.Tag != "in" {
			if fake.Name != "new" || fake.TLS.ServerName != item.Tag || fake.TLS.Insecure || fake.TLS.MaxVersion != "1.2" {
				t.Errorf("%s: name %q tls %+v", item.Tag, fake.Name, fake.TLS)
			}
		}
	}
	for _, change := range s.changes["exit1"] {
		if change.Field == "tls.server_name" || change.Field == "tls.insecure" {
			t.Errorf("change %+v", change)
		}
	}
}

// suspectField is what the name of an address, a credential or a check looks
// like. openFields are the names that look so and are open to the rewrite. A
// new option of a node that looks like one has to be put in either list.
var (
	suspectField = regexp.MustCompile(`server|port|key|cert|pass|user|auth|token|secret|insecure|sni|url|uri|uuid|host|peer|detour|resolver|realm|path|fingerprint`)
	openFields   = []string{
		"transport", "reported_os", "user_agent", "local_hostname", "hostname", // no address
		"protect_path", "disable_path_mtu_discovery", "listen_port", "dtls_local_port", "bind_address_no_port", // the local side
		"tcp_multi_path", "rekey_after_time", "rekey_timeout", "security",
		"peer_address", "peer_address_ipv6", // of the tunnel itself
		"tls.utls.fingerprint", "header_protection_key", // the look of the traffic
		"session_key", "seq_key", "uplink_data_key", "x_padding_key", // names of parameters
		"server_max_header_bytes", "sc_stream_up_server_secs", // no effect on the client
		"authenticated_length", "auth_retry", "insecure_concurrency", "handshake_detour_warmup",
	}
)

// A chain does not turn on what a node opens on this device.
func TestRewriteLeavesSSHServer(t *testing.T) {
	var skipped []string
	allowed := allowedPatch("tailscale", map[string]any{"hostname": "a"},
		map[string]any{"hostname": "b", "ssh_server": map[string]any{"enabled": true}, "SSH_Server": true},
		func(field string) { skipped = append(skipped, field) })
	if len(allowed) != 1 || allowed["hostname"] != "b" || !slices.Equal(skipped, []string{"SSH_Server", "ssh_server"}) {
		t.Fatalf("allowed %v, skipped %q", allowed, skipped)
	}
}

func TestRewriteFieldsClassified(t *testing.T) {
	for nodeType, options := range nodeOptions() {
		for _, value := range options {
			checkFields(t, nodeType, "", reflect.TypeOf(value))
		}
	}
}

func checkFields(t *testing.T, nodeType, prefix string, structType reflect.Type) {
	for structType.Kind() == reflect.Pointer || structType.Kind() == reflect.Slice {
		structType = structType.Elem()
	}
	if structType.Kind() != reflect.Struct || !strings.HasSuffix(structType.PkgPath(), "/sing-box/option") {
		return
	}
	for i := range structType.NumField() {
		field := structType.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			if field.Anonymous {
				checkFields(t, nodeType, prefix, field.Type)
			}
			continue
		}
		path := joinPath(prefix, name)
		if isFixed(nodeType, path, name) {
			continue
		}
		if suspectField.MatchString(name) && !slices.Contains(openFields, name) && !slices.Contains(openFields, path) {
			t.Errorf("%s: %s is neither fixed nor open", nodeType, path)
		}
		checkFields(t, nodeType, path, field.Type)
	}
}

// nodeOptions are the options of every type a chain can take over.
func nodeOptions() map[string][]any {
	types := map[string][]any{
		"anytls":         {option.AnyTLSOutboundOptions{}},
		"http":           {option.HTTPOutboundOptions{}},
		"hysteria":       {option.HysteriaOutboundOptions{}},
		"hysteria2":      {option.Hysteria2OutboundOptions{}},
		"naive":          {option.NaiveOutboundOptions{}},
		"openconnect":    {option.OpenConnectEndpointOptions{}},
		"openvpn-client": {option.OpenVPNClientEndpointOptions{}},
		"shadowsocks":    {option.ShadowsocksOutboundOptions{}},
		"shadowtls":      {option.ShadowTLSOutboundOptions{}},
		"snell":          {option.SnellOutboundOptions{}, option.SnellObfsClientOptions{}, option.SnellV6Options{}},
		"socks":          {option.SOCKSOutboundOptions{}},
		"ssh":            {option.SSHOutboundOptions{}},
		"tailscale":      {option.TailscaleEndpointOptions{}},
		"tor":            {option.TorOutboundOptions{}},
		"trojan":         {option.TrojanOutboundOptions{}},
		"trusttunnel":    {option.TrustTunnelOutboundOptions{}},
		"tuic":           {option.TUICOutboundOptions{}},
		"vless":          {option.VLESSOutboundOptions{}},
		"vmess":          {option.VMessOutboundOptions{}},
		"wireguard":      {option.WireGuardEndpointOptions{}},
		"transport": {
			option.V2RayHTTPOptions{}, option.V2RayWebsocketOptions{}, option.V2RayGRPCOptions{},
			option.V2RayHTTPUpgradeOptions{}, option.V2RayXHTTPOptions{},
		},
	}
	for nodeType, options := range nodeOptionsOfLine() {
		types[nodeType] = options
	}
	return types
}
