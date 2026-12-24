module github.com/sagernet/sing-box

// lx: pion/dtls/v3 v3.1.16 (with pion/transport/v5 it pulls) is ahead of
// upstream/testing for GHSA-7c2r-jhm9-43vf (2026-12-01: signature scheme
// confusion in the DTLS handshake lets a peer impersonate the OpenConnect
// server) and GHSA-hhpj-h56m-9f2p, GHSA-cqhp-ggp7-58qj (2026-12-12:
// server-side session resumption bypasses, not reachable from the
// OpenConnect client). On a sync take upstream's pin once it is not older.
// lx: klauspost/compress v1.20.5 is ahead of upstream/testing for
// GHSA-fpmh-frq8-7rj8 (2026-12-12: a crafted zstd frame panics the decoder;
// utls decompresses the server certificate with it before verification).
// On a sync take upstream's pin once it is not older.
go 1.26.11

require (
	filippo.io/age v1.3.1
	github.com/caddyserver/certmagic v0.25.3-0.20260421143802-60d9d8b415d6
	github.com/caddyserver/zerossl v0.1.5
	github.com/coder/websocket v1.8.15
	github.com/creack/pty v1.1.24
	github.com/cretz/bine v0.2.0
	github.com/database64128/tfo-go/v2 v2.4.2
	github.com/dblohm7/wingoes v0.0.0-20260526185140-fb298caac7ca
	github.com/go-chi/chi/v5 v5.2.5
	github.com/go-chi/render v1.0.3
	github.com/godbus/dbus/v5 v5.2.2
	github.com/gofrs/uuid/v5 v5.5.1
	github.com/insomniacslk/dhcp v0.0.0-20260901064844-234b97448fae
	github.com/jsimonetti/rtnetlink v1.4.2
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
	github.com/sagernet/cronet-go v0.0.0-20261219121230-29b0a1b87e3e
	github.com/sagernet/cronet-go/all v0.0.0-20261219121230-29b0a1b87e3e
	github.com/sagernet/fswatch v0.1.3-0.20261206004412-0f3da2cc8c36
	github.com/sagernet/gliderssh v0.3.4-0.20261220033922-3c435f70482b
	github.com/sagernet/netlink v0.0.0-20261125120807-b006b90aa077
	github.com/sagernet/nftables v0.3.0-mod.4.0.20261114074246-0b310c3e010b
	github.com/sagernet/quic-go v0.66.0-sing-box-mod.1.0.20261130042949-65dfae751cb1
	github.com/sagernet/sing v0.9.7-0.20261221092956-36ef201ba833
	github.com/sagernet/sing-anytls v0.0.0-20261130041010-3d7db6ab4eb1
	github.com/sagernet/sing-cloudflared v0.1.4-0.20261222102955-90d26f53df6a
	github.com/sagernet/sing-ikev2 v0.0.0-20261222092754-9048c43ef92e
	github.com/sagernet/sing-mux v0.3.10-0.20261223024355-29cb9368ad34
	github.com/sagernet/sing-netbird v0.0.0-20261224114524-a860c75bc845
	github.com/sagernet/sing-openconnect v0.1.1-0.20261220134724-1a09e4663452
	github.com/sagernet/sing-openvpn v0.1.1-0.20261217042010-ab47cee6201b
	github.com/sagernet/sing-quic v0.7.2-0.20261223024356-8f876198ea59
	github.com/sagernet/sing-shadowsocks v0.2.9-0.20261222105445-c2a6315dad87
	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261222105445-5a07ac6276e6
	github.com/sagernet/sing-shadowtls v0.2.2-0.20261130041900-48a23e99c5db
	github.com/sagernet/sing-snell v0.0.0-20261222102955-6be4ed9421fb
	github.com/sagernet/sing-sstp v0.0.0-20261222094048-e0309992b8c5
	github.com/sagernet/sing-tailscale v0.0.0-20261224114521-7521a19e3e83
	github.com/sagernet/sing-tun v0.9.7-0.20261222125858-302c4921e72c
	github.com/sagernet/sing-usbip v0.0.0-20261221003954-546702904739
	github.com/sagernet/sing-vmess v0.2.9-0.20261223024356-cfd88b812f47
	github.com/sagernet/sing-wireguard v0.0.0-20261224114454-d60b035e83bc
	github.com/sagernet/smux v1.5.50-sing-box-mod.1
	github.com/sagernet/wireguard-go v0.0.8-0.20261213132850-1f513125c8ed // lx: tests only, see the replace below
	github.com/sagernet/ws v0.0.0-20231204124109-acfe8907c854
	github.com/spf13/cobra v1.10.2
	github.com/stretchr/testify v1.12.1
	github.com/tailscale/go-winio v0.0.0-20231025203758-c4f33415bf55
	github.com/vishvananda/netns v0.0.5
	go.uber.org/zap v1.27.1
	go4.org/netipx v0.0.0-20260823151212-3075585bcbeb
	golang.org/x/crypto v0.59.0
	golang.org/x/exp v0.0.0-20261124000051-d6646c509b6d
	golang.org/x/mod v0.43.0
	golang.org/x/net v0.63.0
	golang.org/x/sync v0.25.0
	golang.org/x/sys v0.50.0
	golang.org/x/term v0.48.0
	golang.org/x/text v0.44.0
	golang.zx2c4.com/wireguard/wgctrl v0.0.0-20241231184526-a9ab2273dd10
	golang.zx2c4.com/wireguard/windows v1.0.1
	google.golang.org/grpc v1.85.0
	google.golang.org/protobuf v1.36.12
	howett.net/plist v1.0.1
	lukechampine.com/blake3 v1.3.0
)

