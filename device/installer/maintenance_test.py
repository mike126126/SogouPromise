"""C3 shell transaction regression tests on synthetic files only."""
import hashlib
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest import mock
import json
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import maintain_e1 as installer

def sha(p):
    return hashlib.sha256(p.read_bytes()).hexdigest()

class TransactionTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.user = self.root / "userdata"
        self.ui = self.user / "e1-ui-preview-v11"
        self.base = self.user / "sogoupromise-maintenance"
        self.entry = self.user / "system/SogouE1"
        self.state = self.user / "e1-managed-preview-v07/state"
        self.oem = self.root / "usr/bin/SogouE1"
        self.proc = self.root / "proc"
        for d in (self.base, self.entry.parent, self.oem.parent, self.proc/"1", self.proc/"self", self.proc/"sys/kernel/random", self.root/"run", self.root/"etc"):
            d.mkdir(parents=True, exist_ok=True)
        self.oem.write_text("original firmware")
        for n in ("SogouLunch.sh", "SogouLunchProbe.sh"):
            (self.oem.parent/n).write_text(n)
        (self.proc/"1/exe").symlink_to(self.oem)
        self.boot = "11111111-1111-1111-1111-111111111111"
        (self.proc/"sys/kernel/random/boot_id").write_text(self.boot+"\n")
        self.mountinfo = self.proc/"self/mountinfo"
        self.mountinfo.write_text("1 0 8:1 / / rw - ext4 /dev/root rw\n" + f"2 1 8:2 / {self.user} rw - ext4 /dev/data rw\n")
        (self.root/"etc/inittab").write_text("::respawn:"+str(self.oem.parent/"SogouLunchProbe.sh")+"\n")
        self.record = self.user/"original-recording.mp3"
        self.record.write_bytes(b"private original")
        self.source = (HERE/"transaction.sh").read_text()
        # Substitute fixture paths and OEM digests, not transaction logic.
        for prefix in ("/userdata", "/usr/bin/Sogou", "/proc", "/run", "/etc/inittab", "/oem"):
            self.source = self.source.replace(prefix, str(self.root)+prefix)
        self.source = self.source.replace("$(id -u)", "0").replace("$(uname -m)", "aarch64")
        self.source = self.source.replace("2a2914cf3a8a40a729792047653504ce4ac57de6429a2d1e9e801857e7292ffe",sha(self.oem.parent/"SogouLunch.sh"))
        self.source = self.source.replace("aea82851fa037bdd6d2ebfcbec640186920251c4983755c390caee8b34ad31bc",sha(self.oem.parent/"SogouLunchProbe.sh"))
        self.source = self.source.replace("sync_all(){ sync; }","sync_all(){ :; }")
        # The real filesystem space check is independent of test host capacity.
        self.source = self.source.replace("free=$(df -k "+str(self.user)+" | awk 'END{print $4}')","free=1048576")
        self.files = {f: ("#!/bin/sh\nexit 0\n" if f=="e1-agent" else f+"\n").encode() for f in installer.FILES}
        self.hashes = {f:hashlib.sha256(v).hexdigest() for f,v in self.files.items()}
        self.previous=b"prior verified UI"
        self.source=self.source.replace("b029872f3b9fcb0a4d4b80bbe00b8fe8fbc16092e0ad8c82a012f5ec11afad76",hashlib.sha256(self.previous).hexdigest())
        self.launch = self.hashes["launch.sh"]
        self.script = self.root/"transaction.sh"
        self.script.write_text(self.source)
        self.n=0

    def stage(self, version=None):
        self.n += 1
        tx=self.base/("txn."+format(self.n,"032x"))
        tx.mkdir()
        if version is not None:
            folder=tx/"new-ui"
            folder.mkdir()
            for f,data in self.files.items():
                if f=="e1-agent":
                    data=("#!/bin/sh\n# "+version+"\nexit 0\n").encode()
                p=folder/f
                p.write_bytes(data)
                p.chmod(0o700)
            (tx/"new.sha256").write_text(installer.manifest_text(folder))
        return tx

    def invoke(self, mode, tx, old=None, expected=0, fault=False, env=None):
        if old is None:
            old=sha(self.entry) if self.entry.exists() else "absent"
        mh=sha(tx/"new.sha256") if (tx/"new.sha256").exists() else "-"
        script=self.script
        if fault:
            script=self.root/"failure.sh"
            script.write_text(self.source.replace('mv "$TX/new-ui" "$UI"','false # simulated publish failure'))
        p=subprocess.run(["sh",str(script),mode,str(tx),self.boot,old,sha(self.oem),self.hashes["SogouE1"],self.launch,self.hashes["supervise.sh"],mh],capture_output=True,text=True,timeout=20,env=env)
        self.assertEqual(p.returncode,expected,p.stdout+p.stderr)
        self.assertEqual(self.record.read_bytes(),b"private original")
        self.assertEqual(self.oem.read_text(),"original firmware")
        return p

    def install(self):
        tx=self.stage("first")
        self.invoke("install",tx)
        self.assertEqual(sha(self.entry),self.launch)
        self.assertTrue((tx/"committed").exists())
        (self.state/"managed.json").write_text("private binding")
        return tx

    def test_install_upgrade_uninstall_restore_and_rollback(self):
        self.install()
        original=sha(self.ui/"e1-agent")
        restore=self.stage()
        self.invoke("restore",restore)
        self.assertFalse(self.entry.exists())
        self.assertTrue(self.ui.exists())
        upgrade=self.stage("second")
        self.invoke("upgrade",upgrade)
        self.assertNotEqual(sha(self.ui/"e1-agent"),original)
        self.assertEqual(sha(upgrade/"old-ui/e1-agent"),original)
        self.assertEqual((self.state/"managed.json").read_text(),"private binding")
        rollback=self.stage("first")
        self.invoke("rollback",rollback)
        self.assertEqual(sha(self.ui/"e1-agent"),original)
        uninstall=self.stage()
        self.invoke("uninstall",uninstall)
        self.assertFalse(self.entry.exists())
        self.assertFalse(self.ui.exists())
        self.assertEqual(sha(uninstall/"old-ui/e1-agent"),original)
        self.assertEqual((self.state/"managed.json").read_text(),"private binding")

    def test_prior_verified_ui_upgrade_and_rollback(self):
        self.install()
        # Existing release is the exact approved previous UI, not the new SHA.
        (self.ui/"SogouE1").write_bytes(self.previous)
        old=sha(self.ui/"SogouE1")
        upgrade=self.stage("new")
        self.invoke("upgrade",upgrade)
        self.assertEqual(sha(upgrade/"old-ui/SogouE1"),old)
        self.assertEqual(sha(self.ui/"SogouE1"),self.hashes["SogouE1"])
        # An old staged UI must only be accepted for explicit rollback.
        rollback=self.stage("prior")
        (rollback/"new-ui/SogouE1").write_bytes(self.previous)
        (rollback/"new.sha256").write_text(installer.manifest_text(rollback/"new-ui"))
        self.invoke("rollback",rollback)
        self.assertEqual(sha(self.ui/"SogouE1"),old)
        (self.ui/"SogouE1").write_bytes(b"unknown executable")
        self.invoke("upgrade",self.stage("blocked"),expected=1)
        self.assertEqual((self.ui/"SogouE1").read_bytes(),b"unknown executable")

    def test_publish_failure_rolls_back(self):
        self.install()
        original=sha(self.ui/"e1-agent")
        tx=self.stage("broken")
        self.invoke("upgrade",tx,expected=1,fault=True)
        self.assertEqual(sha(self.entry),self.launch)
        self.assertEqual(sha(self.ui/"e1-agent"),original)
        self.assertFalse((tx/"committed").exists())

    def test_corrupt_stage_refused_before_disarm(self):
        self.install()
        original=sha(self.ui/"e1-agent")
        tx=self.stage("second")
        (tx/"new-ui/e1-agent").write_text("corrupted")
        self.invoke("upgrade",tx,expected=1)
        self.assertEqual(sha(self.entry),self.launch)
        self.assertEqual(sha(self.ui/"e1-agent"),original)

    def test_unknown_hook_and_live_runtime_refused(self):
        self.install()
        self.entry.write_text("foreign override")
        tx=self.stage("second")
        self.invoke("upgrade",tx,expected=1)
        self.assertEqual(self.entry.read_text(),"foreign override")
        self.entry.write_bytes(self.files["launch.sh"])
        (self.proc/"2").mkdir()
        (self.proc/"2/exe").symlink_to(self.ui/"e1-agent")
        self.invoke("upgrade",self.stage("third"),expected=1)
        self.assertTrue(self.entry.exists())
        self.invoke("restore",self.stage())
        self.assertFalse(self.entry.exists())
        self.assertTrue(self.ui.exists())

    def test_no_stat_required(self):
        # Simulate an OEM image without stat; the transaction must never invoke it.
        bin_dir=self.root/"bin"
        bin_dir.mkdir()
        stat=bin_dir/"stat"
        marker=self.root/"stat-invoked"
        stat.write_text(f"#!/bin/sh\ntouch '{marker}'\nexit 127\n")
        stat.chmod(0o700)
        env=dict(os.environ,PATH=str(bin_dir)+os.pathsep+os.environ["PATH"])
        self.invoke("install",self.stage("first"),env=env)
        self.assertFalse(marker.exists())

    def test_mountinfo_fail_closed(self):
        self.install()
        original=self.mountinfo.read_text()
        for invalid in ("", "malformed\n", f"2 1 8:2 / {self.user} rw - ext4 /dev/data rw\n"):
            with self.subTest(mountinfo=invalid):
                self.mountinfo.write_text(invalid)
                self.invoke("restore",self.stage(),expected=1)
                self.assertTrue(self.entry.exists())
        self.mountinfo.unlink()
        self.invoke("restore",self.stage(),expected=1)
        self.assertTrue(self.entry.exists())
        for path in (self.entry.parent, self.ui, self.ui/"e1-agent", self.base, self.base/"txn.fake"):
            with self.subTest(path=path):
                # Same-device bind mounts are unsafe too.
                self.mountinfo.write_text(original+f"3 2 8:2 /bind {path} rw - ext4 /dev/data rw\n")
                self.invoke("upgrade",self.stage("blocked"),expected=1)
                self.assertTrue(self.entry.exists())
        self.mountinfo.write_text(original)
        self.invoke("restore",self.stage())
        self.assertFalse(self.entry.exists())

    def test_manifest_paths_refused(self):
        tx=self.stage("first")
        raw=(tx/"new.sha256").read_text()
        self.assertEqual(len(installer.parse_manifest(raw)),len(installer.FILES))
        with self.assertRaises(installer.Refused):
            installer.parse_manifest(raw.replace("  SogouE1","  ../SogouE1"))
        with self.assertRaises(installer.Refused):
            installer.parse_manifest(raw+"\nextra")

