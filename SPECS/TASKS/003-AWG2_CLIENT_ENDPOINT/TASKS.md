# TASKS — 003-AWG2_CLIENT_ENDPOINT

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

## Dependency
- [x] Submodule `submodules/amneziawg-go` (pin a commit compatible with upstream wireguard-go) — done differently: not an amneziawg-go submodule, but the fork submodule `submodules/wireguard-go` (Leadaxe/wireguard-go = a 3-way merge of the amnezia obfuscation on top of sagernet/wireguard-go)
- [x] `// lx:` `replace` in `go.mod`; `go mod tidy`; a plain WG build without `with_awg` = upstream — `replace github.com/sagernet/wireguard-go => ./submodules/wireguard-go`
- [x] Compare the amneziawg-go API with `transport/wireguard`; on a mismatch — `patches/` — done differently: the API mismatch (sagernet additions `Send(offset)`, `InputPacket`, `conn`) was removed by the merged fork, `patches/` was not needed

## Options
- [x] `option/wireguard_awg.go`: `Jc,Jmin,Jmax,S1,S2,H1..H4` (int), `I1..I5` (string, case)
- [x] `// lx:` embed the AWG fields in `WireGuardEndpointOptions`
- [x] Without `with_awg` + AWG fields set → an explicit "awg not built" error

## Device
- [x] `transport/wireguard/device_awg.go` (`//go:build with_awg`): the config string `jc=/jmin=/jmax=/s1=/s2=/h1..h4=/i1..i5=`
- [x] `device_stub_awg.go` (`//go:build !with_awg`)
- [x] `// lx:` pass-through of the options in `protocol/wireguard/endpoint.go`
- [x] Wiring under the tag (`include/awg.go` or an edit of `include/wireguard.go`) — done differently: wiring through the build-tag files `transport/wireguard/device_awg.go`/`device_stub_awg.go`, `include/` was not touched

## Checks
- [x] `lx-test/config/awg2_basic.json` + `sing-box check`
- [x] Manual connection to an AmneziaWG 2.0 server (non-empty `Jc`, at least `I1`)
- [x] Build without the tag: plain WG ok; AWG fields → error
- [x] `go vet ./...`, tests of the affected packages — tests are in `transport/wireguard/device_awg_test.go`; there is no separate `go vet` entry in the report

## Closure
- [x] DoD checklist
- [x] IMPLEMENTATION_REPORT.md (record the submodule pin commit and the config string format)
- [x] Folder → `C` — done differently: the convention of the status in the folder name was cancelled
