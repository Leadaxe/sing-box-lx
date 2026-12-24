module github.com/sagernet/sing-box

// lx: x/net v0.62.0, x/crypto v0.58.0 and grpc v1.83.2 (with the x/* modules
// they pull) are ahead of upstream/stable for security fixes (2026-11-02:
// HTTP/2 server DoS, html quadratic parse, ssh channel deadlocks). On a sync
// take upstream's pins once they are not older. The main builds use
// go.version; the macOS 10.13 and Win7 legs use upstream's patched Go.
// lx: pion/dtls/v3 v3.1.16 (with pion/transport/v5 and testify v1.12.1 it
// pulls) is ahead of upstream/stable for GHSA-7c2r-jhm9-43vf (2026-12-01:
// signature scheme confusion in the DTLS handshake lets a peer impersonate
// the OpenConnect server) and GHSA-hhpj-h56m-9f2p, GHSA-cqhp-ggp7-58qj
// (2026-12-12: server-side session resumption bypasses, not reachable from
// the OpenConnect client). On a sync take upstream's pin once it is not older.
// lx: klauspost/compress v1.20.5 is ahead of upstream/stable for
// GHSA-fpmh-frq8-7rj8 (2026-12-12: a crafted zstd frame panics the decoder;
// utls decompresses the server certificate with it before verification).
// On a sync take upstream's pin once it is not older.
go 1.26.0

require (
	filippo.io/age v1.3.1
	github.com/anytls/sing-anytls v0.0.11
	github.com/caddyserver/certmagic v0.25.3-0.20260421143802-60d9d8b415d6
	github.com/caddyserver/zerossl v0.1.5
	github.com/coder/websocket v1.8.14
	github.com/creack/pty v1.1.24
	github.com/cretz/bine v0.2.0
	github.com/database64128/tfo-go/v2 v2.4.2
	github.com/dblohm7/wingoes v0.0.0-20240119213807-a09d6be7affa
	github.com/go-chi/chi/v5 v5.2.5
	github.com/go-chi/render v1.0.3
	github.com/godbus/dbus/v5 v5.2.2
	github.com/gofrs/uuid/v5 v5.5.1
	github.com/insomniacslk/dhcp v0.0.0-20260220084031-5adc3eb26f91
	github.com/jsimonetti/rtnetlink v1.4.1
	github.com/libdns/acmedns v0.5.0
	github.com/libdns/alidns v1.0.6
	github.com/libdns/cloudflare v0.2.2
	github.com/libdns/libdns v1.1.1
	github.com/logrusorgru/aurora v2.0.3+incompatible
	github.com/mattn/go-runewidth v0.0.27
	github.com/mdlayher/netlink v1.11.2
	github.com/metacubex/utls v1.9.0-alpha.1
	github.com/mholt/acmez/v3 v3.1.6
	github.com/miekg/dns v1.1.72
	github.com/oschwald/maxminddb-golang v1.13.1
	github.com/pkg/sftp v1.13.10
	github.com/sagernet/asc-go v0.0.0-20260914163356-9e3d45a797c1
	github.com/sagernet/bbolt v0.0.0-20261124060517-2ab7bd6d2bff
	github.com/sagernet/cors v1.2.1
	github.com/sagernet/cronet-go v0.0.0-20261126083600-ccefd17767e7
	github.com/sagernet/cronet-go/all v0.0.0-20261126083600-ccefd17767e7
	github.com/sagernet/fswatch v0.1.3-0.20261206004412-0f3da2cc8c36
	github.com/sagernet/gliderssh v0.3.4-0.20261220033922-3c435f70482b
	github.com/sagernet/gomobile v0.1.12
	github.com/sagernet/gvisor v0.0.0-20260727.0-sing-box-mod.1
	github.com/sagernet/netlink v0.0.0-20261125120807-b006b90aa077
	github.com/sagernet/nftables v0.3.0-mod.4.0.20261114074246-0b310c3e010b
	github.com/sagernet/quic-go v0.61.0-sing-box-mod.16
	github.com/sagernet/sing v0.9.7-0.20261215065025-7151e5119da6
	github.com/sagernet/sing-cloudflared v0.1.4-0.20261215151234-52a3a5dde868
	github.com/sagernet/sing-mux v0.3.10-0.20261222105445-e0956bd0503b
	github.com/sagernet/sing-openconnect v0.1.1-0.20261219010209-89c742e08215
	github.com/sagernet/sing-openvpn v0.1.1-0.20261215040643-541f0c235023
	github.com/sagernet/sing-quic v0.7.2-0.20261222105445-4e091c605615
	github.com/sagernet/sing-shadowsocks v0.2.9-0.20261222105445-c2a6315dad87
	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261222105445-5a07ac6276e6
	github.com/sagernet/sing-shadowtls v0.2.2-0.20261130041900-48a23e99c5db
	github.com/sagernet/sing-snell v0.0.0-20261130040758-408285b2f496
	github.com/sagernet/sing-tun v0.9.7-0.20261215065133-72d5a0b1f096
	github.com/sagernet/sing-usbip v0.0.0-20261215065319-9b98aa2e5327
	github.com/sagernet/sing-vmess v0.2.9-0.20261222105445-389585b06e6f
	github.com/sagernet/smux v1.5.50-sing-box-mod.1
	github.com/sagernet/tailscale v1.102.1-sing-box-1.14-mod.5.0.20261224081547-4fb5ace8dccd
	github.com/sagernet/wireguard-go v0.0.8-0.20261213132849-e688beddfd07
	github.com/sagernet/ws v0.0.0-20231204124109-acfe8907c854
	github.com/spf13/cobra v1.10.2
	github.com/stretchr/testify v1.12.1
	github.com/tailscale/go-winio v0.0.0-20231025203758-c4f33415bf55
	github.com/vishvananda/netns v0.0.5
	go.uber.org/zap v1.27.1
	go4.org/netipx v0.0.0-20231129151722-fdeea329fbba
	golang.org/x/crypto v0.58.0
	golang.org/x/exp v0.0.0-20260410095643-746e56fc9e2f
	golang.org/x/mod v0.41.0
	golang.org/x/net v0.62.0
	golang.org/x/sync v0.24.0
	golang.org/x/sys v0.49.0
	golang.org/x/term v0.47.0
	golang.org/x/text v0.43.0
	golang.zx2c4.com/wireguard/wgctrl v0.0.0-20241231184526-a9ab2273dd10
	google.golang.org/grpc v1.83.2
	google.golang.org/protobuf v1.36.11
	howett.net/plist v1.0.1
	lukechampine.com/blake3 v1.3.0
)