require (
	filippo.io/bigmod v0.1.0 // indirect
	filippo.io/edwards25519 v1.2.0 // indirect
	filippo.io/hpke v0.4.0 // indirect
	github.com/RyuaNerin/go-krypto v1.3.0 // indirect
	github.com/ajg/form v1.5.1 // indirect
	github.com/anchore/go-lzo v0.1.0 // indirect
	github.com/andybalholm/brotli v1.1.0 // indirect
	github.com/anmitsu/go-shlex v0.0.0-20200514113438-38f4b401e2be // indirect
	github.com/cenkalti/backoff/v4 v4.3.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.2.0 // indirect
	github.com/coreos/go-oidc/v3 v3.17.0 // indirect
	github.com/database64128/netx-go v0.1.1 // indirect
	github.com/dgrijalva/jwt-go/v4 v4.0.0-preview1 // indirect
	github.com/dgryski/go-camellia v0.0.0-20191119043421-69a8a13fb23d // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/florianl/go-nfqueue/v2 v2.1.0 // indirect
	github.com/flynn/noise v1.1.0 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/fxamacker/cbor/v2 v2.9.3 // indirect
	github.com/gaissmai/bart v0.29.0 // indirect
	github.com/go-jose/go-jose/v4 v4.1.4 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/gobwas/httphead v0.1.0 // indirect
	github.com/gobwas/pool v0.2.1 // indirect
	github.com/google/btree v1.1.3 // indirect
	github.com/google/certificate-transparency-go v1.3.2 // indirect
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/google/go-querystring v1.1.0 // indirect
	github.com/google/gopacket v1.1.19 // indirect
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
	github.com/kr/pretty v0.3.0 // indirect
	github.com/libp2p/go-nat v1.0.1-0.20250821073202-01afc089f138 // indirect
	github.com/libp2p/go-netroute v0.2.1 // indirect
	github.com/mdlayher/socket v0.7.0 // indirect
	github.com/philhofer/fwd v1.2.0 // indirect
	github.com/pierrec/lz4/v4 v4.1.26 // indirect
	github.com/pion/dtls/v3 v3.1.16 // indirect
	github.com/pion/logging v0.2.4 // indirect
	github.com/pion/transport/v5 v5.0.0 // indirect
	github.com/quic-go/qpack v0.6.0 // indirect
	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261219120536-6931229edef8 // indirect
	github.com/sagernet/gvisor v0.0.0-20260727.0-sing-box-mod.1 // indirect
	github.com/sagernet/sing-ffi v0.1.0-beta.6 // indirect
	github.com/smallstep/pkcs7 v0.1.1 // indirect
	github.com/spf13/pflag v1.0.10 // indirect
	github.com/tjfoc/gmsm v1.4.1 // indirect
	github.com/u-root/uio v0.0.0-20240224005618-d2acac8f3701 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	github.com/zeebo/blake3 v0.2.4 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.uber.org/zap/exp v0.3.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	golang.org/x/tools v0.53.0 // indirect
	golang.zx2c4.com/wintun v0.0.0-20230126152724-0fa3db229ce2 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260817212433-ac3dfec99bb1 // indirect
	zombiezen.com/go/capnproto2 v2.18.2+incompatible // indirect
)

