package constant

const (
	ProtocolTLS            = "tls"
	ProtocolHTTP           = "http"
	ProtocolQUIC           = "quic"
	ProtocolDNS            = "dns"
	ProtocolSTUN           = "stun"
	ProtocolWireGuard      = "wireguard"
	ProtocolTailscaleDisco = "tailscale-disco"
	ProtocolBitTorrent     = "bittorrent"
	ProtocolDTLS           = "dtls"
	ProtocolSSH            = "ssh"
	ProtocolRDP            = "rdp"
	ProtocolNTP            = "ntp"
	// lx:begin sniff-lx
	ProtocolOpenVPN = "openvpn" // SPEC 079
	ProtocolIKE     = "ike"     // SPEC 079 — IKEv2 / IKEv1 (ISAKMP)
	ProtocolSIP     = "sip"     // SPEC 079
	ProtocolDHT     = "dht"     // SPEC 222 — Mainline DHT (KRPC over BEP 5)
	// lx:end sniff-lx
)

const (
	ClientChromium  = "chromium"
	ClientSafari    = "safari"
	ClientFirefox   = "firefox"
	ClientQUICGo    = "quic-go"
	ClientTailscale = "tailscale"
	ClientUnknown   = "unknown"
)
