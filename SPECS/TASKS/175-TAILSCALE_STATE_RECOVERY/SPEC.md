# SPEC: 175 — TAILSCALE_STATE_RECOVERY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [004-HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bugfix) — a change of upstream behavior without an option |
| Status | I (implemented) — the scope was approved by the AI PM with the owner's permission, 2026-12-07; released in `v1.14.7-lx.50`. Verified by the unit tests of `protocol/tailscale` and lx-ci. Not run on a live tailnet node or in the launcher |
| Branch | `lx` |
| Build tag | `with_tailscale` (like all of `protocol/tailscale`; on the 1.14 line `with_gvisor`); the logic is in `protocol/tailscale/start_failure_lx.go`, `// lx: SPEC 175` insertions in `endpoint.go`, `port.go`, `status.go`, `ping.go` |
| Source | Launcher 2.4.8: a corrupt `tailscaled.state` takes down the whole box; AI PM request 2026-12-07 |

## 1. Problem

A tailnet node keeps the device key and profile in `<state_directory>/tailscaled.state`. The file can get corrupted: a power failure truncated it, another process wrote to it, garbage got into it.

The file is one JSON object, a map of a name to a base64 value: `_machinekey`, `_profiles`, `_current-profile` and `profile-<id>` with the node key and the address of the control server. The 1.15 line reads the file of the 1.14 line: `sing-tailscale` keeps the name and the format (`submodules/sing-tailscale/internal/identity/state.go`) and writes it through a temporary file and a rename. Not checked on a live node with a file of the 1.14 line. An `ephemeral` node neither reads nor writes the file.

The client reads the file when it starts (`Client.Start`, on the 1.14 line `tsnet.Server.Start`). If the JSON does not parse, the start returns an error, the endpoint returns it from the start stage, and the whole box does not start. The user loses the entire VPN because of one tailnet node and does not see what to fix: the log has only `decode tailscaled state: invalid character …`.

The whole box is taken down in the same way by any other start error of the tailscale endpoint: the state directory cannot be created, no permission for the system TUN. A key the control server does not accept is not a start error: the node starts and waits for a login ([149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) §3).

## 2. Solution

### 2.1. A corrupt state file is set aside

