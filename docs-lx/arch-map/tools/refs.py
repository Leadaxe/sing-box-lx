#!/usr/bin/env python3
"""Check every source reference of the map against the pinned commits and
write data/refs.gen.js (reference -> line number).

A reference is "<kind>:<path>#<Symbol>"; "#<Symbol>" is optional, <path> may
be a directory. Kinds, their repositories, commits and path prefixes are read
from data/meta.js. Run after every change of the data files and after bumping
the commits:

    python3 docs-lx/arch-map/tools/refs.py [--repo tun=PATH] [--repo kt=PATH]

Where a repository is looked for by default: this repository for the kind
whose url ends in sing-box-lx, submodules/sing-tun for sing-tun-lx, a sibling
folder named after the url otherwise (../LxBox).

The texts exist once per language, in data/<lang>/. The script also checks
that the versions of every file have the same structure: the same ids, nodes,
marks and references in the same order, and the same number of strings.

Exit code 1 means a reference no longer resolves (the code moved: fix the
reference and the text next to it) or the language versions diverged.
"""
import argparse
import json
import pathlib
import re
import subprocess
import sys

HERE = pathlib.Path(__file__).resolve().parent.parent
REPO = re.compile(r'(\w+):\s*\{\s*url:\s*"([^"]+)",\s*sha:\s*"([0-9a-f]{40})"(?:,\s*base:\s*"([^"]*)")?')
STRUCT = re.compile(r'\b(?:id|node|zone|lang|lx|go)\s*:\s*(?:"[^"]*"|true)|"\w+:[^"#\s]+(?:#[^"]+)?"')
STRING = re.compile(r'"(?:[^"\\]|\\.)*"')
KEY = re.compile(r"^\s*(\w+)\s*:", re.M)
DECL = re.compile(r"\b(func|type|const|var|fun|class|interface|object|Future|static)\b")


def git(repo, *args):
    return subprocess.run(["git", "-C", str(repo), *args], capture_output=True, text=True)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--repo", action="append", default=[], metavar="KIND=PATH")
    args = parser.parse_args()
    top = pathlib.Path(git(HERE, "rev-parse", "--show-toplevel").stdout.strip())

    meta = (HERE / "data" / "meta.js").read_text(encoding="utf-8")
    kinds = {}
    for kind, url, sha, base in REPO.findall(meta):
        name = url.rstrip("/").rsplit("/", 1)[1]
        if name == "sing-box-lx":
            path = top
        elif name == "sing-tun-lx":
            path = top / "submodules" / "sing-tun"
        else:
            path = top.parent / name
        kinds[kind] = {"sha": sha, "base": base or "", "path": path}
    for item in args.repo:
        kind, _, path = item.partition("=")
        kinds[kind]["path"] = pathlib.Path(path)

    ref_re = re.compile(r'"((?:' + "|".join(kinds) + r'):[^"#]+(?:#[^"]+)?)"')
    refs = set()
    for path in sorted((HERE / "data").glob("*/*.js")):
        refs.update(ref_re.findall(path.read_text(encoding="utf-8")))

    # the language versions must not diverge
    langs = re.findall(r'"(\w+)"', re.search(r"langs:\s*\[([^\]]*)\]", meta).group(1))
    files = re.findall(r'"([\w.-]+\.js)"', re.search(r"files:\s*\[([^\]]*)\]", meta).group(1))
    diverged = []
    for name in files:
        seen = {}
        for lang in langs:
            path = HERE / "data" / lang / name
            if not path.exists():
                diverged.append(f"{lang}/{name}  (missing)")
                continue
            text = path.read_text(encoding="utf-8")
            shape = KEY.findall(text) if name == "ui.js" else STRUCT.findall(text)
            seen[lang] = (shape, len(STRING.findall(text)))
        base = langs[0]
        for lang in langs[1:]:
            if base not in seen or lang not in seen:
                continue
            if seen[base][0] != seen[lang][0]:
                pair = next(((a, b) for a, b in zip(seen[base][0], seen[lang][0]) if a != b), ("length", "length"))
                diverged.append(f"{name}  ({base}: {pair[0]}  /  {lang}: {pair[1]})")
            elif seen[base][1] != seen[lang][1]:
                diverged.append(f"{name}  ({base}: {seen[base][1]} strings  /  {lang}: {seen[lang][1]} strings)")

    lines, broken, skipped, cache = {}, [], set(), {}
    for ref in sorted(refs):
        kind, rest = ref.split(":", 1)
        path, _, symbol = rest.partition("#")
        repo, sha = kinds[kind]["path"], kinds[kind]["sha"]
        path = kinds[kind]["base"] + path
        if git(repo, "cat-file", "-e", sha + "^{commit}").returncode != 0:
            skipped.add(kind)
            continue
        key = (str(repo), path)
        if key not in cache:
            kind_of = git(repo, "cat-file", "-t", sha + ":" + path)
            if kind_of.returncode != 0:
                cache[key] = None
            elif kind_of.stdout.strip() == "tree":
                cache[key] = []
            else:
                cache[key] = git(repo, "show", sha + ":" + path).stdout.splitlines()
        text = cache[key]
        if text is None:
            broken.append(ref + "  (no such path)")
            continue
        if not symbol:
            continue
        word = re.compile(r"\b" + re.escape(symbol) + r"\b")
        hits = [i for i, line in enumerate(text, 1) if word.search(line)]
        decl = [i for i in hits if DECL.search(text[i - 1]) and not text[i - 1].lstrip().startswith(("//", "*", "/*"))]
        if not hits:
            broken.append(ref + "  (symbol not found)")
            continue
        lines[ref] = (decl or hits)[0]

    out = HERE / "data" / "refs.gen.js"
    if skipped and out.exists():  # keep the lines we could not re-check
        old = json.loads(out.read_text(encoding="utf-8").split("=", 1)[1].rstrip().rstrip(";"))
        for ref, line in old.items():
            if ref.split(":", 1)[0] in skipped and ref in refs:
                lines[ref] = line
    body = json.dumps(dict(sorted(lines.items())), indent=1, ensure_ascii=False)
    out.write_text("// Generated by tools/refs.py. Do not edit.\nARCHMAP.refs = " + body + ";\n", encoding="utf-8")

    print(f"{len(refs)} references, {len(lines)} with a line, {len(broken)} broken")
    for kind in sorted(skipped):
        print(f"warning: commit {kinds[kind]['sha'][:9]} not found in {kinds[kind]['path']}; '{kind}:' references were not checked (pass --repo {kind}=PATH)")
    for item in broken:
        print("BROKEN  " + item)
    for item in diverged:
        print("DIVERGED  " + item)
    return 1 if broken or diverged else 0


if __name__ == "__main__":
    sys.exit(main())