// lx:begin awg-reference (SPECS/TASKS/155)
// Tests only: our fork of wireguard-go, the AmneziaWG implementation the 1.14
// line ships, is the peer the AmneziaWG layer of transport/wireguard is tested
// against. No package of the build imports it: WireGuard itself is
// sing-wireguard since 1.15.0-beta.6. The submodule stays at the last commit of
// the fork's lx-1.15 branch.
replace github.com/sagernet/wireguard-go => ./submodules/wireguard-go

// lx:end awg-reference

// lx:begin sing-wireguard-fork (SPECS/TASKS/155)
// Fork of sing-wireguard (branch lx-1.15) based on the go.mod revision. All of
// AmneziaWG that a layer around the module can do is in transport/wireguard; the
// fork has only what cannot be done from outside: the timings of AWG 3.x, MACs
// over the type word of the wire, a handshake that keeps the session (WARP's
// refusal, SPEC 195), a response told from data, a socket of one address family
// (SPEC 069). Local-path replace, same scheme as sing-tun.
replace github.com/sagernet/sing-wireguard => ./submodules/sing-wireguard

// lx:end sing-wireguard-fork

// lx:begin sing-tailscale-fork (SPECS/TASKS/155)
// Fork of sing-tailscale (branch lx-1.15) based on the go.mod revision: the path
// and the last handshake of a peer and the health warnings (SPEC 115), a login
// with a new key without a restart (SPEC 149), a hook on a received Taildrop file
// (SPEC 181). Local-path replace, same scheme as sing-tun.
replace github.com/sagernet/sing-tailscale => ./submodules/sing-tailscale

// lx:end sing-tailscale-fork

// lx:begin singtun-selfheal (SPECS/TASKS/040)
// Fork of sing-tun (branch lx-1.15) based on upstream 302c4921e72c (the go.mod
// revision, upstream testing at v1.15.0-beta.3), plus our patches. SPEC 040:
// system-stack acceptLoop self-heal — on an
// unexpected Accept error the listener is logged (errno names the killer) and
// recreated instead of the loop silently dying forever (every new TCP → instant
// RST until a VPN restart; LxBox §047). Also (SPECS/TASKS/173): auto-redirect puts the rp_filter
// values it zeroed back on close (redirect_rpfilter_linux.go). Also
// (SPECS/TASKS/186): a half-closed spliced connection of the go stack is closed
// after 2 minutes without a byte (stack_go_splice_idle.go). Also
// (SPECS/TASKS/205): the zero window probes of the go stack end when nobody
// answers them (stack_go_persist_lx.go). Local-path replace.
replace github.com/sagernet/sing-tun => ./submodules/sing-tun

// lx:end singtun-selfheal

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
// as the other submodules; the module path is unchanged so the linknames keep
// resolving.
replace github.com/metacubex/utls => ./submodules/utls

// lx:end utls-firefox148

tool github.com/sagernet/sing-ffi/cmd/sing-ffi