At the PostStart stage, right after taking the lock of the directory (`tailscaled.state.lock`, upstream's since the slice of 2026-12-28), the endpoint reads `tailscaled.state` and parses it the same way as the client: into a map of strings to bytes. The client starts after that, at the same stage. Without the lock the file may belong to a core that has not closed yet: then the endpoint fails (§2.2) and the file is left alone. On the 1.14 line the check stands at the Initialize stage, because the `tailscale` certificate provider could bring the client up already at the Start stage.

| File | What the core does |
|---|---|
| no file | nothing: the client starts from a clean state itself |
| the file is empty | deletes it: the client does not start on an empty file. On the 1.14 line it is not touched, the client there starts on it |
| the file cannot be read (permissions, I/O error) | nothing: the client will show the error (§2.2). The device key is not lost because of a temporary read error |
| parses | nothing |
| does not parse | renames it to `tailscaled.state.corrupt-<unix>`, writes `WARN` |
| `null` | the same: the client accepts it into an empty map, and the first state write crashes the process |
| sealed by TPM (exactly the keys `key`, `nonce`, `data`) | the same as with a file that does not parse. It is the format of the official client: `sing-tailscale` would take it for a state without a login and write its own over it. On the 1.14 line it is not touched: the client there reads it |

If the name `.corrupt-<unix>` is taken, `-2`, `-3` and so on are appended to it. After the move the earlier set-aside copies (`tailscaled.state.corrupt-*`, files only) are deleted: one, the latest, remains — the owner's decision 2026-12-07. The earlier copies hold the keys of a registration that no longer exists. A copy that could not be deleted gives a `WARN` and stays; the start is not stopped by it.

The check looks at the outer map only. If the map parses and what is inside does not (`_profiles`, the current profile, the machine key), the file is not moved: the client returns the error, and the endpoint does not start by §2.2 until the file is deleted.

After the move the client starts without a registration. The node will appear in the tailnet again when it logs in: by `auth_key` from the config, if the key is still valid, otherwise by the login link. The `WARN` line:

```
the state in <dir>/tailscaled.state cannot be used (<cause>): moved to tailscaled.state.corrupt-<unix>; the node starts unregistered and needs a new login
```

The latest set-aside copy stays in the directory for analysis. The launcher deletes it together with the directory when it deletes the node.

### 2.2. A start error takes down only the endpoint

Any error of any start stage of the tailscale endpoint is no longer returned to the core:

1. The endpoint writes `ERROR`: at which stage and with which error it did not start, the rest works.
2. It closes its scope: removes what it managed to set up — the tunnel device with the system TUN, the SSH server, the client.
3. It skips the following stages.

The endpoint stays not started until the next box start. How this looks from outside:

| Input | Response |
|---|---|
| a connection and UDP through the endpoint | the error `Tailscale failed to start: <error>` (was `Tailscale is not ready yet`) |
| `IdleState` (`GroupItem.endpointState` in `GetOutbounds`, `SetEndpointEnabled`) | `failed` |
| the tailscale status stream and `TailscaleStatus()` | one status: `BackendState = "Failed"`, the error text in `Health` |
| ping, the switch, login, logout, exit node, sending Taildrop | refusal, as with a not started endpoint |
| the port of the endpoint for `tun` (addresses, MTU, packets) | no addresses, packets are refused with the same error |

Without these checks the status stream would show a node that never starts as one that has not started yet, and the `tun` inbound would reach for a device that does not exist: a panic takes down the whole process. The daemon subscribes to the status of every tailscale endpoint by itself.

The `tailscale` certificate provider starts nothing itself: it takes certificates from the client of the endpoint. While the endpoint is not started, `GetCertificate` answers `Tailscale is not ready yet`. On the 1.14 line the provider brought up the common client at its Start stage, and an error it got there was recorded as the failure of the endpoint.

Routes, the `tailscale` DNS server and groups that refer to the failed endpoint get a connection error and carry on, as with any dead node.

## 3. Limits

- Corruption of other files of the directory (the Tailnet Lock storage, the certificates, the SSH keys) is not handled: if the start fails because of it, that falls under §2.2.
- An error that happened to the endpoint after the start is not a start: its behavior does not change.
- A failed endpoint does not restart itself. The next attempt is the next box start (applying a config, a restart).
- `state_directory` is always a path to a directory. The state stores of the official client with a prefix (`kube:`, `arn:`, `tpmseal:`) do not exist in sing-box.

## 4. Tests

`protocol/tailscale/start_failure_lx_test.go`:

- `TestSetAsideCorruptState_LX` — on ten samples (intact, `{}`, truncated, garbage, whitespace, an array, a number instead of a string, bad base64, `null`, sealed by TPM) the corrupt ones are moved with the same content and one `WARN` line; the intact and the fresh one are not touched.
- `TestSetAsideCorruptStateLeavesMissingAndEmpty_LX` — a missing file is no error, an empty one is deleted without a `WARN`.
- `TestSetAsideCorruptStateKeepsLastCopy_LX` — a taken name gives `-3`, earlier copies are deleted, other files and a directory with a similar name are intact.
- `TestStartSetsAsideCorruptState_LX` — the endpoint moves a corrupt file once the directory is its own;
- `TestStateDirectoryInUseFailsEndpointOnly_LX` — a directory in use fails the endpoint alone, and the file is not touched.
- `TestStartFailureFailsEndpointOnly_LX` — the state directory cannot be created: none of the four stages returns an error, the scope is closed, `IdleState` = `failed`, the status and the status stream give `Failed` without a panic, ping, a connection, UDP and the switch are refused.
- `TestStateDirectoryCheckFailsEndpointOnly_LX` — the daemon's check of the state directory ([183](../183-LXD_FOREIGN_DIRS/SPEC.md) §4.3) fails the endpoint only, and the directory is not created.

On the 1.14 line `TestStateParseMatchesStore_LX` also compares the check with the real `ipn/store`. The reader of `sing-tailscale` is an internal package, and there is no such comparison on 1.15.

## 5. Merge cost

Insertions into upstream files: the `Start` header in `endpoint.go` (the body is renamed to `startStage`, upstream edits of the body merge without conflict), one error line each in `DialContext` and `ListenPacketWithDestination`, two fields in the struct; in `port.go` a check for a missing device in five methods and the error line in `WritePackets`; a block each in `status.go` and `ping.go`. Remove if upstream itself starts to survive a corrupt state and an endpoint failure.
