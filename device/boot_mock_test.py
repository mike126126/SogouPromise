"""Filesystem-only startup/fallback check, never accesses a real device."""
from pathlib import Path
import tempfile,subprocess
src=(Path(__file__).parent/'boot/launch.sh').read_text()
first='11111111-1111-1111-1111-111111111111'
second='22222222-2222-2222-2222-222222222222'
third='33333333-3333-3333-3333-333333333333'
with tempfile.TemporaryDirectory() as p:
 p=Path(p);ui=p/'ui';system=p/'system';entry=system/'SogouE1';oem=p/'OEM';boot=p/'boot_id'
 ui.mkdir();system.mkdir()
 for f,t in [(ui/'SogouE1','PREVIEW'),(ui/'e1-agent','AGENT'),(ui/'supervise.sh',''),(oem,'OEM')]:
  f.write_text('#!/bin/sh\n'+('echo '+t+'\n' if t else 'exit 0\n'));f.chmod(0o700)
 script=src.replace('/userdata/e1-ui-preview-v11',str(ui)).replace('/userdata/system/SogouE1',str(entry)).replace('/usr/bin/SogouE1',str(oem)).replace('/proc/sys/kernel/random/boot_id',str(boot))
 def arm():
  entry.write_text(script);entry.chmod(0o700)
 def run(b):
  boot.write_text(b+'\n')
  return subprocess.run([str(entry if entry.exists() else oem)],capture_output=True,text=True,check=True,timeout=10).stdout.strip()
 arm()
 for bid in [first,second,third]:
  assert run(bid)=='PREVIEW' and entry.exists()
 assert run(third)=='OEM' and not entry.exists()
 assert list(ui.glob('fallback.*/launcher.sh'))
 arm();(ui/'e1-agent').unlink()
 assert run(first)=='OEM' and not entry.exists()
 assert oem.read_text()=='#!/bin/sh\necho OEM\n'
print('PASS: three independent boots stay on runtime; same-boot crash or missing component returns to OEM; original untouched.')
