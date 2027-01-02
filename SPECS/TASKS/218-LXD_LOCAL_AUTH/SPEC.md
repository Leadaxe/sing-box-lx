# SPEC: 218 — LXD_LOCAL_AUTH

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — stricter checks between the daemon and the programs of its host |
| Status | I (implemented) — in releases since `v1.14.12-lx.65` and `v1.15.0-lx.1-rc.18`; checked on Linux and Windows runners ([HISTORY.md](HISTORY.md)) |
| Build tag | `with_lxd` |
| Related | [057](../057-LXD_MTLS_SERVICE/SPEC.md) (certificates and the operator secret), [129](../129-LXD_UPDATE/SPEC.md) (`lxd update`), [180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) (the forms of `daemon.json`) |

## 1. The host's own commands know the daemon by its certificate

It concerns `lxd client add`, `list` and `remove`, the invite at the end of `--service=install` and `lxd update`, on every system and for a service of any scope.

1. With `api.tls` the command compares the certificate that answers with `server_cert.pem` of the state directory it took `daemon.json` from: the one of `--state-dir` or the found one. The request goes out only after a match.
2. The file is read again for every connection. The daemon makes it before it opens the port, at the first start and after `--purge` too, so a command that waits for the start gets its answer by the usual retries.
3. No file, no right to read it, a damaged file or another certificate is an error that names the file and what to do. `client` commands print it at once, `install` after its 15 s, `lxd update` in the line `core status unknown`; the update is not rolled back for it.

Without `api.tls` there is no certificate, and the commands work as before.

## 2. A daemon with mTLS always has an operator secret

1. At the start with `api.tls: true` and an empty or missing `api.secret` the daemon makes a secret, 32 random bytes in hex, and writes it into `daemon.json`. The log gets one line without the value.
2. Nothing else in the file changes: the other bytes, the form (sections or the old flat one), the owner. The mode stays, except that other users lose access. On Windows the access comes from the directory, as for the other files of the daemon.
3. If the file cannot be written, the secret holds in memory until the next start, with a `WARN`. Launchers are not affected, their credential is the certificate. The `client` commands do not work until the file has a secret.
4. `lxd update` reads the secret again for every question to the restarted daemon.
5. The Linux recipe takes the secret from the first of `openssl`, `od` and `hexdump` the host has. Without 64 hex digits it says so and writes no `daemon.json`; the enable command runs only when the file is there.

## 3. Without a secret and mTLS the channel serves programs only

With `api.tls: false` and an empty `api.secret`, as in a run without `daemon.json`, both planes answer `403` to:

- a request with an `Origin` header: browsers add it, programs do not;
- a request whose `Host` is a name other than `localhost` and the names in `api.listen`. Any IP address passes, IPv4 or IPv6, with a port or without: a client may come through a port forward or Tailscale.

Programs of the host work without a secret as before. The start on a LAN address without TLS is not refused, by the owner's decision. With a secret the check is off: the secret decides.

The Clash API is not concerned: it listens on its own port.

## 4. Windows: install takes only its own data folder

1. `<ProgramData>\sing-box-lxd` is the service's own when Administrators, SYSTEM or TrustedInstaller own it and no other account may write into it. Every earlier version of install made it so, from Git Bash too, where only `state\` and `logs\` inside went to the account. Such a folder is kept with its clients, secret and last good config and brought to the norm as before ([103](../103-LXD_WINDOWS_SERVICE/SPEC.md) §2.3).
2. Any other folder, file or junction under that name is renamed in one step to `sing-box-lxd.foreign-<unix time>` beside it. It is not read, and its owner and rights are not changed. The new folder gets its owner and rights when it is created.
3. If the rename fails, for example because a program holds a file inside, install refuses and changes nothing.
4. The person sees one line: where the old folder is and that the launcher has to be paired again. The sidecar has it as the warning `state_dir_moved_aside`. The launcher shows the text of a code it does not know as it is.
5. `--service=copy` does the same. `--purge` does not delete the folders moved aside.
