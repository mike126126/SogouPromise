#!/usr/bin/env python3
"""Read-only USB source inventory. No audio bytes leave the recorder."""
import argparse
import collections
import datetime
import json
import os
from pathlib import Path, PurePosixPath
import re
import shlex
import subprocess
import sys

def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("model", choices=["E1", "E2"])
    ap.add_argument("--adb", default=str(Path.home() / "Downloads/platform-tools/adb"))
    ap.add_argument("--output", type=Path)
    args = ap.parse_args()
    adb = [args.adb, "-d"]
    def shell(command, timeout=120):
        p = subprocess.run(adb + ["shell", command], capture_output=True,
                           timeout=timeout, check=True)
        return p.stdout.decode("utf-8", errors="strict").replace("\r\n", "\n")
    subprocess.run(adb + ["get-state"], check=True)
    root = "/mnt/sdcard" if args.model == "E1" else "/sdcard"
    # The date-named OEM recordings are not in Android application data,
    # and hidden/project-owned directories must not be included.
    cmd = "cd " + shlex.quote(root) + " && find . \\( -path './Android' -o -name '.*' ! -name '.' \\) -prune -o -type f \\( -iname '*.mp3' -o -iname '*.wav' \\) -print"
    paths = sorted(set(shell(cmd).splitlines()))
    files, directories, skipped = [], collections.Counter(), 0
    for rel in paths:
        p = PurePosixPath(rel)
        name = p.name
        ext = p.suffix.lower().lstrip(".")
        # The actual OEM date-prefixed filenames, not music or app spool.
        m = re.match(r"^(\d{8})_?(\d{6})[_ .-]", name)
        if not m or ext not in ("wav", "mp3") or p.is_absolute() or ".." in p.parts:
            continue
        try:
            datetime.datetime.strptime("".join(m.groups()), "%Y%m%d%H%M%S")
        except ValueError:
            continue
        target = root + "/" + str(p)
        q = shlex.quote(target)
        command = "f="+q+"; test -f \"$f\" && test ! -L \"$f\" || exit 3; before=$(stat -c '%s %Y' \"$f\") || exit 4; h=$(sha256sum \"$f\") || exit 5; after=$(stat -c '%s %Y' \"$f\") || exit 6; test \"$before\" = \"$after\" || exit 7; printf '%s\\n%s\\n' \"$before\" \"$h\""
        try:
            result = shell(command, timeout=600).splitlines()
            size = int(result[0].split()[0])
            sha = result[1].split()[0].lower()
            if size <= 0 or not re.fullmatch(r"[a-f0-9]{64}", sha):
                raise ValueError("invalid hash or size")
        except (subprocess.SubprocessError, ValueError, IndexError):
            skipped += 1
            print("Skipped unavailable or changing file:", name, file=sys.stderr)
            continue
        files.append(dict(filename=name, format=ext, size=size, sha256=sha))
        directories[str(p.parent)] += 1
        print("Verified source:", len(files), name, flush=True)
    if not files:
        raise SystemExit("No readable OEM audio found; no manifest written.")
    output = args.output or Path.home() / "Downloads" / ("SogouPromise-"+args.model+"-original-files.json")
    # Do not overwrite an existing inventory without a deliberate new path.
    if output.exists():
        output = output.with_name(output.stem+"-"+datetime.datetime.now().strftime("%Y%m%d-%H%M%S")+output.suffix)
    manifest = dict(model=args.model, files=files, source_directories=dict(directories), skipped=skipped)
    fd = os.open(output, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        json.dump(manifest, f, ensure_ascii=False, indent=2)
    print("OEM directory counts:", json.dumps(dict(directories), ensure_ascii=False))
    print("Source files:", len(files), "Skipped:", skipped)
    print("Inventory:", output)
    print("Import this JSON under Settings > Storage > Restore historical names. No audio or credentials exported.")

if __name__ == "__main__":
    main()
