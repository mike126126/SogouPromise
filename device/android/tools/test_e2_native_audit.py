#!/usr/bin/env python3
import contextlib
import importlib.util
import io
from pathlib import Path
import struct
import unittest

spec=importlib.util.spec_from_file_location("audit",Path(__file__).with_name("e2-native-audit.py"))
audit=importlib.util.module_from_spec(spec)
spec.loader.exec_module(audit)

class AuditTest(unittest.TestCase):
    def test_vdex_010_section_bounds(self):
        dex=bytearray(112)
        dex[:8]=b"dex\n035\0"
        struct.pack_into("<I",dex,32,len(dex))
        vdex=b"vdex010\0"+struct.pack("<IIII",1,len(dex),0,0)+bytes(4)+dex
        buf=io.StringIO()
        with contextlib.redirect_stdout(buf):
            audit.inspect_vdex(vdex)
            self.assertEqual(list(audit.dex_signatures(dex)),[])
            with self.assertRaises(ValueError):
                audit.inspect_vdex(vdex[:-1])
        self.assertIn("VDEX_EXTRACTED = 1",buf.getvalue())
if __name__=="__main__":
    unittest.main()
