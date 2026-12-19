#!/usr/bin/env python3
"""Read-only E2 OEM interface audit. Report code signatures, schema and path patterns,
not APKs, photos, audio, accounts, transcript rows, tokens or database contents."""
import argparse
import hashlib
import os
from pathlib import Path
import re
import shlex
import sqlite3
import struct
import subprocess
import tempfile
import zipfile

PACKAGE = "com.sogou.iot.dolphin.launcher"
NAMESPACES = ("Lcom/sogou/iot/b1pro/launcher/", "Lcom/sogou/iot/busi/scanner/")
RELEVANT = re.compile(
    r"setting|profile|personal|about|recorddetail|recordlist|recordpics|"
    r"picinfo|picgroup|piclist|picgallery|gallery|scanner|document|camera|ocr|photo|paragraph|sentence|sessiondao|"
    r"recordrepository|recordpic|markdao|image", re.I
)

def dex_signatures(data):
    if data[:4] != b"dex\n" or len(data) < 112:
        raise ValueError("unsupported DEX")
    def u32(o):
        return struct.unpack_from("<I", data, o)[0]
    def u16(o):
        return struct.unpack_from("<H", data, o)[0]
    def leb(o):
        n = 0
        for shift in range(0, 35, 7):
            b = data[o]; o += 1
            n |= (b & 127) << shift
            if not b & 128:
                return n, o
        raise ValueError("invalid ULEB128")
    sc, so, tc, to, pc, po, fc, fo, mc, mo, cc, co = (
        u32(i) for i in range(56, 104, 4)
    )
    strings = []
    for i in range(sc):
        _, p = leb(u32(so + 4*i))
        strings.append(data[p:data.index(b"\0", p)].decode("utf-8", "replace"))
    types = [strings[u32(to+4*i)] for i in range(tc)]
    protos = []
    for i in range(pc):
        off = po+12*i
        ret, args = types[u32(off+4)], u32(off+8)
        params = [types[u16(args+4+2*j)] for j in range(u32(args))] if args else []
        protos.append("("+"".join(params)+")"+ret)
    fields = [(types[u16(fo+8*i+2)], strings[u32(fo+8*i+4)]) for i in range(fc)]
    methods = [(strings[u32(mo+8*i+4)], protos[u16(mo+8*i+2)]) for i in range(mc)]
    for i in range(cc):
        off = co+32*i
        name = types[u32(off)]
        if not name.startswith(NAMESPACES) or not RELEVANT.search(name):
            continue
        # Avoid noisy generated callbacks except where they are named
        # adapters/view holders. Keep actual primary class definitions.
        if "$" in name and not re.search(r"Adapter|ViewHolder|Repository|Dao", name):
            continue
        p = u32(off+24)
        if not p:
            continue
        sizes = []
        for _ in range(4):
            n,p = leb(p); sizes.append(n)
        out = [name]
        for k,n in enumerate(sizes):
            idx = 0
            for _ in range(n):
                diff,p = leb(p); idx += diff
                flags,p = leb(p)
                if k < 2:
                    typ, field = fields[idx]
                    out.append("  FIELD "+field+" : "+typ)
                else:
                    _,p = leb(p)
                    method, proto = methods[idx]
                    out.append("  METHOD "+method+proto)
        yield "\n".join(out)

def inspect_apk(path):
    with zipfile.ZipFile(path) as z:
        print("APK SHA256:", hashlib.sha256(path.read_bytes()).hexdigest())
        print("=== Relevant DEX class/field/method declarations ===")
        for n in z.namelist():
            if re.fullmatch(r"classes\d*\.dex", n):
                for block in dex_signatures(z.read(n)):
                    print(block)
        print("=== Relevant XML resource entry names ===")
        for n in z.namelist():
            if n.startswith("res/") and n.endswith(".xml") and RELEVANT.search(n):
                print(n)

def inspect_vdex(data):
    # API 27 VDEX 010: 24-byte header, one checksum per DEX,
    # then exactly dex_size bytes of standard DEX files.
    if data[:8] != b"vdex010\0":
        raise ValueError("expected API 27 VDEX version 010")
    count,size = struct.unpack_from("<II",data,8)
    if not 1 <= count <= 32:
        raise ValueError("invalid VDEX dex count")
    p=24+4*count
    limit=p+size
    if limit>len(data):
        raise ValueError("truncated VDEX")
    print("VDEX SHA256:",hashlib.sha256(data).hexdigest())
    for i in range(count):
        if data[p:p+4]!=b"dex\n" or p+112>limit:
            raise ValueError("invalid embedded DEX")
        n=struct.unpack_from("<I",data,p+32)[0]
        if n<112 or p+n>limit:
            raise ValueError("invalid embedded DEX size")
        print("=== VDEX DEX",i+1,"===")
        for block in dex_signatures(data[p:p+n]):
            print(block)
        p+=n
    if p!=limit:
        raise ValueError("VDEX section length mismatch")
    print("VDEX_EXTRACTED =",count)

