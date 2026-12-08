#!/usr/bin/env python3
"""Read-only evidence report from your own offline E1 backup.

No audio or recording rows are read. Never run against a live OEM database.
No OEM QML or executable is exported; only matching call names and locations.
"""
import argparse
import hashlib
import json
import re
import sqlite3
from pathlib import Path

from build_ui import resources

HERE = Path(__file__).resolve().parent
CALL = re.compile(r"\b([A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*)*)\s*\(")
KEYWORD = re.compile(r"title|rename|delet|remov|record|memo|insert|restore|import|refresh|reload", re.I)
PAGES = ("DelRecordItemAlert.qml", "DelMemoItemAlert.qml", "RecordItemDelegate.qml",
         "MemoRowDelegate.qml", "FileDetailsPage.qml", "MyRecordsPage.qml", "MemoPage.qml",
         "PlayPage.qml", "MainView.qml")
SYMBOL_HINTS = ("updateTitleName", "getTitleName", "titleName", "deleteRecord",
                "removeRecord", "insertRecord", "addRecord", "restoreRecord", "record_table")

def audit_executable(path):
    manifest = json.loads((HERE / "patches" / "manifest.json").read_text())
    raw = path.read_bytes()
    digest = hashlib.sha256(raw).hexdigest()
    if digest != manifest["original"]:
        raise ValueError("Unsupported OEM executable; use the exact backed-up original.")
    evidence = []
    for (name, _lang, _country), (_offset, _size, _flags, content) in resources(raw).items():
        if name.rsplit("/", 1)[-1] not in PAGES:
            continue
        source = content.decode("utf-8")
        calls = [{"line": source.count("\n", 0, match.start()) + 1, "call": match.group(1)}
                 for match in CALL.finditer(source) if KEYWORD.search(match.group(1))]
        evidence.append({"resource": name, "sha256": hashlib.sha256(content).hexdigest(), "call_hints": calls})
    return {"sha256": digest, "symbol_substring_hints": [x for x in SYMBOL_HINTS if x.encode() in raw],
            "qml_resources": sorted(evidence, key=lambda item: item["resource"])}

def audit_db(path):
    path = path.resolve(strict=True)
    if not path.is_file():
        raise ValueError("Database backup is not a regular file.")
    for suffix in ("-wal", "-shm", "-journal"):
        if Path(str(path) + suffix).exists():
            raise ValueError("Backup has SQLite sidecars; use a consistent offline backup, never discard WAL.")
    # immutable is safe only for a consistent, offline, unchanging copy.
    before = path.stat()
    db = sqlite3.connect(path.as_uri() + "?mode=ro&immutable=1", uri=True)
    try:
        db.execute("PRAGMA query_only=ON")
        objects = db.execute("SELECT type,name,tbl_name,sql FROM sqlite_master "
                             "WHERE type IN ('table','index','trigger','view') ORDER BY type,name").fetchall()
        tables = {}
        for typ, name, _, _ in objects:
            if typ == "table":
                ident = '"' + name.replace('"', '""') + '"'
                tables[name] = {
                    "columns": db.execute("PRAGMA table_info(" + ident + ")").fetchall(),
                    "foreign_keys": db.execute("PRAGMA foreign_key_list(" + ident + ")").fetchall(),
                    "indexes": db.execute("PRAGMA index_list(" + ident + ")").fetchall(),
                }
        after = path.stat()
        if (before.st_ino, before.st_size, before.st_mtime_ns) != (after.st_ino, after.st_size, after.st_mtime_ns):
            raise ValueError("Database changed during audit; use an offline copy.")
        for suffix in ("-wal", "-shm", "-journal"):
            if Path(str(path) + suffix).exists():
                raise ValueError("SQLite sidecar appeared during audit.")
        return {"schema_version": db.execute("PRAGMA schema_version").fetchone()[0],
                "user_version": db.execute("PRAGMA user_version").fetchone()[0],
                "objects": [{"type": t, "name": n, "table": tbl, "ddl": ddl} for t,n,tbl,ddl in objects],
                "tables": tables, "record_table_present": "record_table" in tables}
    finally:
        db.close()

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--oem", type=Path, help="Exact original SogouE1 executable from your backup")
    parser.add_argument("--db", type=Path, help="Consistent offline E1-DATA.db backup, not live device DB")
    args = parser.parse_args()
    if not args.oem and not args.db:
        parser.error("Provide --oem and/or --db")
    report = {"warning": "Static evidence only; not proof of callable native APIs or successful writes."}
    try:
        if args.oem:
            report["executable"] = audit_executable(args.oem)
        if args.db:
            report["database"] = audit_db(args.db)
    except (OSError, ValueError, sqlite3.Error, AssertionError, UnicodeError) as exc:
        parser.exit(1, "Audit failed: " + str(exc) + "\n")
    print(json.dumps(report, ensure_ascii=False, indent=2))

if __name__ == "__main__":
    main()
