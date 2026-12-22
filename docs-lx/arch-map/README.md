# Architecture map

Interactive map of the core by layers: <https://leadaxe.github.io/sing-box-lx/>.
Plain static files, no build step, no dependencies. Opens from disk by a
double click on `index.html` as well.

## Layout

| Path | What it holds |
|------|---------------|
| `data/meta.js` | The snapshot the map describes: version line, date, pinned commits of the core, of sing-tun and of the Android app; the list of languages and of text files |
| `data/<lang>/layers-*.js` | Layers and their nodes: titles, texts, interfaces, source references. `layers-0-platform.js` is the device and the Android app, `layers-4-net.js` is the network |
| `data/<lang>/scenario-*.js` | Step-by-step scenarios ("follow one connection") |
| `data/<lang>/ui.js` | Interface strings and the cards of the first screen |
| `data/refs.gen.js` | Generated: source reference → line number. Do not edit |
| `assets/app.js`, `assets/style.css` | Renderer. No texts and no facts about the code live here |
| `tools/text.js` | Writes the plain-text twin of the map (`text/<lang>.html`) and `sitemap.xml` for search engines. The publish job runs it; the output is not committed |
| `tools/refs.py` | Checks every source reference against the pinned commits, and the language versions against each other |

All content is in `data/`. To change a text, add a node or a scenario, edit
the data files only; a new data file needs one line in `files` of
`data/meta.js`.

## Languages

English (`data/en/`) is the default, Russian (`data/ru/`) is behind the switch
in the bar; `?lang=ru` opens it directly. The two folders hold the same files
with the same structure: ids, nodes, marks, references and the number of
paragraphs match, only the texts differ. Change both in one commit;
`tools/refs.py` fails with `DIVERGED` when they drift apart.

## Source references

Every node and every scenario step points at code:
`core:route/route.go#matchRule`, `tun:flow_nat.go#portNAT`,
`kt:BoxVpnService.kt#openTun`. The prefix names a repository from
`data/meta.js`: `core` is this repository, `tun` is `submodules/sing-tun`,
`kt` and `dart` are the Kotlin and Dart sides of LxBox (each with a `base`
folder the path is relative to). The part after `#` is a symbol that must
occur in the file. The page turns a reference into a link to the
pinned commit, at the line of the symbol.

Write no statement about the code without a reference next to it.

## After a change, and after every upstream sync

1. In `data/meta.js` set `date` and the `sha` of the core (and of sing-tun,
   if its gitlink moved).
2. Run the check:

   ```
   python3 docs-lx/arch-map/tools/refs.py
   ```

   It looks for sing-tun in `submodules/sing-tun` and for LxBox in a folder
   next to this repository; `--repo tun=PATH`, `--repo kt=PATH` and
   `--repo dart=PATH` point it elsewhere (`kt` and `dart` take the same folder). The other repositories must be checked out at the commits
   pinned in `data/meta.js`, otherwise line numbers drift.
3. A `DIVERGED` line means the language versions of a file no longer have
   the same structure; it names the first difference.
4. A `BROKEN` line means the code moved or was renamed. Open the place, fix
   the reference **and reread the text next to it**: a moved symbol often
   means changed behaviour.
5. Commit `data/refs.gen.js` together with the data.

A push to `lx-1.15` that touches this folder publishes the site
(`.github/workflows/lx-arch-map.yml`).

## Fields

A layer: `id`, `title`, `lead`, `nodes`; optional `zone` (`outside`,
`platform`; the core when absent), `zoneTitle` on the first layer of a zone,
`hero` (a short name: the layer becomes a station on the rail under the tabs).

A node: `id`, `title`, `brief`, `what`, `src`; optional `iface`, `inside`
(ordered steps), `lx`, `lang` (`Dart`, `Kotlin`, `Go` — a chip on the node).

A scenario: `id`, `title`, `lead`, `config`, `fields` (rows of the state
table), optional `passTitle` (its heading), `steps`. A step: `node`, `title`,
`text`, optional `src`, `set` (fields that change on this step), `lx`, `wire`
(what is on the wire now, outer header first, as `[label, text]` pairs; a step
without `wire` keeps the previous picture).

## Marks

`lx: true` — our addition to upstream. `lx: "part"` — upstream code with our
inserts. The "lx only" switch on the page dims everything else.