require (
	filippo.io/edwards25519 v1.2.0 // indirect
	filippo.io/hpke v0.4.0 // indirect
	github.com/RyuaNerin/go-krypto v1.3.0 // indirect
	github.com/ajg/form v1.5.1 // indirect
	github.com/akutz/memconn v0.1.0 // indirect
	github.com/alexbrainman/sspi v0.0.0-20231016080023-1a75b4708caa // indirect
	github.com/anchore/go-lzo v0.1.0 // indirect
	github.com/andybalholm/brotli v1.1.0 // indirect
	github.com/anmitsu/go-shlex v0.0.0-20200514113438-38f4b401e2be // indirect
	github.com/axiomhq/hyperloglog v0.0.0-20240319100328-84253e514e02 // indirect
	github.com/cenkalti/backoff/v4 v4.3.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.2.0 // indirect
	github.com/coreos/go-iptables v0.7.1-0.20240112124308-65c67c9f46e6 // indirect
	github.com/coreos/go-oidc/v3 v3.17.0 // indirect
	github.com/database64128/netx-go v0.1.1 // indirect
	github.com/dgrijalva/jwt-go/v4 v4.0.0-preview1 // indirect
	github.com/dgryski/go-camellia v0.0.0-20191119043421-69a8a13fb23d // indirect
	github.com/dgryski/go-metro v0.0.0-20180109044635-280f6062b5bc // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/florianl/go-nfqueue/v2 v2.1.0 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/fxamacker/cbor/v2 v2.9.0 // indirect
	github.com/gaissmai/bart v0.26.1 // indirect
	github.com/go-jose/go-jose/v4 v4.1.4 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/go4org/hashtriemap v0.0.0-20251130024219-545ba229f689 // indirect
	github.com/gobwas/httphead v0.1.0 // indirect
	github.com/gobwas/pool v0.2.1 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/google/btree v1.1.3 // indirect
	github.com/google/certificate-transparency-go v1.3.2 // indirect
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/google/go-querystring v1.1.0 // indirect
	github.com/google/gopacket v1.1.19 // indirect
	github.com/google/nftables v0.2.1-0.20240414091927-5e242ec57806 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/hashicorp/yamux v0.1.2 // indirect
	github.com/hdevalence/ed25519consensus v0.2.0 // indirect
	github.com/huin/goupnp v1.3.0 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/jackpal/go-nat-pmp v1.0.2 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/klauspost/cpuid/v2 v2.3.0 // indirect
	github.com/koron/go-ssdp v0.0.4 // indirect
	github.com/kr/fs v0.1.0 // indirect
	github.com/libp2p/go-nat v1.0.1-0.20250821073202-01afc089f138 // indirect
	github.com/libp2p/go-netroute v0.2.1 // indirect
	github.com/mdlayher/socket v0.6.0 // indirect
	github.com/mitchellh/go-ps v1.0.0 // indirect
	github.com/philhofer/fwd v1.2.0 // indirect
	github.com/pierrec/lz4/v4 v4.1.26 // indirect
	github.com/pion/dtls/v3 v3.1.16 // indirect
	github.com/pion/logging v0.2.4 // indirect
	github.com/pion/transport/v5 v5.0.0 // indirect
	github.com/pires/go-proxyproto v0.8.1 // indirect
	github.com/quic-go/qpack v0.6.0 // indirect
	github.com/safchain/ethtool v0.3.0 // indirect
	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect
	github.com/smallstep/pkcs7 v0.1.1 // indirect
	github.com/spf13/pflag v1.0.10 // indirect
	github.com/tailscale/certstore v0.1.1-0.20260409135935-3638fb84b77d // indirect
	github.com/tailscale/hujson v0.0.0-20260302212456-ecc657c15afd // indirect
	github.com/tailscale/netlink v1.1.1-0.20240822203006-4d49adab4de7 // indirect
	github.com/tailscale/peercred v0.0.0-20250107143737-35a0c7bd7edc // indirect
	github.com/tailscale/web-client-prebuilt v0.0.0-20250124233751-d4cd19a26976 // indirect
	github.com/tjfoc/gmsm v1.4.1 // indirect
	github.com/u-root/uio v0.0.0-20240224005618-d2acac8f3701 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	github.com/zeebo/blake3 v0.2.4 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.uber.org/zap/exp v0.3.0 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	go4.org/mem v0.0.0-20240501181205-ae6ca9944745 // indirect
	golang.org/x/oauth2 v0.36.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	golang.org/x/tools v0.51.0 // indirect
	golang.zx2c4.com/wintun v0.0.0-20230126152724-0fa3db229ce2 // indirect
	golang.zx2c4.com/wireguard/windows v0.5.3 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260526163538-3dc84a4a5aaa // indirect
	zombiezen.com/go/capnproto2 v2.18.2+incompatible // indirect
)

