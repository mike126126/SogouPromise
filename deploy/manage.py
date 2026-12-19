#!/usr/bin/env python3
"""Linux systemd deployment, development candidate. Run only from trusted source."""
import argparse
import contextlib
import fcntl
import getpass
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import pwd
import grp
import re
import secrets
import shutil
import socket
import sqlite3
import stat
import subprocess
import sys
import tempfile
import time
import urllib.request

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
APP = Path("/opt/sogoupromise")
ETC = Path("/etc/sogoupromise")
DATA = Path("/var/lib/sogoupromise")
BACKUPS = Path("/var/backups/sogoupromise")
UNIT = Path("/etc/systemd/system/sogoupromise.service")
SERVICE = "sogoupromise.service"
ACCOUNT = "sogoupromise"
REV = re.compile(r"[0-9a-f]{64}\Z")
BACKUP_ID = re.compile(r"[0-9]{8}T[0-9]{6}Z-[0-9a-f]{16}\Z")
MIB = 1024 * 1024

class Refused(RuntimeError):
    pass

def run(*args, capture=False, check=True, input=None, env=None, cwd=None):
    p = subprocess.run(list(map(str,args)), check=False, input=input,
                       stdin=subprocess.DEVNULL if input is None else None,
                       stdout=subprocess.PIPE if capture else None,
                       stderr=subprocess.PIPE if capture else None, env=env, cwd=cwd)
    if check and p.returncode:
        # Never echo environment or stdin; captured errors may contain secrets.
        raise Refused("Command failed: "+str(args[0])+" (exit "+str(p.returncode)+")")
    return p

def out(*args):
    return run(*args,capture=True).stdout.decode().strip()

def absent(p):
    return not p.exists() and not p.is_symlink()

def reg(p, owner=None, private=False):
    s = p.lstat()
    if not stat.S_ISREG(s.st_mode) or s.st_nlink != 1 or (owner is not None and (s.st_uid != owner or s.st_mode & 0o022)) or (private and s.st_mode & 0o077):
        raise Refused("Unsafe file: "+str(p))
    return s

def directory(p, owner=0, private=False):
    s=p.lstat()
    if not stat.S_ISDIR(s.st_mode) or s.st_uid != owner or s.st_mode & (0o077 if private else 0o022):
        raise Refused("Unsafe directory: "+str(p))
    return s

def ensure_dir(p, mode=0o700, uid=0, gid=0):
    if absent(p):
        p.mkdir(mode=mode)
        os.chown(p,uid,gid)
    directory(p,uid,mode==0o700)

def digest(p):
    reg(p)
    h=hashlib.sha256()
    with p.open("rb") as f:
        for b in iter(lambda:f.read(MIB),b""): h.update(b)
    return h.hexdigest()

def fsyncdir(p):
    fd=os.open(p,os.O_RDONLY|os.O_DIRECTORY)
    try: os.fsync(fd)
    finally: os.close(fd)

def atomic_bytes(p, data, mode=0o600):
    if not absent(p): reg(p,0)
    fd,name=tempfile.mkstemp(prefix="."+p.name+".",dir=p.parent)
    tmp=Path(name)
    try:
        with os.fdopen(fd,"wb") as f:
            os.fchmod(f.fileno(),mode)
            f.write(data);f.flush();os.fsync(f.fileno())
        os.replace(tmp,p);fsyncdir(p.parent)
    finally:
        if tmp.exists(): tmp.unlink()

