# SPEC: 063 — LXD_RESOURCE_STORE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — a second payload of the admin plane: a REST CRUD over the file resources (`.srs` rule-sets, geo databases) that the config references |
| Status | C (complete) — in the tree, units green (`go test -tags with_lxd ./lxd/`), the binary is built with `make -f Makefile.lx lx-build`, an end-to-end demo on macOS was run live (a compiled `.srs` → PUT → apply `type:local` → 409 guard → release → delete → sanitization) |
| Branch | `lx` |
| Base | `25f82921a` |
| Related | [SPEC 056](../056-LXD_APPLY_ROLLBACK/SPEC.md) (apply/rollback/store), [SPEC 057](../057-LXD_MTLS_SERVICE/SPEC.md) (mTLS pin, operator routes), [FEATURE 014](../../FEATURES/014-LXD_DAEMON/FEATURE.md) |

**Touches:** the `lxd/` package — a new file `resources.go` (the resource store) +
routes in [lxd/admin.go](../../../lxd/admin.go); it reuses `store.writeAtomic`
from [lxd/store.go](../../../lxd/store.go) and `contentSHA` from
[lxd/apply.go](../../../lxd/apply.go). The reference guard reads `activeContent` and
last-good through `controller`. Upstream files are not touched.

## Contents

- [Why](#why)
- [Design](#design)
- [Out of scope](#out-of-scope)
- [Acceptance](#acceptance)

## Why

A config references external files — compiled `.srs` rule-sets (`type: local`,
`format: binary`), geo databases — while the admin plane accepted only the config
body (`POST /admin/apply`, one JSON string). The files had to be put around the
daemon (scp/rsync straight into `state_dir`), although the setup is meant to be
managed from outside through one channel.

`type: remote` (the core itself pulls by URL) does not fit: the source of truth for
resources is the operator outside, not a public HTTP host. For their own `.srs` they
would have to keep an intermediate web server.

A second delivery channel is needed: upload a resource by name, ask "what is there and with
what hash", get the path for the config. The hash is mandatory — the client uses it to diff
before uploading and does not upload what the daemon already has.

## Design

**Addressing by name, the hash is version metadata.** A resource is put under a stable
name: the path = `<resources_dir>/<name>`, always one. The operator writes `path`
into the config once, then only re-uploads the content under the same name.
`sha256` is returned in every response — the client compares locally and uploads only
what changed. (Model B per the owner's discussion: named from outside, not
content-addressed.)

**`path` in the response is absolute.** Every response that has `path` returns an absolute path equal to `<resources_dir>/<name>`, where
`resources_dir` is the absolute folder that `GET /admin/info` returns: `resources.dir` of `daemon.json`, by
default `<state_dir>/resources` ([SPEC 180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) §3). The client copies it into the config as is and does not build the path itself —
the same principle "clients use it instead of hard-coding the daemon's paths" that
is already in `handleInfo`. Absoluteness is mandatory: `type: local, path:`
resolves a relative path from the cwd of the core process, and a relative `path` would break
the config under a different cwd. The owner's decision: absolute only.

**Endpoints** (the same authentication as the other admin routes: mTLS pin, or
Bearer in dev/loopback — registered on the main `mux`, not on the operator
loopback-only one; the launcher must reach them over the network):

| Endpoint | Semantics |
|---|---|
| `GET /admin/resources` | list: `[{name, sha256, size, path}]` — the client takes it all at once, diffs hashes |
| `PUT /admin/resources/{name}` | upload/overwrite; the body = raw bytes; response `{name, sha256, size, path}`; a busy name (referenced by the active or last-good config): a rule set `.srs`/`.json` is replaced after a check, with the previous copy kept until the core confirms; an unfit one — **422**, other files — **409** (guard B2, [SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.md)) |
| `GET /admin/resources/{name}` | metadata of one name `{name, sha256, size, path}`; 404 if absent |
| `GET /admin/resources/{name}/content` | download the raw bytes (check/backup); `Content-Type: application/octet-stream`; 404 if absent |
| `DELETE /admin/resources/{name}` | delete; **409** if `name` is referenced by the active or last-good config; 404 if absent |

**The client cycle:**

```
GET /admin/resources          → list with hashes
  ▼ (the client compares locally)
PUT /admin/resources/{name}   → only for new/changed ones
  ▼
POST /admin/apply             → a config where path points to <resources_dir>/<name>
```

**Reference guard (B2) — integrity instead of atomicity.** The named store is mutable:
overwriting a name destroys the previous version. If `PUT`/`DELETE` were allowed for
a name referenced by the active or last-good config, the core's rollback would bring
back a mismatched state: the config text would roll back, while the `.srs` under the
name is already a different one. So
`PUT` and `DELETE` for a "busy" name are rejected with **409**. The usual order
of operations is kept: a resource is uploaded first, then referenced;
to replace a busy resource — first `apply` a config without that reference, then
touch the file.

The exception is a rule set ([SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.md)):
`PUT` of a busy `.srs`/`.json` is allowed if the core can load it; otherwise
**422**, the file is untouched. The previous bytes are kept until the core confirms the new ones
(re-reads on the fly or starts with them), and are returned on a failed start.

- "Busy" = a substring occurrence of `/<last component of resources_dir>/<name>` or
  `/resources/<name>` in `controller.activeContent` **or** in last-good from
  `store.LoadLastGood()`; a `type: local` rule-set whose path has `{tag}` is expanded per tag.
  On macOS and Windows the case of letters does not count: the files there do not tell it apart.
  Separators are normalized to `/` before comparison: a Windows path in the config text
  is written as `\\resources\\<name>` ([SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.md)).
  A cheap text check; it is conservative: a false "busy" gives an extra
  409, while a false "free" would break the rollback.
- The check is serialized by the same `applyAccess` mutex as apply: the race
  "apply references ↔ DELETE deletes" is excluded.

**The store.** A `resourceStore` in `resources_dir`, `0o700`. Writing is
through the existing `store.writeAtomic` (tmp + fsync + rename): overwriting
is atomic, a crash leaves no torn version. `sha256` is through `contentSHA`.

**Names — sanitization.** `{name}` must be a safe base name: no
path separators, no `..`, no leading dot, non-empty, a reasonable length limit.
Any traversal (`../`, an absolute path) — **400**, a file is never written
outside the folder.

**Body limit** — as for apply (`applyBodyLimit`, 32 MiB) or a separate constant;
`.srs`/geo databases can be larger than a config — estimate from the real geoip/geosite.

## Out of scope

- Versioning of resources / shadow hashes / rollback of the `.srs` themselves
  (variant B3) — rejected by the owner in favor of B2. Rolling back resources is the
  operator's concern (re-upload the previous `.srs`).
- Automatic GC of orphaned resources — deletion only by an explicit `DELETE`.
- Uploading resources inside `apply` itself in one bundle request — separate
  channels (`PUT` the resources, then `apply` the config).
- `type: remote` management — orthogonal, the core pulls it itself.

## Acceptance

- [x] `PUT` of a new name → 200 `{name, sha256, size, path}`; the file lies in
  `<resources_dir>/<name>`, sha256 matches the body.
  (`TestResourcePutThenStatThenContent`, `TestResourceStorePutStatReadDelete`)
- [x] `path` in all responses is absolute and equals `<resources_dir>/<name>`
  (matches `GET /admin/info` → `resources_dir`).
  (`TestResourcePutThenStatThenContent`, `TestResourceListEndpoint`)
- [x] `GET /admin/resources` lists what was uploaded with correct hashes/sizes.
  (`TestResourceListEndpoint`, `TestResourceStoreListSortedSkipsTempAndMissing`)
- [x] `GET /admin/resources/{name}` returns the metadata; `.../content` returns bytes
  identical to those uploaded; absence → 404.
  (`TestResourcePutThenStatThenContent`, `TestResourceStatNotFound`)
- [x] `apply` of a config with `type: local, path: <resources_dir>/<name>` →
  the core sees the file, validation passes. (Live on macOS: an `.srs` from
  `rule-set compile`, apply → `applied:true`, `status:started`; release, delete and
  traversal-400 were checked on a live daemon)
- [x] `DELETE` of any and `PUT` of a non-rule-set for a name referenced by the active
  OR last-good config → 409; the file is untouched. `PUT` of a rule set — [SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.md).
  (`TestResourcePutConflictWhenReferenced`, `TestResourceDeleteConflictWhenReferenced`,
  `TestResourceReferencedByActiveConfig`, `TestResourceReferencedByLastGood`,
  `TestResourceReferencedInConfiguredDir`, `TestResourceReferencedIgnoresCaseWhereFilesDo`)
- [x] `PUT`/`DELETE` for a free name → success.
  (`TestResourceDeleteFreeNameSucceeds`, `TestResourcePutThenStatThenContent`)
- [x] Sanitization: `PUT /admin/resources/../evil`, an absolute path, an empty name →
  400; nothing is written outside `resources/`.
  (`TestResourcePutRejectsBadName`, `TestResourceNameSanitization`; it was checked that
  Go 1.25 ServeMux decodes `%2F`→`/`, the sanitization catches a slash in the name)
- [x] Overwriting an existing free name is atomic (writeAtomic); the hash
  is updated. (`TestResourceStoreOverwriteUpdatesHash`)
- [x] The `resources_test.go` units are green. An end-to-end demo on macOS live (upload
  `.srs`, reference it from the config, apply, diff the hash) is done.
