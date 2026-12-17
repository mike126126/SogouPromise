#!/usr/bin/env python3
"""Collect original module license text for the actual built Go binaries."""
import json
import pathlib
import re
import shutil
import subprocess
import sys

root = pathlib.Path(__file__).resolve().parent.parent
dest = pathlib.Path(sys.argv[1]).resolve()
dest.mkdir(parents=True, exist_ok=True)
modules = {}
server_only = len(sys.argv) == 4 and sys.argv[2] == "--server-binary"
if len(sys.argv) != 2 and not server_only:
    raise SystemExit("usage: collect_release_licenses.py destination [--server-binary path]")
binaries = [("server", pathlib.Path(sys.argv[3]).resolve())] if server_only else [
    ("server", root / "dist" / "SogouPromise-linux-amd64"),
    ("device/agent", root / "dist" / "SogouPromise-e1-agent-linux-arm64"),
]
for component, binary in binaries:
    build_info = subprocess.check_output(["go", "version", "-m", str(binary)], text=True)
    for line in build_info.splitlines():
        cols = line.strip().split("\t")
        if cols[0] != "dep":
            continue
        name, version = cols[1:3]
        ident = (name, version)
        if ident in modules:
            modules[ident]["components"].append(component)
            continue
        info = json.loads(subprocess.check_output(
            ["go", "mod", "download", "-json", name + "@" + version],
            cwd=root / component, text=True))
        if info.get("Error") or not info.get("Dir"):
            raise RuntimeError("Cannot resolve dependency " + name)
        directory = pathlib.Path(info["Dir"])
        target = dest / "modules" / (name + "@" + version)
        target.mkdir(parents=True, exist_ok=True)
        files = []
        for path in sorted(directory.iterdir()):
            if path.is_file() and re.match(r"(?i)^(license|licence|copying|copyright|notice|patents|unlicense)(?:$|[._-])", path.name):
                shutil.copyfile(path, target / path.name)
                files.append(path.name)
        if not files:
            raise RuntimeError("No root license text; review dependency " + name)
        modules[ident] = dict(module=name, version=version, files=files, components=[component])
goroot = pathlib.Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
(dest / "go").mkdir(exist_ok=True)
for name in ("LICENSE", "PATENTS"):
    shutil.copyfile(goroot / name, dest / "go" / name)
if not server_only:
    (dest / "mozilla").mkdir(exist_ok=True)
    for name in ("public_roots.LICENSE", "public_roots.md"):
        shutil.copyfile(root / "device/agent" / name, dest / "mozilla" / name)
(dest / "manifest.json").write_text(json.dumps(list(modules.values()), ensure_ascii=False, indent=2), encoding="utf-8")
print(f"Preserved original root notices for {len(modules)} linked modules; Go toolchain and Mozilla bundle included.")
