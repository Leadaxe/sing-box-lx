# TASKS — 009-WIRESOCK_MASQUERADE_PROFILES

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

## Decisions
- [x] Mechanism: **I1 CPS only** (S1–S4 is impossible against WARP; the submodule is not touched)
- [x] QUIC: **out-of-order fragmented QUIC Initial** (RFC 9001) with SNI=`id`
- [x] dns/stun/sip structures: port from WireSock `transform.rs`
- [x] `Ib`: chrome/firefox → uTLS browser ClientHello (real JA3); ""/curl → generic; build-tag split utls/stub

## Code
- [x] `option/wireguard_awg.go`: `Id/Ip/Ib string` (json `id`/`ip`/`ib`)
- [x] `transport/wireguard/masque_awg.go`: `masqueI1` dispatcher + validation + `cpsBuilder`
- [x] `validateMasqueDomain` (LDH, mirror of `is_valid_sni_hostname`) — security boundary
- [x] `normalizeMasqueBrowser` (chrome|firefox|curl; quic only)
- [x] DNS → EDNS OPT query (`masqueDNSQueryCPS`, QR=0, QTYPE HTTPS, QNAME from `Id`)
- [x] STUN → WebRTC Binding Request (`stun_request_awg.go`, FINGERPRINT + MESSAGE-INTEGRITY)
- [x] SIP → full INVITE (i1), `i2` empty (since 2026-10-09: `100 Trying` is the server's reply), no SDP, requires junk (`sip_invite_awg.go`: `newSIPDialog`/`masqueSIPInviteCPS`, PseudoGen names, `Id`/pseudo-host)
- [x] `transport/wireguard/quic_initial_awg.go`: varint, randomized frame plan (I1–I4) + `quicGenParams`, Initial assembly
- [x] `transport/wireguard/quic_clienthello_awg.go`: realistic TLS 1.3 ClientHello (SNI=`Id`)
- [x] `transport/wireguard/quic_crypto_awg.go`: HKDF / AES-128-GCM / header protection
- [x] `device_awg.go`: call `masqueI1` in `awgIpcLines`, substitute as `i1`

## Test
- [x] `masque_awg_test.go`: structural validity of dns/stun/sip by reverse parsing + validation
- [x] `quic_initial_awg_test.go`: reverse parsing of QUIC (decrypt, frame walk, reassembly, SNI)
- [x] QUIC §5 vectors: the AEAD tag matches (§5.1); chaos layout of 2–11 CRYPTO / 2–10 PING for `chrome`/`chrome-full`, flat for the rest;
      reassembly into a valid ClientHello, SNI=`id` (I4); size 1250/length 1232; DCID+random uniqueness
- [x] QUIC randomization: the layout is fresh per call, I1–I4 on every sample, the offsets differ; robustness knobs
- [x] a long valid domain (>77 chars) is generated without error (flex PADDING)
- [x] DNS: parses as an EDNS OPT query (QR=0, QTYPE HTTPS), QNAME=`Id`, RDLENGTH/OPTION-LENGTH to the end
- [x] STUN: parses as a Binding Request (0x0001), FINGERPRINT CRC-32 matches, USERNAME+MESSAGE-INTEGRITY are present
- [x] SIP: i1 INVITE (request line, required headers + To without a tag, `Content-Length: 0`, no SDP), i2 empty, names not hardcoded; empty id → pseudo-host
- [x] validation: conflict with I1, unknown ip/ib, empty id (quic only), ib without quic — errors
- [x] domain injection (CRLF/metacharacters) — rejected
- [x] `masque_cps_test.go`: a faithful replay of the CPS parser (mirror of `newObfChain`)
- [x] cross-check: the generated QUIC Initial is parsed by the production sniffer `common/sniff/quic.go`
      (SNI extracted, chromium classification)

## Acceptance (DoD)
- [x] `go build ./...` without tags — ok
- [x] `go build -tags "with_wireguard with_gvisor with_awg" ./cmd/sing-box` — ok
- [x] `go test -tags with_awg ./transport/wireguard/...` — green
- [x] `sing-box check` on id/ip/ib configs (quic/dns/stun/sip); conflict with i1 rejected; empty id for quic rejected
- [x] gating: id/ip/ib without `with_awg` → "awg support not built"
- [x] `gofmt -l` of lx files — empty

## Closure
- [x] adversarial review of the generators (workflow) — done, confirmed findings addressed
- [x] `docs-lx/lx-config.md` — id/ip/ib section (+ link to EXAMPLES.md)
- [x] `EXAMPLES.md` — how-to with examples (run through `sing-box check`)
- [x] `IMPLEMENTATION_REPORT.md`
- [x] Device result (LTE/WARP DPI): **only `quic` passes** (~340 ms); `dns`/`stun` — Timeout
      (the DPI cuts traffic to the WARP edge `:2408` as a protocol class; `quic` bypasses the destination check). `sip` — by analogy.
