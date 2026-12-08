#!/usr/bin/env python3
"""E1 maintenance tool for macOS, Linux and Windows; no OEM binaries distributed."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import shlex
import shutil
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
DEVICE = HERE.parent
UI = "/userdata/e1-ui-preview-v11"
ENTRY = "/userdata/system/SogouE1"
BASE = "/userdata/sogoupromise-maintenance"
STATE = "/userdata/e1-managed-preview-v07/state"
FILES = ("SogouE1", "CloudPanel.qml", "ClockSync.qml", "SyncGuard.qml", "SoundField.qml",
         "RecorderHeader.qml", "e1-time-helper", "supervise.sh", "e1-agent", "launch.sh")
HEX64 = re.compile(r"[0-9a-f]{64}\Z")
TXID = re.compile(r"[0-9a-f]{32}\Z")
BOOTID = re.compile(r"[0-9a-f-]{36}\Z")
SERIAL = re.compile(r"[A-Za-z0-9._:-]+\Z")
MIB = 1024 * 1024

class Refused(RuntimeError):
    pass

def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as f:
        for block in iter(lambda: f.read(MIB), b""):
            h.update(block)
    return h.hexdigest()

def q(s):
    return shlex.quote(str(s))

def manifest_text(folder):
    return "".join(digest(folder / f) + "  " + f + "\n" for f in FILES)

def parse_manifest(raw):
    lines = raw.splitlines()
    if len(lines) != len(FILES):
        raise Refused("Invalid backup manifest")
    for line, name in zip(lines, FILES):
        if not line.endswith("  " + name) or not HEX64.fullmatch(line[:64]) or line != line[:64] + "  " + name:
            raise Refused("Invalid backup manifest entry")
    return lines

class ADB:
    def __init__(self, executable, serial):
        if not SERIAL.fullmatch(serial):
            raise Refused("Select one device with --serial (adb devices -l)")
        self.prefix = [executable, "-s", serial]

    def call(self, *args, capture=True, timeout=120):
        p = subprocess.run(self.prefix + list(args), stdin=subprocess.DEVNULL,
                           stdout=subprocess.PIPE if capture else None,
                           stderr=subprocess.PIPE if capture else None,
                           timeout=timeout, check=False)
        if p.returncode:
            msg = p.stderr.decode(errors="replace").strip() if capture else ""
            out = p.stdout.decode(errors="replace").strip() if capture else ""
            raise Refused("ADB command failed: " + (out + " " + msg).strip())
        return p.stdout.decode(errors="strict").replace("\r\n", "\n").rstrip("\n") if capture else ""

    def shell(self, script, timeout=120):
        return self.call("shell", script, timeout=timeout)

    def check(self, script, message):
        if self.shell(script) != "OK":
            raise Refused(message)

    def sha(self, path):
        result = self.shell("p=" + q(path) + "; [ -f \"$p\" ] && [ ! -L \"$p\" ] && sha256sum \"$p\"")
        value = result.split()[0] if result.split() else ""
        if not HEX64.fullmatch(value):
            raise Refused("Unable to verify device file")
        return value

    def push(self, local, remote):
        self.call("push", str(local), remote, timeout=300)
        if self.sha(remote) != digest(local):
            raise Refused("Transfer integrity check failed: " + local.name)

    def preflight(self, oem, launch):
        if self.call("get-state") != "device" or self.shell("id -u") != "0" or self.shell("uname -m") != "aarch64":
            raise Refused("Connected, rooted ARM64 E1 required")
        # Check exact boot chain before any writes, including restore.
        if self.sha("/usr/bin/SogouE1") != oem:
            raise Refused("Unsupported OEM executable")
        for name, expected in (("SogouLunch.sh", "2a2914cf3a8a40a729792047653504ce4ac57de6429a2d1e9e801857e7292ffe"),
                               ("SogouLunchProbe.sh", "aea82851fa037bdd6d2ebfcbec640186920251c4983755c390caee8b34ad31bc")):
            if self.sha("/usr/bin/" + name) != expected:
                raise Refused("Unsupported OEM boot chain")
        self.check("if [ -d /userdata ] && [ ! -L /userdata ] && [ -d /userdata/system ] && [ ! -L /userdata/system ] && [ ! -e /oem/SogouLunch.sh ] && [ ! -L /oem/SogouLunch.sh ] && grep -q '^::respawn:/usr/bin/SogouLunchProbe.sh' /etc/inittab;then echo OK;else echo REFUSED;fi", "Unknown boot configuration")
        boot = self.shell("cat /proc/sys/kernel/random/boot_id")
        if not BOOTID.fullmatch(boot):
            raise Refused("Invalid boot ID")
        hook = self.shell("p=" + q(ENTRY) + "; if [ ! -e \"$p\" ] && [ ! -L \"$p\" ];then echo absent;elif [ -f \"$p\" ] && [ ! -L \"$p\" ];then sha256sum \"$p\" | awk '{print $1}';else echo refused;fi")
        if hook not in ("absent", launch):
            raise Refused("Unknown startup override; nothing changed")
        running = self.shell("o=0; p=0; for f in /proc/[0-9]*;do case \"$(readlink \"$f/exe\" 2>/dev/null)\" in /usr/bin/SogouE1) o=1;; /userdata/*/SogouE1|/userdata/*/e1-agent|/userdata/*/e1-time-helper|/userdata/*/SogouE1\\ \\(deleted\\)|/userdata/*/e1-agent\\ \\(deleted\\)|/userdata/*/e1-time-helper\\ \\(deleted\\)) p=1;;esac;done; if [ \"$p\" = 1 ];then echo patched;elif [ \"$o\" = 1 ];then echo oem;else echo unknown;fi")
        return boot, hook, running

    def free(self, required):
        raw = self.shell("df -k /userdata | awk 'END{print $4}'")
        if not raw.isdigit() or int(raw) * 1024 < required + 64*MIB:
            raise Refused("Insufficient userdata space (64 MiB safety reserve)")

    def transaction(self):
        token = secrets.token_hex(16)
        path = BASE + "/txn." + token
        self.check("set -e; umask 077; b=" + q(BASE) + "; if [ ! -e \"$b\" ] && [ ! -L \"$b\" ];then mkdir -m 700 \"$b\";fi; [ -d \"$b\" ] && [ ! -L \"$b\" ]; mkdir -m 700 " + q(path) + "; echo OK", "Cannot create private transaction")
        print("Transaction:", token, flush=True)
        return path

    def status(self, boot, hook, running):
        return {"boot_id": boot, "next_boot": "OEM" if hook == "absent" else "SogouPromise",
                "running": running, "transaction_directory": BASE}

def configure_host():
    # Python 3.13 implements mkdir(mode=0o700) as a private Windows ACL.
    # TemporaryDirectory and the private staging directory rely on that
    # protection because they can briefly contain the owner's OEM executable.
    if sys.platform == "win32":
        if sys.version_info < (3, 13):
            raise Refused("Windows requires Python 3.13 or newer for private temporary directories")
    elif sys.platform in ("darwin", "linux"):
        os.umask(0o077)
    else:
        raise Refused("Use macOS, Linux or Windows (Python 3.13+)")

def validate_package_scripts():
    # The scripts execute on the E1's BusyBox, regardless of the user's PC.
    # Never stage a CRLF-converted startup or transaction script.
    for script in (DEVICE / "boot/launch.sh", DEVICE / "boot/supervise.sh", HERE / "transaction.sh"):
        data = script.read_bytes()
        if b"\r" in data or not data.startswith(b"#!/bin/sh\n"):
            raise Refused("Invalid device shell script (LF required): " + script.name)

def run_local(cmd, cwd=None, env=None):
    subprocess.run(cmd, cwd=cwd, env=env, check=True, stdin=subprocess.DEVNULL)

def build(adb, work, oem):
    # All original resources are reconstructed locally; the working directory
    # is private and automatically removed after the invocation.
    stage = work / "runtime"
    stage.mkdir(mode=0o700)
    # Exact same compatibility-target UI can be reused for agent/helper or
    # component-only upgrades. Never trust arbitrary existing executables.
    target = json.loads((DEVICE / "ui/patches/manifest.json").read_text(encoding="utf-8"))["patched"]
    try:
        existing = adb.sha(UI + "/SogouE1")
    except Refused:
        existing = ""
    if existing == target:
        adb.call("pull", UI + "/SogouE1", str(stage / "SogouE1"), timeout=300)
        if digest(stage / "SogouE1") != target:
            raise Refused("Installed UI changed during copy")
    else:
        original = work / "SogouE1.original"
        adb.call("pull", "/usr/bin/SogouE1", str(original), timeout=300)
        if digest(original) != oem:
            raise Refused("OEM changed during copy")
        run_local([sys.executable, str(DEVICE / "ui/build_ui.py"), "--oem", str(original), "--output", str(stage / "SogouE1")])
    prebuilt = DEVICE / "prebuilt"
    if prebuilt.is_dir():
        files = ("e1-agent", "e1-time-helper")
        lines = (prebuilt / "SHA256SUMS").read_text(encoding="ascii").splitlines()
        if len(lines) != len(files) or any(not HEX64.fullmatch(line[:64]) or line[64:] != "  " + name for line, name in zip(lines, files)):
            raise Refused("Invalid prebuilt checksum manifest")
        checks = {name: line[:64] for line, name in zip(lines, files)}
        for name in files:
            source = prebuilt / name
            if source.is_symlink() or not source.is_file() or checks.get(name) != digest(source):
                raise Refused("Prebuilt binary checksum mismatch: " + name)
            # ELF64 little endian Linux AArch64; fail closed before staging.
            with source.open("rb") as fh:
                header = fh.read(20)
            if len(header) != 20 or header[:6] != b"\x7fELF\x02\x01" or int.from_bytes(header[18:20], "little") != 183:
                raise Refused("Prebuilt binary architecture mismatch: " + name)
            shutil.copyfile(source, stage / name)
    else:
        if sys.platform == "win32":
            raise Refused("Windows requires the complete prebuilt E1 package; download it from Releases")
        go = shutil.which("go")
        if not go:
            raise Refused("Install the Go version specified by device/agent/go.mod")
        env = dict(os.environ, CGO_ENABLED="0", GOTOOLCHAIN="local", GOFLAGS="-mod=readonly", GOSUMDB="sum.golang.org")
        env["TMPDIR"] = str(Path(tempfile.gettempdir()).resolve())
        env.pop("GOOS", None)
        env.pop("GOARCH", None)
        agent = DEVICE / "agent"
        for cmd in ([go,"mod","verify"], [go,"vet","./..."], [go,"test","-count=1","./..."]):
            run_local(cmd, agent, env)
        run_local([go,"test","./device/timehelper/main.go","./device/timehelper/main_test.go"], DEVICE.parent, env)
        target = dict(env, GOOS="linux", GOARCH="arm64")
        run_local([go,"build","-trimpath","-ldflags=-s -w -buildid=","-o",str(stage/"e1-agent"),"."], agent, target)
        run_local([go,"build","-trimpath","-ldflags=-s -w -buildid=","-o",str(stage/"e1-time-helper"),"device/timehelper/main.go"], DEVICE.parent, target)
    for name in FILES:
        if name.endswith(".qml"):
            shutil.copyfile(DEVICE / "ui/components" / name, stage / name)
        elif name.endswith(".sh"):
            shutil.copyfile(DEVICE / "boot" / name, stage / name)
        # Host-side POSIX modes do not represent Windows ACLs. The private
        # staging directory protects these files; their real executable
        # permissions are applied and checked on the E1 in stage_local().
        if sys.platform != "win32":
            (stage / name).chmod(0o700)
    return stage

def stage_local(adb, tx, stage, work):
    adb.check("set -e; mkdir -m 700 " + q(tx + "/new-ui") + "; echo OK", "Staging failed")
    for name in FILES:
        adb.push(stage / name, tx + "/new-ui/" + name)
    file = work / "new.sha256"
    file.write_bytes(manifest_text(stage).encode("ascii"))  # Device manifest always uses LF.
    adb.push(file, tx + "/new.sha256")
    adb.check("set -e; chmod 700 " + " ".join(q(tx+"/new-ui/"+f) for f in FILES) + "; sync; echo OK", "Stage permission check failed")
    return digest(file)

def stage_backup(adb, tx, source, work):
    if not TXID.fullmatch(source):
        raise Refused("Invalid backup transaction ID")
    old = BASE + "/txn." + source
    raw = adb.shell("set -e; [ -d " + q(old) + " ] && [ ! -L " + q(old) + " ]; [ -d " + q(old+"/old-ui") + " ] && [ ! -L " + q(old+"/old-ui") + " ]; [ -f " + q(old+"/old.sha256") + " ] && [ ! -L " + q(old+"/old.sha256") + " ]; cat " + q(old+"/old.sha256"))
    lines = parse_manifest(raw)
    size = adb.shell("du -sk " + q(old+"/old-ui") + " | awk '{print $1}'")
    if not size.isdigit():
        raise Refused("Backup size unavailable")
    adb.free(int(size)*1024)
    adb.check("set -e; mkdir -m 700 " + q(tx+"/new-ui") + "; echo OK", "Rollback stage failed")
    for name, line in zip(FILES, lines):
        src, dst = old+"/old-ui/"+name, tx+"/new-ui/"+name
        if adb.sha(src) != line[:64]:
            raise Refused("Saved runtime failed verification: " + name)
        adb.check("set -e; cp -p " + q(src) + " " + q(dst) + "; chmod 700 " + q(dst) + "; echo OK", "Rollback copy failed")
        if adb.sha(dst) != line[:64]:
            raise Refused("Rollback copy hash mismatch")
    file = work / "new.sha256"
    file.write_bytes(("\n".join(lines)+"\n").encode("ascii"))  # No Windows CRLF conversion.
    adb.push(file, tx+"/new.sha256")
    return digest(file)

def invoke(adb, tx, mode, boot, hook, oem, patched, launch, sup, manifest):
    script = HERE / "transaction.sh"
    adb.push(script, tx+"/transaction.sh")
    cmd = ["sh", tx+"/transaction.sh", mode, tx, boot, hook, oem, patched, launch, sup, manifest]
    result = adb.shell(" ".join(q(x) for x in cmd), timeout=300)
    print(result)
    if not any(line.startswith("PASS:") for line in result.splitlines()):
        raise Refused("Transaction result unconfirmed; inspect status before retry")
    return result

def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("action", choices=("status","install","upgrade","restore","uninstall","rollback"))
    ap.add_argument("--serial", required=True, help="Explicit E1 serial from adb devices -l")
    ap.add_argument("--adb", default=os.environ.get("ADB", "adb"))
    ap.add_argument("--transaction", help="Saved transaction ID for rollback")
    ap.add_argument("--yes", action="store_true", help="Confirm stopped recording and requested maintenance")
    args = ap.parse_args(argv)
    if (args.action == "rollback") != bool(args.transaction):
        ap.error("--transaction is required only for rollback")
    if args.transaction and not TXID.fullmatch(args.transaction):
        ap.error("Invalid transaction ID")
    if args.action != "status" and not args.yes:
        ap.error("Stop recording, save it, back up your device; then use --yes")
    configure_host()
    validate_package_scripts()
    manifest = json.loads((DEVICE/"ui/patches/manifest.json").read_text(encoding="utf-8"))
    oem, patched = manifest["original"], manifest["patched"]
    launch, sup = digest(DEVICE/"boot/launch.sh"), digest(DEVICE/"boot/supervise.sh")
    adb = ADB(args.adb,args.serial)
    boot, hook, running = adb.preflight(oem, launch)
    if args.action == "status":
        print(json.dumps(adb.status(boot,hook,running), ensure_ascii=False, indent=2))
        return 0
    if args.action == "restore" and hook == "absent":
        print("PASS: OEM already selected for next normal reboot")
        return 0
    # Two invocations are intentional: never replace a live executable or
    # force a reboot. First disarm, then let the owner restart normally.
    if args.action in ("upgrade","uninstall","rollback") and running == "patched":
        if hook != "absent":
            tx = adb.transaction()
            invoke(adb,tx,"restore",boot,hook,oem,patched,launch,sup,"-")
        print("Restart the E1 normally into OEM, then repeat the SAME command.")
        return 0
    if args.action != "restore" and running != "oem":
        raise Refused("OEM must be running before installing or replacing files")
    with tempfile.TemporaryDirectory(prefix="sogoupromise-") as tmp:
        work = Path(tmp)
        action = args.action
        stage = None
        if action in ("install","upgrade"):
            stage = build(adb,work,oem)
            adb.free(sum((stage/f).stat().st_size for f in FILES))
        if adb.preflight(oem,launch) != (boot,hook,running):
            raise Refused("Device changed during preparation")
        tx = adb.transaction()
        if stage is not None:
            mh = stage_local(adb,tx,stage,work)
        elif action == "rollback":
            mh = stage_backup(adb,tx,args.transaction,work)
        else:
            mh = "-"
        invoke(adb,tx,action,boot,hook,oem,patched,launch,sup,mh)
    return 0

if __name__ == "__main__":
    try:
        sys.exit(main())
    except (Refused, OSError, ValueError, subprocess.SubprocessError) as exc:
        print("ERROR:", exc, file=sys.stderr)
        print("Do not force reboot or delete files. Reconnect and run status; archived transactions are retained.", file=sys.stderr)
        sys.exit(1)