def origin_value(raw):
    # Dedicated public DNS hostname only. No URLs, paths, IPs, wildcard,
    # shell syntax or nonstandard HTTPS port in this deployment helper.
    if not raw.startswith("https://"): raise Refused("Use https://your-domain")
    host=raw[8:]
    labels=host.split(".")
    if len(host)>253 or len(labels)<2 or any(not re.fullmatch(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?",x) for x in labels):
        raise Refused("Use canonical lowercase DNS hostname, without path or port")
    try: ipaddress.ip_address(host)
    except ValueError: return raw
    raise Refused("Use a DNS hostname, not an IP address")

def port_value(p):
    if not 1024<=p<=65535: raise Refused("Choose a local port in 1024–65535")
    return p

def runtime_bytes(origin,port):
    return ("SOGOU_ORIGIN="+origin_value(origin)+"\nSOGOU_LISTEN=127.0.0.1:"+str(port_value(port))+"\n").encode()

def read_runtime():
    reg(ETC/"runtime.env",0,True)
    raw=(ETC/"runtime.env").read_text()
    m=re.fullmatch(r"SOGOU_ORIGIN=(https://[a-z0-9.-]+)\nSOGOU_LISTEN=127\.0\.0\.1:([0-9]+)\n",raw)
    if not m: raise Refused("Invalid runtime.env")
    return origin_value(m[1]),port_value(int(m[2]))

def port_free(port):
    with socket.socket(socket.AF_INET,socket.SOCK_STREAM) as s:
        try: s.bind(("127.0.0.1",port))
        except OSError: raise Refused("Local port unavailable; no process was stopped")

def schema_version(binary):
    # Executable must be a trusted local build, not a downloaded unknown file.
    raw=out("runuser","-u",ACCOUNT,"--",binary,"--schema-version")
    if not re.fullmatch(r"[1-9][0-9]{0,5}",raw): raise Refused("Binary has no supported schema declaration")
    return int(raw)

def binary_check(binary):
    reg(binary)
    with binary.open("rb") as f: header=f.read(20)
    arch={"x86_64":62,"aarch64":183}.get(os.uname().machine)
    if arch is None or len(header)<20 or header[:6]!=b"\x7fELF\x02\x01" or int.from_bytes(header[18:20],"little")!=arch:
        raise Refused("Expected a native Linux amd64/arm64 ELF")
    if not os.access(binary,os.X_OK): raise Refused("Binary is not executable")

def account(create=False):
    try: u=pwd.getpwnam(ACCOUNT)
    except KeyError:
        if not create: raise Refused("Service account missing")
        try: grp.getgrnam(ACCOUNT)
        except KeyError: pass
        else: raise Refused("Unmanaged group already exists")
        run("useradd","--system","--user-group","--no-create-home","--home-dir",DATA,"--shell","/usr/sbin/nologin",ACCOUNT)
        u=pwd.getpwnam(ACCOUNT)
    g=grp.getgrnam(ACCOUNT)
    if u.pw_uid==0 or u.pw_gid!=g.gr_gid or u.pw_dir!=str(DATA) or u.pw_shell not in ("/usr/sbin/nologin","/sbin/nologin","/bin/false"):
        raise Refused("Unexpected service account")
    return u.pw_uid,g.gr_gid

def system(*args,check=True,capture=False):
    return run("systemctl",*args,check=check,capture=capture)

def active():
    return system("is-active","--quiet",SERVICE,check=False).returncode==0

def stopped():
    value=out("systemctl","show","--property=ActiveState","--value",SERVICE)
    if value not in ("inactive","failed"): raise Refused("Service did not stop")

def current():
    p=APP/"current"
    if not p.is_symlink(): raise Refused("Missing managed current release symlink")
    target=os.readlink(p)
    if not re.fullmatch(r"releases/[0-9a-f]{64}",target): raise Refused("Unsafe release pointer")
    directory(APP/"releases",0)
    folder=APP/target;directory(folder,0)
    binary=folder/"sogoupromise";reg(binary,0)
    if digest(binary)!=folder.name: raise Refused("Current release hash mismatch")
    return folder.name

def managed():
    directory(APP,0);directory(ETC,0,True);directory(BACKUPS,0,True)
    reg(ETC/"managed-v1",0,True)
    if (ETC/"managed-v1").read_text()!="SogouPromise deployment v1\n": raise Refused("Unknown deployment")
    uid,gid=account()
    directory(DATA,uid,True)
    reg(UNIT,0)
    if UNIT.read_bytes()!=(HERE/"systemd/sogoupromise.service").read_bytes(): raise Refused("Service unit differs; inspect manually")
    reg(ETC/"providers.env",0,True)
    read_runtime();current()
    return uid,gid

def stage_release(binary):
    binary_check(binary)
    key=digest(binary)
    directory(APP/"releases",0)
    dest=APP/"releases"/key
    if absent(dest):
        tmp=Path(tempfile.mkdtemp(prefix=".release-",dir=dest.parent))
        try:
            shutil.copyfile(binary,tmp/"sogoupromise")
            (tmp/"sogoupromise").chmod(0o755)
            if digest(tmp/"sogoupromise")!=key: raise Refused("Binary changed while copying")
            with (tmp/"sogoupromise").open("rb") as f: os.fsync(f.fileno())
            tmp.chmod(0o755);fsyncdir(tmp)
            os.rename(tmp,dest);fsyncdir(dest.parent)
        finally:
            if tmp.exists(): shutil.rmtree(tmp)
    directory(dest,0);reg(dest/"sogoupromise",0)
    if digest(dest/"sogoupromise")!=key: raise Refused("Release digest mismatch")
    return key

def select_release(key):
    if not REV.fullmatch(key): raise Refused("Invalid release ID")
    folder=APP/"releases"/key;directory(folder,0)
    if digest(folder/"sogoupromise")!=key: raise Refused("Release digest mismatch")
    p=APP/(".current-"+secrets.token_hex(8))
    p.symlink_to("releases/"+key)
    os.replace(p,APP/"current");fsyncdir(APP)

def release_binary(key):
    return APP/"releases"/key/"sogoupromise"

@contextlib.contextmanager
def store_lock(uid,gid):
    p=DATA/"server.lock"
    fd=os.open(p,os.O_RDWR|os.O_CREAT|os.O_NOFOLLOW,0o600)
    try:
        s=os.fstat(fd)
        if not stat.S_ISREG(s.st_mode) or s.st_nlink!=1 or s.st_mode&0o077: raise Refused("Unsafe database lock")
        if s.st_uid==0 and s.st_size==0: os.fchown(fd,uid,gid)
        elif s.st_uid!=uid: raise Refused("Unexpected database lock owner")
        try: fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
        except BlockingIOError: raise Refused("Another process still uses the store")
        yield
    finally: os.close(fd)

def private_audio_files(folder,uid,depth=0):
    directory(folder,uid,True)
    if depth>8: raise Refused("Unexpected audio directory depth")
    files=[]
    for p in folder.iterdir():
        if stat.S_ISDIR(p.lstat().st_mode): files.extend(private_audio_files(p,uid,depth+1))
        else: reg(p,uid,True);files.append(p)
    return files

def data_files(uid):
    directory(DATA,uid,True)
    objects=DATA/"objects";directory(objects,uid,True)
    files=[]
    for p in DATA.iterdir():
        if p.name in ("objects","server.lock"): continue
        if p.name=="audio":
            files.extend(private_audio_files(p,uid));continue
        # Preserve unknown regular top-level data too; refuse unexpected trees.
        reg(p,uid,True);files.append(p)
    for p in objects.iterdir():
        reg(p,uid,True);files.append(p)
    if DATA/"app.sqlite" not in files: raise Refused("Database missing")
    return sorted(files)

def inspect_copy(path):
    # Operate on a PRIVATE copy, including WAL, never open the live DB as root.
    db=sqlite3.connect(path)
    try:
        db.execute("PRAGMA trusted_schema=OFF")
        if db.execute("PRAGMA integrity_check").fetchall()!=[("ok",)]: raise Refused("Backup SQLite integrity check failed")
        if db.execute("PRAGMA foreign_key_check").fetchone() is not None: raise Refused("Backup foreign-key check failed")
        version=db.execute("PRAGMA user_version").fetchone()[0]
        busy,_,_=db.execute("PRAGMA wal_checkpoint(TRUNCATE)").fetchone()
        if busy: raise Refused("Backup checkpoint busy")
        return version
    finally: db.close()

def backup_locked(uid,gid,key):
    files=data_files(uid)
    conf=[ETC/"runtime.env",ETC/"providers.env",ETC/"managed-v1",UNIT]
    for p in conf: reg(p,0)
    required=sum(p.stat().st_size for p in files+conf)
    # SQLite copy checkpoint and manifest have additional overhead.
    if shutil.disk_usage(BACKUPS).free<required+(DATA/"app.sqlite").stat().st_size+512*MIB:
        raise Refused("Insufficient backup disk space; no old backup deleted")
    stamp=time.strftime("%Y%m%dT%H%M%SZ",time.gmtime())+"-"+secrets.token_hex(8)
    tmp=Path(tempfile.mkdtemp(prefix=".incomplete-",dir=BACKUPS))
    try:
        (tmp/"data").mkdir(mode=0o700);(tmp/"data/objects").mkdir(mode=0o700);(tmp/"config").mkdir(mode=0o700)
        for p in files:
            dest=tmp/"data"/p.relative_to(DATA)
            dest.parent.mkdir(mode=0o700,parents=True,exist_ok=True)
            shutil.copyfile(p,dest)
        for p in conf: shutil.copyfile(p,tmp/"config"/p.name)
        version=inspect_copy(tmp/"data/app.sqlite")
        manifest={"format":1,"release":key,"schema":version,"files":{}}
        for p in sorted(tmp.rglob("*")):
            if p.is_file():
                p.chmod(0o600)
                with p.open("rb") as f: os.fsync(f.fileno())
                manifest["files"][str(p.relative_to(tmp))]={"size":p.stat().st_size,"sha256":digest(p)}
        atomic_bytes(tmp/"manifest.json",(json.dumps(manifest,indent=2)+"\n").encode())
        for p in sorted((p for p in tmp.rglob("*") if p.is_dir()),key=lambda p:len(p.parts),reverse=True):fsyncdir(p)
        fsyncdir(tmp)
        verify_backup(tmp)
        dest=BACKUPS/stamp
        os.rename(tmp,dest);fsyncdir(BACKUPS)
        print("Private verified backup:",dest,flush=True)
        return version,dest
    finally:
        # Keep failed copies for operator inspection; never touch original data.
        if tmp.exists(): print("Incomplete backup retained:",tmp,file=sys.stderr)

def verify_backup(path):
    directory(path,0,True)
    reg(path/"manifest.json",0,True)
    manifest=json.loads((path/"manifest.json").read_text())
    if manifest.get("format")!=1 or not REV.fullmatch(manifest.get("release","")) or not isinstance(manifest.get("schema"),int) or manifest["schema"]<1 or not isinstance(manifest.get("files"),dict):
        raise Refused("Invalid backup manifest")
    actual=set()
    for folder in (path/"data",path/"data/objects",path/"config"):
        directory(folder,0,True)
        for p in folder.iterdir():
            if p==path/"data/objects": continue
            if p==path/"data/audio":
                actual.update(str(f.relative_to(path)) for f in private_audio_files(p,0));continue
            reg(p,0,True);actual.add(str(p.relative_to(path)))
    if set(x.name for x in path.iterdir())!={"manifest.json","data","config"}:
        raise Refused("Unexpected backup root entry")
    if actual!=set(manifest["files"]) or "data/app.sqlite" not in actual:
        raise Refused("Backup file set differs")
    for name in sorted(actual):
        p=path/name;expected=manifest["files"][name]
        if p.stat().st_size!=expected["size"] or digest(p)!=expected["sha256"]: raise Refused("Backup digest mismatch: "+name)
    return manifest

def check_health(seconds=40):
    origin,port=read_runtime()
    client=urllib.request.build_opener(urllib.request.ProxyHandler({}))
    deadline=time.monotonic()+seconds
    while time.monotonic()<deadline:
        if active():
            try:
                req=urllib.request.Request("http://127.0.0.1:"+str(port)+"/healthz",headers={"Host":origin[8:],"X-Forwarded-Proto":"https"})
                with client.open(req,timeout=2) as r:
                    if r.status==200 and json.loads(r.read(1024))=={"status":"ok"}: return
            except (OSError,ValueError): pass
        time.sleep(1)
    raise Refused("Backend health check failed")

def admin_password():
    a=getpass.getpass("Administrator password: ")
    b=getpass.getpass("Confirm password: ")
    if a!=b or not 12<=len(a.encode())<=128 or any(c in a for c in "\r\n\x00") or not all(re.search(p,a) for p in (r"[A-Z]",r"[a-z]",r"[0-9]",r"[^A-Za-z0-9]")):
        raise Refused("Password mismatch or complexity failure")
    return (a+"\n").encode()

def admin_command(binary,action,user,password):
    run("runuser","-u",ACCOUNT,"--",binary,action,user,"--data-dir",DATA,input=password)

def install(args):
    if not args.binary or not args.origin: raise Refused("Install requires --binary and --origin")
    origin=origin_value(args.origin);port=port_value(args.port or 18080)
    for p in (APP,ETC,DATA,BACKUPS,UNIT):
        if not absent(p): raise Refused("Existing deployment path; no overwrite: "+str(p))
    try: pwd.getpwnam(ACCOUNT)
    except KeyError: pass
    else: raise Refused("Existing unmanaged service account")
    binary_check(args.binary);port_free(port)
    password=admin_password()
    uid,gid=account(True)
    ensure_dir(APP,0o755);ensure_dir(APP/"releases",0o755);ensure_dir(ETC);ensure_dir(DATA,0o700,uid,gid);ensure_dir(BACKUPS)
    key=stage_release(args.binary)
    schema_version(release_binary(key));select_release(key)
    atomic_bytes(ETC/"runtime.env",runtime_bytes(origin,port))
    atomic_bytes(ETC/"providers.env",(HERE/"providers.env.example").read_bytes())
    atomic_bytes(ETC/"managed-v1",b"SogouPromise deployment v1\n")
    atomic_bytes(UNIT,(HERE/"systemd/sogoupromise.service").read_bytes(),0o644)
    admin_command(release_binary(key),"--init-admin",args.admin,password)
    system("daemon-reload")
    system("enable","--now",SERVICE)
    check_health()
    print("Installed backend; configure HTTPS reverse proxy before external access.")
    print("Providers remain unconfigured. Open the HTTPS site after proxy setup.")

def offline(action):
    uid,gid=managed()
    was=active()
    system("stop",SERVICE);stopped()
    try:
        with store_lock(uid,gid): return action(uid,gid)
    finally:
        if was:
            system("start",SERVICE)
            check_health()

def change_release(args):
    uid,gid=managed()
    old=current()
    if args.action=="upgrade":
        if not args.binary: raise Refused("Upgrade requires --binary")
        new=stage_release(args.binary)
    else:
        new=args.release
        if not new or not REV.fullmatch(new): raise Refused("Rollback requires --release SHA256")
        directory(APP/"releases"/new,0)
    if new==old: print("Already selected");return
    binary=release_binary(new)
    binary_check(binary)
    if digest(binary)!=new: raise Refused("Release digest mismatch")
    old_schema=schema_version(release_binary(old));new_schema=schema_version(binary)
    migration=(args.action=="upgrade" and old_schema in (13,14,15) and new_schema in (14,15,16) and new_schema>old_schema and getattr(args,"allow_schema_upgrade",False))
    if new_schema!=old_schema and not migration: raise Refused("Schema change requires explicit migration; 13/14/15 to 14/15/16 requires --allow-schema-upgrade")
    was=active()
    system("stop",SERVICE);stopped()
    selected=False
    try:
        with store_lock(uid,gid):
            schema,_=backup_locked(uid,gid,old)
            if schema!=old_schema: raise Refused("Database schema does not match both releases")
            selected=True
            select_release(new)
        system("start",SERVICE);check_health()
    except BaseException:
        # Same-schema binary rollback only. Never restore old database over
        # new user data or reverse external provider side effects.
        system("stop",SERVICE);stopped()
        if migration and selected:
            raise Refused("Schema upgrade interrupted; new release and verified backup retained. Do not start the old binary or restore an older database over new data.")
        with store_lock(uid,gid):
            select_release(old)
        if was: system("start",SERVICE);check_health()
        raise
    if not was: system("stop",SERVICE);stopped()
    print("Selected release:",new,"previous:",old)

def config_domain(args):
    managed()
    if not args.origin: raise Refused("configure-domain requires --origin")
    old_origin,old_port=read_runtime();port=port_value(args.port or old_port)
    origin=origin_value(args.origin)
    was=active();system("stop",SERVICE);stopped()
    try:
        port_free(port)
        atomic_bytes(ETC/"runtime.env",runtime_bytes(origin,port))
        system("start",SERVICE);check_health()
    except BaseException:
        system("stop",SERVICE);stopped()
        atomic_bytes(ETC/"runtime.env",runtime_bytes(old_origin,old_port))
        if was: system("start",SERVICE);check_health()
        raise
    if not was: system("stop",SERVICE);stopped()
    print("Backend domain updated. Adjust DNS and HTTPS proxy separately; E1 devices may require reconfiguration and pairing.")

def reset_password(args):
    managed();password=admin_password()
    was=active();system("stop",SERVICE);stopped()
    try: admin_command(release_binary(current()),"--reset-password",args.admin,password)
    finally:
        if was: system("start",SERVICE);check_health()

def main():
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument("action",choices=("install","upgrade","rollback","backup","status","configure-domain","reset-password","nginx","verify-backup"))
    ap.add_argument("--binary",type=Path)
    ap.add_argument("--origin")
    ap.add_argument("--port",type=int)
    ap.add_argument("--admin",default="admin")
    ap.add_argument("--release")
    ap.add_argument("--backup-id")
    ap.add_argument("--yes",action="store_true")
    ap.add_argument("--allow-schema-upgrade",action="store_true",help="Explicitly permit supported 13/14/15 to 14/15/16; no automatic downgrade")
    args=ap.parse_args()
    if sys.platform!="linux" or os.geteuid()!=0: raise Refused("Linux root (sudo) and systemd required")
    os.umask(0o077)
    if args.action not in ("status","nginx","verify-backup") and not args.yes: raise Refused("Confirm the requested change with --yes")
    lock=os.open("/run/sogoupromise-deploy.lock",os.O_CREAT|os.O_RDWR|os.O_NOFOLLOW,0o600)
    try:
        s=os.fstat(lock)
        if not stat.S_ISREG(s.st_mode) or s.st_uid!=0 or s.st_nlink!=1 or s.st_mode&0o077: raise Refused("Unsafe deployment lock")
        fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
        if args.action=="install": install(args)
        elif args.action in ("upgrade","rollback"): change_release(args)
        elif args.action=="backup": offline(lambda uid,gid:backup_locked(uid,gid,current()))
        elif args.action=="configure-domain": config_domain(args)
        elif args.action=="reset-password": reset_password(args)
        elif args.action=="status":
            managed();o,p=read_runtime()
            print(json.dumps({"origin":o,"local_port":p,"release":current(),"active":active()},indent=2))
        elif args.action=="verify-backup":
            if not args.backup_id or not BACKUP_ID.fullmatch(args.backup_id): raise Refused("Use --backup-id with the exact backup directory name")
            directory(BACKUPS,0,True)
            m=verify_backup(BACKUPS/args.backup_id)
            print("Backup hashes verified; schema:",m["schema"],"release:",m["release"])
        elif args.action=="nginx":
            managed();_,port=read_runtime()
            print((HERE/"nginx/location.conf.example").read_text().replace("18080",str(port)))
    finally: os.close(lock)

if __name__=="__main__":
    try: main()
    except (OSError,ValueError,Refused,sqlite3.Error,subprocess.SubprocessError) as exc:
        print("ERROR:",exc,file=sys.stderr)
        print("Existing data and release backups are retained; inspect systemctl status sogoupromise and private backup directory.",file=sys.stderr)
        sys.exit(1)
