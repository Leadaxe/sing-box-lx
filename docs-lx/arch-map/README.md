# Architecture map

Interactive map of the core by layers: <https://leadaxe.github.io/sing-box-lx/>.
Plain static files, no build step, no dependencies. Opens from disk by a
double click on `index.html` as well.

## Layout

| Path | What it holds |
|------|---------------|
| `data/meta.js` | The snapshot the map describes: version line, date, pinned commits of the core and of sing-tun |
| `data/layers-*.js` | Layers and their nodes: titles, texts, interfaces, source references |
| `data/scenario-*.js` | Step-by-step scenarios ("follow one connection") |
| `data/refs.gen.js` | Generated: source reference → line number. Do not edit |
| `assets/app.js`, `assets/style.css` | Renderer and interface strings. No facts about the core live here |
| `tools/refs.py` | Checks every source reference against the pinned commits |

All content is in `data/`. To change a text, add a node or a scenario, edit
the data files only; `index.html` lists them in `<script>` tags, so a new
data file needs one line there.

## Source references

Every node and every scenario step points at code:
`core:route/route.go#matchRule`, `tun:flow_nat.go#portNAT`. `core` is this
repository, `tun` is `submodules/sing-tun`; the part after `#` is a symbol
that must occur in the file. The page turns a reference into a link to the
pinned commit, at the line of the symbol.

Write no statement about the code without a reference next to it.

## After a change, and after every upstream sync

1. In `data/meta.js` set `date` and the `sha` of the core (and of sing-tun,
   if its gitlink moved).
2. Run the check:

   ```
   python3 docs-lx/arch-map/tools/refs.py
   ```

   It needs `submodules/sing-tun` checked out, or `--tun-repo PATH`.
3. A `BROKEN` line means the code moved or was renamed. Open the place, fix
   the reference **and reread the text next to it**: a moved symbol often
   means changed behaviour.
4. Commit `data/refs.gen.js` together with the data.

A push to `lx-1.15` that touches this folder publishes the site
(`.github/workflows/lx-arch-map.yml`).

## Marks

`lx: true` — our addition to upstream. `lx: "part"` — upstream code with our
inserts. The "только lx" switch on the page dims everything else.