def inspect_saved(research,code):
    if research.is_file():
        with zipfile.ZipFile(research) as z:
            names=[n for n in z.namelist() if n.endswith("/e2launcher-release.apk") or n=="e2launcher-release.apk"]
            if len(names)!=1: raise ValueError("expected one OEM launcher APK")
            with tempfile.TemporaryDirectory(prefix="e2-native-audit-") as tmp:
                apk=Path(tmp)/"e2launcher-release.apk"
                apk.write_bytes(z.read(names[0]))
                inspect_apk(apk)
    else:
        print("Saved Research ZIP unavailable")
    if not code.is_file():
        raise RuntimeError("Saved Code ZIP unavailable; need the original VDEX.")
    with zipfile.ZipFile(code) as z:
        names=[n for n in z.namelist() if n.endswith("/e2launcher-release.vdex") or n=="e2launcher-release.vdex"]
        if len(names)!=1: raise ValueError("expected one OEM launcher VDEX")
        inspect_vdex(z.read(names[0]))

def collect(adb, metadata_only=False):
    def run(*args, timeout=60):
        return subprocess.check_output([adb, *args], stderr=subprocess.PIPE, timeout=timeout)
    def shell(cmd):
        return run("shell", cmd).decode("utf-8", "replace").strip()
    states = [l.split() for l in shell_devices(adb).splitlines()[1:] if l.strip()]
    if len(states) != 1 or states[0][1] != "device":
        raise RuntimeError("Connect exactly one authorized E2 by USB.")
    paths = [x[8:].strip() for x in shell("pm path "+PACKAGE).splitlines() if x.startswith("package:")]
    if not paths:
        raise RuntimeError("E2 OEM launcher package not found.")
    print("=== OEM package ===")
    print(PACKAGE)
    for line in shell("dumpsys package "+PACKAGE+" | grep -E 'versionName=|versionCode='").splitlines():
        print(line.strip())
    if not metadata_only:
        with tempfile.TemporaryDirectory(prefix="e2-native-audit-") as d:
            for i,path in enumerate(paths):
                target=Path(d)/("oem-%d.apk"%i)
                run("pull",path,str(target),timeout=180)
                inspect_apk(target)
        print("Note: the system APK may be DEX-stripped. Prefer --saved to inspect the VDEX.")
    print("=== OEM database schema only ===")
    # sqlite3 -readonly must be available; do not copy a live private database
    # or fall back to writable SQLite. The report contains no table rows.
    db = "/data/user/0/"+PACKAGE+"/databases/b1pro.db"
    sql = "PRAGMA query_only=ON; SELECT name,sql FROM sqlite_master WHERE type IN ('table','index','view') ORDER BY name;"
    cmd = "sqlite3 -readonly "+shlex.quote(db)+" "+shlex.quote(sql)
    try:
        print(shell("su -c "+shlex.quote(cmd)))
    except subprocess.CalledProcessError:
        print("SCHEMA UNAVAILABLE: on-device read-only sqlite3 or root access missing.")
    print("=== OEM media directory pattern (no individual file names) ===")
    try:
        raw=shell("find /storage/emulated/0 -type f \\( -name '*_doc.jpg' -o -name '*_rec.jpg' \\) 2>/dev/null | head -n 200")
        dirs=set()
        for line in raw.splitlines():
            if line.startswith("/storage/emulated/0/") and re.search(r"_(doc|rec)\.jpg$",line):
                parent=line.rsplit("/",1)[0]
                parent=re.sub(r"(?<=/)\d{4}\.\d{2}(?=/|$)","YYYY.MM",parent)
                parent=re.sub(r"(?<=/)\d{2}\.\d{2}(?=/|$)","MM.DD",parent)
                # The prefix is a storage path, never file contents.
                dirs.add(parent+"/*_"+line.rsplit("_",1)[-1])
        for p in sorted(dirs): print(p)
    except subprocess.CalledProcessError:
        print("MEDIA PATH UNAVAILABLE")

def shell_devices(adb):
    return subprocess.check_output([adb,"devices"],stderr=subprocess.PIPE,timeout=20).decode()

def main():
    ap=argparse.ArgumentParser()
    ap.add_argument("--adb",default=str(Path.home()/"Downloads/platform-tools/adb"))
    ap.add_argument("--apk",type=Path,help="Optional offline OEM APK inspection; no device access")
    ap.add_argument("--saved",action="store_true",help="Reuse existing Sogou-E2-Research.zip and Sogou-E2-Code.zip")
    ap.add_argument("--metadata",action="store_true",help="With --saved, also read device schema/path patterns, no APK transfer")
    ap.add_argument("--research",type=Path,default=Path.home()/"Downloads/Sogou-E2-Research.zip")
    ap.add_argument("--code",type=Path,default=Path.home()/"Downloads/Sogou-E2-Code.zip")
    args=ap.parse_args()
    if args.saved:
        inspect_saved(args.research,args.code)
        if args.metadata: collect(args.adb,metadata_only=True)
    elif args.apk: inspect_apk(args.apk)
    else: collect(args.adb)

if __name__=="__main__":
    main()
