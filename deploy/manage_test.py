"""C4 deployment tests: only temporary files and mocked service operations."""
import importlib.util
import json
import os
from pathlib import Path
import sqlite3
import tempfile
import unittest
from unittest.mock import patch

HERE=Path(__file__).resolve().parent
spec=importlib.util.spec_from_file_location("manager",HERE/"manage.py")
m=importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)

class DeploymentTests(unittest.TestCase):
    def test_origin_and_port(self):
        self.assertEqual(m.runtime_bytes("https://record.example.com",18080),
                         b"SOGOU_ORIGIN=https://record.example.com\nSOGOU_LISTEN=127.0.0.1:18080\n")
        for invalid in ("http://example.com","https://Example.com","https://a.example/path","https://a.example:443","https://127.0.0.1","https://a.example\nX=1","https://-a.example","https://a.example.","https://user@a.example"):
            with self.subTest(invalid=invalid),self.assertRaises(m.Refused):m.origin_value(invalid)
        for invalid in (0,80,65536,-1):
            with self.assertRaises(m.Refused):m.port_value(invalid)

    def test_database_copy_with_uncheckpointed_wal(self):
        with tempfile.TemporaryDirectory() as d:
            d=Path(d);source=d/"source";source.mkdir();dest=d/"copy";dest.mkdir()
            db=sqlite3.connect(source/"app.sqlite")
            try:
                db.execute("PRAGMA journal_mode=WAL")
                db.execute("PRAGMA wal_autocheckpoint=0")
                db.execute("PRAGMA user_version=6")
                db.execute("CREATE TABLE test(value TEXT)")
                db.execute("INSERT INTO test VALUES('pending-record')")
                db.commit()
                # Test fixture alone uses a live but quiescent source to force
                # nonempty WAL; actual deployment requires stopped service/lock.
                import shutil
                for p in source.iterdir():shutil.copyfile(p,dest/p.name)
                self.assertEqual(m.inspect_copy(dest/"app.sqlite"),6)
                copy=sqlite3.connect(dest/"app.sqlite")
                try:self.assertEqual(copy.execute("SELECT value FROM test").fetchone(),("pending-record",))
                finally:copy.close()
                self.assertGreater((source/"app.sqlite-wal").stat().st_size,0)
            finally:db.close()

    def test_atomic_config_and_symlink_rejection(self):
        with tempfile.TemporaryDirectory() as d:
            p=Path(d)/"runtime.env";m.atomic_bytes(p,b"private")
            self.assertEqual(p.read_bytes(),b"private")
            self.assertEqual(p.stat().st_mode&0o777,0o600)
            target=Path(d)/"original";target.write_bytes(b"keep")
            p.unlink();p.symlink_to(target)
            with self.assertRaises(m.Refused):m.atomic_bytes(p,b"replace")
            self.assertEqual(target.read_bytes(),b"keep")

    def test_release_rollback_on_health_failure(self):
        old="a"*64;new="b"*64
        from types import SimpleNamespace
        import contextlib
        events=[]
        with patch.object(m,"managed",return_value=(100,100)),patch.object(m,"current",return_value=old),patch.object(m,"stage_release",return_value=new),patch.object(m,"binary_check"),patch.object(m,"digest",return_value=new),patch.object(m,"schema_version",return_value=6),patch.object(m,"active",return_value=True),patch.object(m,"system",side_effect=lambda *a,**kw:events.append(a)),patch.object(m,"stopped"),patch.object(m,"store_lock",side_effect=lambda *a:contextlib.nullcontext()),patch.object(m,"backup_locked",return_value=(6,Path("/private/backup"))),patch.object(m,"select_release",side_effect=lambda k:events.append(("select",k))),patch.object(m,"check_health",side_effect=[m.Refused("unhealthy"),None]):
            with self.assertRaises(m.Refused):m.change_release(SimpleNamespace(action="upgrade",binary=Path("trusted")))
        self.assertEqual(events,[("stop",m.SERVICE),("select",new),("start",m.SERVICE),("stop",m.SERVICE),("select",old),("start",m.SERVICE)])

    def test_schema_mismatch_never_stops_service(self):
        from types import SimpleNamespace
        with patch.object(m,"managed",return_value=(100,100)),patch.object(m,"current",return_value="a"*64),patch.object(m,"stage_release",return_value="b"*64),patch.object(m,"binary_check"),patch.object(m,"digest",return_value="b"*64),patch.object(m,"schema_version",side_effect=[6,7]),patch.object(m,"system") as system:
            with self.assertRaises(m.Refused):m.change_release(SimpleNamespace(action="upgrade",binary=Path("trusted")))
            system.assert_not_called()

    def test_proxy_and_unit_contract(self):
        unit=(HERE/"systemd/sogoupromise.service").read_text()
        self.assertIn("User=sogoupromise",unit)
        self.assertIn("--behind-proxy",unit)
        self.assertIn("ReadWritePaths=/var/lib/sogoupromise",unit)
        self.assertIn("ProtectSystem=strict",unit)
        proxy=(HERE/"nginx/location.conf.example").read_text()
        for setting in ("127.0.0.1:18080","Host $http_host","X-Forwarded-Proto https","proxy_cache off","proxy_buffering off","client_max_body_size 25m"):
            self.assertIn(setting,proxy)

if __name__=="__main__":unittest.main()