// lx:begin awg
// AmneziaWG 2.0: swap the WireGuard implementation for our merged fork
// (sagernet/wireguard-go base + AmneziaWG obfuscation grafted via 3-way merge),
// which understands the obfuscation IpcSet keys (jc/jmin/jmax/s1/s2/s3/s4/h1..h4/i1..i5)
// while keeping the sagernet device/tun contract sing-box relies on (Send(offset),
// InputPacket, conn reserved/control) and neutralizes the 8-byte encapsulating
// headroom (MessageEncapsulatingTransportSize=0) so obfuscation composes cleanly.
// Local-path replace for iteration; switch to a pinned Leadaxe/wireguard-go commit
// for CI/release once validated against a live AWG server. See SPECS/TASKS/003.
replace github.com/sagernet/wireguard-go => ./submodules/wireguard-go

// lx:end awg

// lx:begin singtun-selfheal (SPECS/TASKS/040)
// Fork of sing-tun merged with upstream 72d5a0b1f096 (the go.mod revision, kept
// current by merging the stable pin) plus the three post-base fixes cherry-picked from sagernet/main (2ce8e08, ac90f98,
// a95f1ae), with a single-file patch: system-stack acceptLoop self-heal — on an
// unexpected Accept error the listener is logged (errno names the killer) and
// recreated instead of the loop silently dying forever (every new TCP → instant
// RST until a VPN restart; LxBox §047). Also (SPECS/TASKS/173): auto-redirect puts the rp_filter
// values it zeroed back on close (redirect_rpfilter_linux.go). Local-path
// replace, same scheme as wireguard-go.
replace github.com/sagernet/sing-tun => ./submodules/sing-tun

