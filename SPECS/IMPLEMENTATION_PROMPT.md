# IMPLEMENTATION_PROMPT — sing-box-lx

> 🌐 Русская версия: **[IMPLEMENTATION_PROMPT.ru.md](IMPLEMENTATION_PROMPT.ru.md)**.

Rules for implementing tasks. Apply them together with [CONSTITUTION.md](CONSTITUTION.md) and the SPEC/PLAN/TASKS of the specific task.

---

## 1. Philosophy

You are not building "yet another sing-box". You are building a delta over upstream. A good delta is one that can be moved onto a new tag in 10 minutes a month from now. So: fewer touched upstream lines > a nice abstraction; a new file > an edit to an existing one; a build tag > unconditional code.

---

## 2. Definition of Done

A task is closed when:

1. **A build without tags** = upstream behavior:
   `go build ./...` — OK, the features are absent.
2. **A build with tags** includes the features:
   `make -f Makefile.lx lx-build` — the single source of truth for the tag set
   (`make -f Makefile.lx lx-print-tags`) and for the mandatory `-checklinkname=0` in ldflags.

   > ⚠️ The full set (with `badlinkname`) links on the toolchain pinned in `go.version`, but only with
   > `-checklinkname=0`. A plain `go build -tags ...` without it fails to link: build with `lx-build`,
   > which passes the flag.

3. `go vet ./...` and `go test ./...` are green (at least for the affected packages).
4. `./sing-box check -c <test-config>` accepts a config with the new feature (xhttp transport / awg endpoint).
5. All edits to upstream files are wrapped in `// lx:begin <feat>` / `// lx:end <feat>` and live in separate commits.
6. **TASKS.md** reflects the facts (`[x]`), and **IMPLEMENTATION_REPORT.md** is filled in.
7. The task status (SPEC.md header + Roadmap in SPECS/README.md) is set to **C** at acceptance.

---

## 3. Git discipline

### 3.1 Branches
- `lx` — the working and release branch (default). Sync with upstream is a manual merge of `upstream/stable` (see §3.3); `lx` is never force-pushed.
- Feature branches from `lx`: `lx-specNNN-<short>` (examples from history: `lx-spec020-idle-suspend`, `lx-spec022-audit-fixes`, `lx-xhttp-streamone`) — merged into `lx` the usual way.

### 3.2 Commits
- Format: `<prefix>: <what> (SPEC NNN)`, in English. The prefix:
  - the package, as upstream does, for an edit inside it — `route: early pass tests of lx.fast_fail (SPEC 187)`;
  - `lx(<feature>):` for the code of a fork feature — `lx(xhttp): match configured header names without regard to case`;
  - `fix(lx):` for a fix, `docs(lx):` for documentation and specs, `ci(lx):` for CI.
- **Atomic by zone:** edits to upstream files (dispatcher, options, constants, go.mod) go in separate commits from new code. That way, in a merge conflict, it is clear exactly what changed and where.
- Commit order in the delta (from "zero conflict" to "touch points"):
  1. new packages/files;
  2. `// lx:` edits to upstream files;
  3. `go.mod`/`go.sum`/submodule;
  4. build-tag wiring (`include/*`), CI.

### 3.3 The upstream sync and release ritual
The full current ritual is in **[docs-lx/lx-release-runbook.md](../docs-lx/lx-release-runbook.md)**. Outline:
```sh
git fetch upstream
git merge-base lx upstream/stable    # no drift if == tip of upstream/stable
git checkout lx
git merge upstream/stable            # manual merge; NOT rebase, NOT force-push
# conflicts are expected ONLY in // lx: zones of upstream files, go.mod and submodule gitlinks
# rebuild (make -f Makefile.lx lx-build), gofmt the lx files, lx-check; run the DoD
# record the sync: an entry in HISTORY.md and a new state in SPEC.md of task 051 (do not create a number for a sync)
git push origin lx                   # the branch BEFORE the tag
git tag v<X.Y.Z>-lx.<N> && git push origin v<X.Y.Z>-lx.<N>   # tag from the SUPERPROJECT, not from the submodule directory
```
Every sync is an entry in [SPEC 051 UPSTREAM_MERGES](TASKS/051-UPSTREAM_MERGES/SPEC.md), not a new task; how to write it up — §1 of that spec and runbook §3. If a merge conflicts outside a `// lx:` zone, isolation was broken: that is a defect of the delta, not of upstream. The section `#### v<X.Y.Z>-lx.<N>` in `docs-lx/lx-changelog.md` must exist before the tag is pushed, and a stable tag also needs the file `docs-lx/releases/v<X.Y.Z>-lx.<N>.md`: `lx-release.yml` takes the release notes from that file and, when there is none, from the changelog section.

---

## 4. Console and caution

- Do not run interactive git flags (`-i`).
- Do not force-push the `lx` branch; `--force-with-lease` only on feature branches.
- Update all fork submodules (`submodules/sing-wireguard` = Leadaxe/sing-wireguard-lx, `submodules/sing-tailscale` = Leadaxe/sing-tailscale-lx, `submodules/sing-tun` = Leadaxe/sing-tun-lx, `submodules/utls` = Leadaxe/utls-lx, `submodules/wireguard-go`, tests only) deliberately: pin a specific commit, and do not accept incoming upstream bumps of the gitlinks blindly on a merge. Push the submodule commit before the superproject (otherwise CI fails with "not our ref").

---

## 5. Output contract (what to return after implementation)

1. A list of changed/new files split into **new pkg / `// lx:` upstream / deps / wiring**.
2. Build commands (with tags) and the result of the DoD checklist.
3. The exact zone of possible conflicts at the next merge (which upstream files were touched).
4. What stays out of scope (the server side, for example).
