#!/usr/bin/env python3
"""Seed only an isolated CI fixture database. Never use on a real instance."""
import hashlib
from pathlib import Path
import sqlite3
import sys
import wave
import struct
import math
import time

root=Path(sys.argv[1]).resolve()
assert root.name=="data" and root.parent.name.startswith("sogou-c6-test-")
device="a"*32;record="b"*64
wav=root.parent/"sample.wav"
with wave.open(str(wav),"wb") as f:
    f.setnchannels(1);f.setsampwidth(2);f.setframerate(8000)
    f.writeframes(b"".join(struct.pack("<h",int(3000*math.sin(2*math.pi*440*i/8000))) for i in range(16000)))
raw=wav.read_bytes()
sha=hashlib.sha256(raw).hexdigest()
key=hashlib.sha256((device+"\0"+record+"\0wav\0"+sha).encode()).hexdigest()
p=root/"objects"/(key+".bin")
p.write_bytes(raw);p.chmod(0o600)
db=sqlite3.connect(root/"app.sqlite")
with db:
    db.execute("PRAGMA foreign_keys=ON")
    db.execute("INSERT INTO devices(id,token_hash,created) VALUES(?,?,?)",(device,"d"*64,int(time.time())))
    db.execute("INSERT INTO live_records VALUES(?,?,1,'2026-12-07 12:00')",(device,record))
    db.execute("INSERT INTO record_library(device_id,record_id,name,local_state) VALUES(?,?,?,'present')",(device,record,"集成测试录音"))
    db.execute("INSERT INTO device_library_status VALUES(?,'',85,?)",(device,int(time.time())))
    db.execute("INSERT INTO uploads VALUES(?,?, 'wav',?,?,?,?)",(device,record,sha,len(raw),len(raw),"c"*64))
    db.execute("INSERT INTO ai_jobs(device_id,record_id,kind,state,result) VALUES(?,?,'asr','done','第一段测试文字\n第二段测试文字')",(device,record))
db.close()
