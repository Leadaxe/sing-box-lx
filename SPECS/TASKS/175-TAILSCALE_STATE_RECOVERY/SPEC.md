# SPEC: 175 — TAILSCALE_STATE_RECOVERY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [004-HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bugfix) — a change of upstream behavior without an option |
| Status | I (implemented) — the scope was approved by the AI PM with the owner's permission, 2026-12-07; released in `v1.14.7-lx.50`. Verified by the unit tests of `protocol/tailscale` and lx-ci. Not run on a live tailnet node or in the launcher |
| Branch | `lx` |
| Build tag | `with_gvisor` (like all of `protocol/tailscale`); the logic is in `protocol/tailscale/start_failure_lx.go`, `// lx: SPEC 175` insertions in `endpoint.go`, `status.go`, `ping.go`, `certificate_provider.go` |
| Source | Launcher 2.4.8: a corrupt `tailscaled.state` takes down the whole box; AI PM request 2026-12-07 |

## 1. Problem

A tailnet node keeps the device key and profile in `<state_directory>/tailscaled.state`. The file can get corrupted: a power failure truncated it, another process wrote to it, garbage got into it.

Upstream reads the file in `tsnet.Server.Start` (`ipn/store`, `NewFileStore`). If the JSON does not parse, `Start` returns an error, the endpoint returns it from the start stage, and the whole box does not start. The user loses the entire VPN because of one tailnet node and does not see what to fix: the log has only `invalid character …`.

The whole box is taken down in the same way by any other start error of the tailscale endpoint: the state directory cannot be created, no permission for the system TUN, the coordinator did not accept the key at start.

## 2. Solution

### 2.1. A corrupt state file is set aside

At the Initialize stage, right after creating the directory, the endpoint reads `tailscaled.state` and parses it the same way as `NewFileStore`: into `map[ipn.StateKey][]byte`. The check goes before everything that can start tsnet. tsnet remembers its first error, so a late check would cure nothing.

| File | What the core does |
|---|---|
| no file, the file is empty | nothing: tsnet will start from a clean state itself |
| the file cannot be read (permissions, I/O error) | nothing: tsnet will show the error. The device key is not lost because of a temporary read error |
| parses | nothing |
| does not parse | renames it to `tailscaled.state.corrupt-<unix>`, writes `WARN` |
| `null` | the same: `NewFileStore` accepts it into an empty map, and the first state write crashes the process |
| sealed by TPM (exactly the keys `key`, `nonce`, `data`) | nothing: this is not corruption, the file is carried by `ipn/store` |

If the name `.corrupt-<unix>` is taken, `-2`, `-3` and so on are appended to it. After the move the earlier set-aside copies (`tailscaled.state.corrupt-*`, files only) are deleted: one, the latest, remains — the owner's decision 2026-12-07. The earlier copies hold the keys of a registration that no longer exists. A copy that could not be deleted gives a `WARN` and stays; the start is not stopped by it.

After the move tsnet starts without a registration. The node will appear in the tailnet again when it logs in: by `auth_key` from the config, if the key is still valid, otherwise by the login link. The `WARN` line:

```
the state in <dir>/tailscaled.state does not parse (<parse error>): moved to tailscaled.state.corrupt-<unix>; the node starts unregistered and needs a new login
```

The latest set-aside copy stays in the directory for analysis. The launcher deletes it together with the directory when it deletes the node.

### 2.2. A start error takes down only the endpoint

Any error of any start stage of the tailscale endpoint is no longer returned to the core:

1. The endpoint writes `ERROR`: at which stage and with which error it did not start, the rest works.
2. It closes its scope: removes what it managed to set up — the system TUN, the netns hooks, the tsnet server.
3. It skips the following stages.

The endpoint stays not started until the next box start. How this looks from outside:

| Input | Response |
|---|---|
| a connection and UDP through the endpoint | the error `Tailscale failed to start: <error>` (was `Tailscale is not ready yet`) |
| `IdleState` (`GroupItem.endpointState` in `GetOutbounds`, `SetEndpointEnabled`) | `failed` |
| the tailscale status stream and `TailscaleStatus()` | one status: `BackendState = "Failed"`, the error text in `Health` |
| ping, the switch, login, logout, exit node, sending Taildrop | refusal, as with a not started endpoint |

Without these checks the status stream would reach for a tsnet server that was never started, and a panic would take down the whole process. The daemon subscribes to the status of every tailscale endpoint by itself.

The `tailscale` certificate provider takes the tsnet client at the first request for a certificate. With a failed endpoint `GetCertificate` answers the same error, `Tailscale failed to start: <error>`.

The `detour` of the endpoint counts in the start order: the node Tailscale goes through starts first. If there is no such node, or it depends on this endpoint itself (through a group, for example), the dependency is left out with a `WARN` that names the endpoint and the `detour`. The box starts, and the endpoint works as it would without the order.

Routes, the `tailscale` DNS server and groups that refer to the failed endpoint get a connection error and carry on, as with any dead node.

## 3. Limits

- Corruption of other files of the directory (`tailscaled.log.conf`, the DERP cache) is not handled: tsnet recreates them or fails itself, and that falls under §2.2.
- An error that happened to the endpoint after the start is not a start: its behavior does not change.
- A failed endpoint does not restart itself. The next attempt is the next box start (applying a config, a restart).
- State stores with a prefix (`kube:`, `arn:`, `tpmseal:`) are not used in sing-box: `state_directory` is always a path to a directory.

## 4. Tests

`protocol/tailscale/start_failure_lx_test.go`:

- `TestStateParseMatchesStore_LX` — on ten samples (intact, `{}`, truncated, garbage, whitespace, an array, a number instead of a string, bad base64, `null`, sealed by TPM) the check deems corrupt exactly what the real `ipn/store.New` fails on; `null` and TPM are the stated exceptions.
- `TestSetAsideCorruptState_LX` — a corrupt file is moved with the same content, one `WARN` line, after the move `ipn/store.New` in the same directory starts; an intact one is not touched.
- `TestSetAsideCorruptStateLeavesMissingAndEmpty_LX` — a missing file and an empty file are not touched.
- `TestSetAsideCorruptStateKeepsLastCopy_LX` — a taken name gives `-3`, earlier copies are deleted, other files and a directory with a similar name are intact.
- `TestStartSetsAsideCorruptState_LX` — the Initialize stage of the real `Endpoint.Start` moves a corrupt file.
- `TestStartFailureFailsEndpointOnly_LX` — the state directory cannot be created: none of the four stages returns an error, the scope is closed, `IdleState` = `failed`, the status and the status stream give `Failed` without a panic, ping, a connection, UDP and the switch are refused.

## 5. Merge cost

Insertions into upstream files: the `Start` header in `endpoint.go` (the body is renamed to `startStage`, upstream edits of the body merge without conflict), one error line each in `DialContext` and `listenPacketWithAddress`, two fields in the struct, a block each in `status.go`, `ping.go`, `certificate_provider.go`. Remove if upstream itself starts to survive a corrupt state and an endpoint failure.
