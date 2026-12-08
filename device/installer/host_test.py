"""Cross-platform installer host tests; no real E1 or OEM files required."""
import hashlib
import json
import os
from pathlib import Path
import struct
import sys
import tempfile
import unittest
from unittest import mock
import zlib

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(HERE.parent / "ui"))
import maintain_e1 as installer
import build_ui
from maintenance_test import PrebuiltTests  # Run prebuilt package checks on every host.


class HostTests(unittest.TestCase):
    def test_windows_private_temp_requires_python_313(self):
        with mock.patch.object(installer.sys, "platform", "win32"):
            with mock.patch.object(installer.sys, "version_info", (3, 12, 9)):
                with self.assertRaisesRegex(installer.Refused, "Python 3.13"):
                    installer.configure_host()
            with mock.patch.object(installer.sys, "version_info", (3, 13, 0)), mock.patch.object(installer.os, "umask") as umask:
                installer.configure_host()
                umask.assert_not_called()
        with mock.patch.object(installer.sys, "platform", "linux"), mock.patch.object(installer.os, "umask") as umask:
            installer.configure_host()
            umask.assert_called_once_with(0o077)
        with mock.patch.object(installer.sys, "platform", "unrecognized"):
            with self.assertRaises(installer.Refused):
                installer.configure_host()

    def test_shell_command_and_local_path_passed_without_host_shell(self):
        # Actual native child process tests Windows argv quoting, spaces, and
        # non-ASCII paths. Remote commands are opaque to the host shell.
        with tempfile.TemporaryDirectory(prefix="E1 测试 ") as folder:
            path = Path(folder)
            echo = path / "fake adb.py"
            echo.write_text("import json,sys\nprint(json.dumps(sys.argv[1:], ensure_ascii=True))\n", encoding="utf-8")
            adb = installer.ADB(sys.executable, "test-device")
            adb.prefix.insert(1, str(echo))
            local = str(path / "本机文件 SogouE1")
            command = 'p="/userdata/a b"; printf "%s\\n" "$p"'
            self.assertEqual(json.loads(adb.call("shell", command)), ["-s", "test-device", "shell", command])
            self.assertEqual(json.loads(adb.call("push", local, "/userdata/test")), ["-s", "test-device", "push", local, "/userdata/test"])

    def test_crlf_shell_script_refused_before_device_access(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            device = root / "device"
            inst = device / "installer"
            boot = device / "boot"
            inst.mkdir(parents=True)
            boot.mkdir()
            for f in (boot / "launch.sh", boot / "supervise.sh", inst / "transaction.sh"):
                f.write_bytes(b"#!/bin/sh\nexit 0\n")
            with mock.patch.object(installer, "DEVICE", device), mock.patch.object(installer, "HERE", inst):
                installer.validate_package_scripts()
                for f in (boot / "launch.sh", boot / "supervise.sh", inst / "transaction.sh"):
                    f.write_bytes(b"#!/bin/sh\r\nexit 0\r\n")
                    with self.assertRaisesRegex(installer.Refused, "LF required"):
                        installer.validate_package_scripts()
                    f.write_bytes(b"#!/bin/sh\nexit 0\n")

    def test_install_and_rollback_manifest_bytes_identical(self):
        with tempfile.TemporaryDirectory(prefix="E1 manifest ") as folder:
            work = Path(folder)
            stage = work / "runtime"
            stage.mkdir()
            for name in installer.FILES:
                (stage / name).write_bytes((name + "\n").encode("ascii"))
            expected = installer.manifest_text(stage).encode("ascii")
            adb = mock.Mock()
            pushed = {}
            def push(local, remote):
                pushed[remote] = local.read_bytes()
            adb.push.side_effect = push
            tx = installer.BASE + "/txn." + "1" * 32
            value = installer.stage_local(adb, tx, stage, work)
            self.assertEqual(pushed[tx + "/new.sha256"], expected)
            self.assertNotIn(b"\r", expected)
            self.assertEqual(value, hashlib.sha256(expected).hexdigest())
            adb.shell.side_effect = [expected.decode("ascii"), "1"]
            adb.sha.side_effect = lambda path: installer.digest(stage / path.rsplit("/", 1)[-1])
            value = installer.stage_backup(adb, tx, "2" * 32, work)
            self.assertEqual(pushed[tx + "/new.sha256"], expected)
            self.assertEqual(value, hashlib.sha256(expected).hexdigest())

    def test_ui_reconstruction_utf8_exclusive_output_and_hashes(self):
        # Tiny synthetic resource fixture; no copyrighted OEM bytes.
        with tempfile.TemporaryDirectory(prefix="E1 中文 ") as folder:
            root = Path(folder)
            patches = root / "patches"
            patches.mkdir()
            oem, output = root / "OEM 原始", root / "适配输出"
            original = b"\x00" * 132
            oem.write_bytes(original)
            source = "旧文本".encode("utf-8")
            new = "测试中文及权限".encode("utf-8")
            old_resource = {("/sogou/qmls/Test.qml", 0, 0): (0, 128, 1, source)}
            new_resource = {("/sogou/qmls/Test.qml", 0, 0): (0, 128, 1, new)}
            payload = struct.pack(">I", len(new)) + zlib.compress(new, 9)
            block = struct.pack(">I", len(payload)) + payload + bytes(128 - len(payload))
            manifest = {"original": build_ui.sha(original), "patched": build_ui.sha(block),
                        "resource_count": 1, "unchanged_resources": 0, "patches": ["Test.json"]}
            recipe = {"file": "Test.qml", "source_sha256": build_ui.sha(source), "qml_sha256": build_ui.sha(new),
                      "offset": 0, "slot_bytes": 132, "ops": [{"insert": new.decode("utf-8")}],
                      "sha256": build_ui.sha(block)}
            (patches / "manifest.json").write_text(json.dumps(manifest), encoding="utf-8")
            (patches / "Test.json").write_text(json.dumps(recipe, ensure_ascii=False), encoding="utf-8")
            with mock.patch.object(build_ui, "resources", side_effect=[old_resource, new_resource]):
                self.assertEqual(build_ui.build(oem, patches, output), block)
            self.assertEqual(output.read_bytes(), block)
            self.assertEqual(oem.read_bytes(), original)
            with mock.patch.object(build_ui, "resources", side_effect=[old_resource, new_resource]):
                with self.assertRaises(FileExistsError):
                    build_ui.build(oem, patches, output)
            recipe["sha256"] = "0" * 64
            (patches / "Test.json").write_text(json.dumps(recipe, ensure_ascii=False), encoding="utf-8")
            with mock.patch.object(build_ui, "resources", return_value=old_resource):
                with self.assertRaisesRegex(ValueError, "Compressed slot hash mismatch"):
                    build_ui.build(oem, patches, root / "rejected")
            self.assertFalse((root / "rejected").exists())

    def test_installer_windows_status_and_preflight_fail_closed(self):
        # Status uses the same validation and OEM preflight on Windows;
        # failed preflight must prevent any transaction or file transfer.
        with mock.patch.object(installer.sys, "platform", "win32"), mock.patch.object(installer.sys, "version_info", (3, 13, 0)), mock.patch.object(installer, "ADB") as cls:
            adb = cls.return_value
            adb.preflight.return_value = ("boot", "absent", "oem")
            adb.status.return_value = {"running": "oem", "next_boot": "OEM"}
            self.assertEqual(installer.main(["status", "--serial", "test-device", "--adb", "adb.exe"]), 0)
            cls.assert_called_once_with("adb.exe", "test-device")
            adb.transaction.assert_not_called()
            adb.preflight.side_effect = installer.Refused("Unsupported OEM executable")
            with self.assertRaisesRegex(installer.Refused, "Unsupported OEM"):
                installer.main(["install", "--serial", "test-device", "--adb", "adb.exe", "--yes"])
            adb.transaction.assert_not_called()
            adb.push.assert_not_called()


    def test_full_windows_maintenance_dispatch(self):
        # Exercise the shared CLI action dispatch and state transitions on
        # the host without sending any commands to real hardware.
        with tempfile.TemporaryDirectory(prefix="E1 host ") as folder:
            stage = Path(folder)
            for name in installer.FILES:
                (stage / name).write_bytes(b"synthetic")
            with mock.patch.object(installer.sys, "platform", "win32"), mock.patch.object(installer.sys, "version_info", (3, 13, 0)), mock.patch.object(installer, "ADB") as cls, mock.patch.object(installer, "build", return_value=stage) as build, mock.patch.object(installer, "stage_local", return_value="local-hash"), mock.patch.object(installer, "stage_backup", return_value="backup-hash"), mock.patch.object(installer, "invoke") as invoke:
                adb = cls.return_value
                base_args = ["--serial", "test-device", "--adb", "adb.exe", "--yes"]
                adb.preflight.return_value = ("boot", "absent", "oem")
                adb.transaction.return_value = "/userdata/test-transaction"
                for action, expected in (("install", "local-hash"), ("upgrade", "local-hash"), ("restore", None), ("uninstall", "-"), ("rollback", "backup-hash")):
                    with self.subTest(action=action):
                        invoke.reset_mock()
                        args = [action] + base_args
                        if action == "rollback":
                            args += ["--transaction", "2" * 32]
                        if action == "restore":
                            adb.preflight.return_value = ("boot", "known-hook", "patched")
                            expected = "-"
                        else:
                            adb.preflight.return_value = ("boot", "absent", "oem")
                        self.assertEqual(installer.main(args), 0)
                        invoke.assert_called_once()
                        self.assertEqual(invoke.call_args.args[2], action)
                        self.assertEqual(invoke.call_args.args[-1], expected)
                build.reset_mock()
                invoke.reset_mock()
                adb.preflight.return_value = ("boot", "known-hook", "patched")
                self.assertEqual(installer.main(["upgrade"] + base_args), 0)
                build.assert_not_called()
                self.assertEqual(invoke.call_args.args[2], "restore")


if __name__ == "__main__":
    unittest.main()
