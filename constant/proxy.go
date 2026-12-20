package constant

const (
	TypeTun                = "tun"
	TypeRedirect           = "redirect"
	TypeTProxy             = "tproxy"
	TypeDirect             = "direct"
	TypeBridge             = "bridge"
	TypeBlock              = "block"
	TypeDNS                = "dns"
	TypeSOCKS              = "socks"
	TypeHTTP               = "http"
	TypeMixed              = "mixed"
	TypeShadowsocks        = "shadowsocks"
	TypeSnell              = "snell"
	TypeVMess              = "vmess"
	TypeTrojan             = "trojan"
	TypeNaive              = "naive"
	TypeWireGuard          = "wireguard"
	TypeHysteria           = "hysteria"
	TypeTor                = "tor"
	TypeSSH                = "ssh"
	TypeShadowTLS          = "shadowtls"
	TypeAnyTLS             = "anytls"
	TypeShadowsocksR       = "shadowsocksr"
	TypeVLESS              = "vless"
	TypeTUIC               = "tuic"
	TypeHysteria2          = "hysteria2"
	TypeIKEv2Client        = "ikev2-client"
	TypeIKEv2Server        = "ikev2-server"
	TypeSSTPClient         = "sstp-client"
	TypeSSTPServer         = "sstp-server"
	TypeOpenConnect        = "openconnect"
	TypeOpenVPNClient      = "openvpn-client"
	TypeOpenVPNServer      = "openvpn-server"
	TypeMASQUE             = "masque" // lx: the fork's own MASQUE outbound, next to masque-client
	TypeMASQUEClient       = "masque-client"
	TypeMASQUEServer       = "masque-server"
	TypeTailscale          = "tailscale"
	TypeTailcat            = "tailcat"
	TypeCloudflared        = "cloudflared"
	TypeDERP               = "derp"
	TypeResolved           = "resolved"
	TypeSSMAPI             = "ssm-api"
	TypeAPI                = "api"
	TypeCCM                = "ccm"
	TypeOCM                = "ocm"
	TypeOOMKiller          = "oom-killer"
	TypeUSBIPServer        = "usbip-server"
	TypeUSBIPClient        = "usbip-client"
	TypeHysteriaRealm      = "hysteria-realm"
	TypeACME               = "acme"
	TypeCloudflareOriginCA = "cloudflare-origin-ca"
	// lx:begin trusttunnel
	TypeTrustTunnel = "trusttunnel"
	// lx:end trusttunnel
)

const (
	TypeSelector = "selector"
	TypeURLTest  = "urltest"
)

// lx: SPEC 019 — URLTest balancing mode (urltest "mode" option).
const (
	URLTestModeFastest  = "fastest"  // default — the lowest-delay node, as upstream; tolerance: false holds it until it fails (SPEC 116)
	URLTestModeBalancer = "balancer" // rotate over a fixed-size pool of live nodes
	URLTestModeFailover = "failover" // lx: SPEC 168 — the first live member in the order of the list
	// lx: SPEC 168 — the former names of fastest and balancer, accepted with a warning.
	URLTestModeLeastTest  = "least_test"
	URLTestModeRoundRobin = "round_robin"
)

// lx: SPEC 019 — balancer.sticky_hash key components.
const (
	URLTestStickyProcess    = "process"
	URLTestStickyDomain     = "domain"
	URLTestStickyBaseDomain = "base_domain"
	URLTestStickySourceIP   = "source_ip"
	URLTestStickyDestIP     = "dest_ip"
	URLTestStickyDestPort   = "dest_port"
	// URLTestStickyChain joins components into a chain within one element of the list:
	// the element takes the first non-empty value, left to right.
	URLTestStickyChain = "|"
	// URLTestStickyNone explicitly disables stickiness: sticky_hash: ["none"]. A bare [] cannot
	// be used because the config decoder (badjson.UnmarshallExcludedContext) re-marshals the
	// struct and collapses an empty array to nil, which is indistinguishable from "omitted" —
	// so an explicit sentinel is required. Omitted → the default list (newBalancer).
	URLTestStickyNone = "none"
)

// lx: SPEC 019 — default rotation pool size when balancer.pool is unset.
const DefaultURLTestPool = 3

func ProxyDisplayName(proxyType string) string {
	switch proxyType {
	case TypeTun:
		return "TUN"
	case TypeRedirect:
		return "Redirect"
	case TypeTProxy:
		return "TProxy"
	case TypeDirect:
		return "Direct"
	case TypeBridge:
		return "Bridge"
	case TypeBlock:
		return "Block"
	case TypeDNS:
		return "DNS"
	case TypeSOCKS:
		return "SOCKS"
	case TypeHTTP:
		return "HTTP"
	case TypeMixed:
		return "Mixed"
	case TypeShadowsocks:
		return "Shadowsocks"
	case TypeSnell:
		return "Snell"
	case TypeVMess:
		return "VMess"
	case TypeTrojan:
		return "Trojan"
	case TypeNaive:
		return "Naive"
	case TypeWireGuard:
		return "WireGuard"
	case TypeHysteria:
		return "Hysteria"
	case TypeTor:
		return "Tor"
	case TypeSSH:
		return "SSH"
	case TypeShadowTLS:
		return "ShadowTLS"
	case TypeShadowsocksR:
		return "ShadowsocksR"
	case TypeVLESS:
		return "VLESS"
	case TypeTUIC:
		return "TUIC"
	case TypeHysteria2:
		return "Hysteria2"
	case TypeAnyTLS:
		return "AnyTLS"
	case TypeIKEv2Client:
		return VPNIKEv2 + " Client"
	case TypeIKEv2Server:
		return VPNIKEv2 + " Server"
	case TypeSSTPClient:
		return VPNSSTP + " Client"
	case TypeSSTPServer:
		return VPNSSTP + " Server"
	case TypeOpenConnect:
		return VPNOpenConnect
	case TypeOpenVPNClient:
		return VPNOpenVPN + " Client"
	case TypeOpenVPNServer:
		return VPNOpenVPN + " Server"
	case TypeMASQUE: // lx
		return "MASQUE"
	case TypeMASQUEClient:
		return "MASQUE Client"
	case TypeMASQUEServer:
		return "MASQUE Server"
	case TypeTailscale:
		return "Tailscale"
	case TypeTailcat:
		return "Tailcat"
	case TypeCloudflared:
		return "Cloudflared"
	case TypeSelector:
		return "Selector"
	case TypeURLTest:
		return "URLTest"
	// lx:begin chain
	case TypeChain:
		return "Chain"
	// lx:end chain
	// lx:begin trusttunnel
	case TypeTrustTunnel:
		return "TrustTunnel"
	// lx:end trusttunnel
	default:
		return "Unknown"
	}
}