class PrebuiltTests(unittest.TestCase):
    def test_reuse_verified_UI_and_prebuilt_without_Go(self):
        with tempfile.TemporaryDirectory() as root:
            root=Path(root)
            device=root/"device"
            (device/"ui/patches").mkdir(parents=True)
            (device/"ui/components").mkdir()
            (device/"boot").mkdir()
            (device/"prebuilt").mkdir()
            original=root/"installed"
            original.write_bytes(b"exact compatible UI")
            (device/"ui/patches/manifest.json").write_text(json.dumps({"patched":sha(original)}))
            for f in installer.FILES:
                if f.endswith(".qml"):
                    (device/"ui/components"/f).write_text(f)
                elif f.endswith(".sh"):
                    (device/"boot"/f).write_text(f)
            # Synthetic ELF headers: enough to verify the package checker without
            # running ARM executables on the host or distributing OEM bytes.
            elf=bytearray(20);elf[:6]=b"\x7fELF\x02\x01";elf[18:20]=(183).to_bytes(2,"little")
            for f in ("e1-agent","e1-time-helper"):
                (device/"prebuilt"/f).write_bytes(bytes(elf))
            (device/"prebuilt/SHA256SUMS").write_text("".join(sha(device/"prebuilt"/f)+"  "+f+"\n" for f in ("e1-agent","e1-time-helper")))
            adb=mock.Mock()
            adb.sha.return_value=sha(original)
            def pull(action,src,dst,**kw):
                self.assertEqual(src,installer.UI+"/SogouE1")
                Path(dst).write_bytes(original.read_bytes())
            adb.call.side_effect=pull
            work=root/"work";work.mkdir()
            with mock.patch.object(installer,"DEVICE",device), mock.patch.object(installer,"run_local",side_effect=AssertionError("must not build")):
                stage=installer.build(adb,work,"unused")
                self.assertEqual(sha(stage/"SogouE1"),sha(original))
                self.assertEqual((stage/"e1-agent").read_bytes(),bytes(elf))
                (device/"prebuilt/e1-agent").write_bytes(b"corrupt")
                second=root/"second";second.mkdir()
                with self.assertRaisesRegex(installer.Refused,"checksum mismatch"):
                    installer.build(adb,second,"unused")

if __name__=="__main__":
    unittest.main()