// lx:end singtun-selfheal

// lx:begin gvisor-handshake-guard (SPECS/TASKS/048)
// Snapshot fork of sagernet/gvisor at the pinned v0.0.0-20260727.0-sing-box-mod.1
// with a single-file patch: nil-guard on ep.h in handleConnecting. performHandshake
// zeroes ep.h and releases ep.mu before ep.Close() changes the state, so a segment
// arriving in that window reaches ep.h.processSegments() on a nil handshake and
// panics the whole process (device crash bundle, 1.14.0-lx.19-rc.3). Our lazy-mode
// sing-tun widens the window by driving CreateEndpoint from the sniffer.
// Snapshot without history on purpose: upstream carries 1.45 GB of it, the delta is
// one function, and every CI job clones this. Local-path replace, same scheme as
// wireguard-go/sing-tun.
replace github.com/sagernet/gvisor => ./submodules/gvisor

// lx:end gvisor-handshake-guard

// lx:begin utls-firefox148 (SPECS/TASKS/086)
// Fork of metacubex/utls at the pinned v1.9.0-alpha.1 (the exact `require` above, identical
// to upstream's pin) plus five commits. Since v1.9.0-alpha.1 metacubex itself carries
// HelloFirefox_148 with the reuse of one classical X25519 key between the hybrid and the
// classical key_share entries and HelloSafari_26_3 (SPECS/TASKS/086, 087), so those are no
// longer ours. What stays: the cherry-pick of refraction-networking/utls 6ebdceb (the
// HelloChrome_155 preset and the trust_anchors extension, SPECS/TASKS/118) with three of
// ours around it — the ML-DSA signature scheme codepoints only (no ML-DSA handshake
// support, that needs Go 1.27), the dropped ML-DSA handshake test, and HelloChrome_Auto
// kept at Chrome 133: Chrome 155 is opt-in under the `chrome_155` fingerprint name
// (common/tls/utls_client.go). The fifth, ours, is a new file u_conn_release_lx.go:
// UConn.ReleaseHandshakeState drops the ClientHelloSpec and ECH context after a TLS 1.3
// handshake (SPECS/TASKS/122). The primary source can't be used directly: metacubex/utls
// carries the REALITY server and the go:linkname exports common/badtls and common/ktls
// stand on, and metacubex itself takes no external PRs. Local-path replace, same scheme
// as the other three submodules; the module path is unchanged so the linknames keep
// resolving.
replace github.com/metacubex/utls => ./submodules/utls

// lx:end utls-firefox148

// lx:begin sing-quic-order (SPECS/TASKS/193)
// Fork of sagernet/sing-quic merged with the pinned 4e091c605615 (the exact `require` above,
// identical to upstream's pin) plus two commits: the hysteria2 client dispatches received
// QUIC datagrams on the reader goroutine instead of a goroutine per datagram (Grey0808,
// sing-box-lx#97, offered upstream as SagerNet/sing-quic#28), and the same for the tuic and
// hysteria clients. Before, packets of one UDP burst reached the session queue in scheduler
// order: on loopback ~3/4 of 900-byte packets in bursts of five arrived out of order. The
// servers already dispatch in order. Upstream carries the same fix since 1a2916e, which is
// in this pin: the fork now adds only the order tests and can be dropped (SPECS/TASKS/193).
// Local-path replace, same scheme as the other four submodules.
replace github.com/sagernet/sing-quic => ./submodules/sing-quic

// lx:end sing-quic-order
