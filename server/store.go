package main

import (
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "errors"
 "fmt"
 "net/url"
 "os"
 "path/filepath"
 "sync"
 "syscall"
 _ "modernc.org/sqlite"
)

type store struct{
 db *sql.DB
 root string
 lock *os.File
 mu sync.Mutex
 imageMu sync.Mutex
 phaseB *stageB
 storage *storagePolicy
 editSlots chan struct{}
}
const databaseSchemaVersion = 16
const schemaSQL = `
CREATE TABLE IF NOT EXISTS admin (
 id INTEGER PRIMARY KEY CHECK(id=1), username TEXT NOT NULL,
 salt TEXT NOT NULL, password_hash TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
 token_hash TEXT PRIMARY KEY, csrf_hash TEXT NOT NULL, expires INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS devices (
 id TEXT PRIMARY KEY, token_hash TEXT NOT NULL UNIQUE,
 created INTEGER NOT NULL, revoked INTEGER NOT NULL DEFAULT 0
);
-- Additive metadata table: old E1 device rows, tokens and recordings stay intact.
CREATE TABLE IF NOT EXISTS device_models (
 device_id TEXT PRIMARY KEY REFERENCES devices(id),
 model TEXT NOT NULL CHECK(model IN ('E1','E2','S1'))
);
CREATE TABLE IF NOT EXISTS pair_grants (
 grant_hash TEXT PRIMARY KEY, device_id TEXT NOT NULL, nonce TEXT NOT NULL,
 expires INTEGER NOT NULL, used_token_hash TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS pair_sessions (
 nonce TEXT PRIMARY KEY, device_id TEXT NOT NULL, public_key TEXT NOT NULL,
 secret_hash TEXT NOT NULL, poll_hash TEXT NOT NULL, expires INTEGER NOT NULL,
 envelope BLOB NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS pair_sessions_expiry ON pair_sessions(expires);
CREATE TABLE IF NOT EXISTS uploads (
 device_id TEXT NOT NULL REFERENCES devices(id), record_id TEXT NOT NULL,
 format TEXT NOT NULL CHECK(format IN ('mp3','wav','m4a','aac','flac')), sha256 TEXT NOT NULL,
 size INTEGER NOT NULL CHECK(size>0), offset INTEGER NOT NULL DEFAULT 0 CHECK(offset>=0 AND offset<=size),
 receipt TEXT NOT NULL DEFAULT '',
 PRIMARY KEY(device_id,record_id,format,sha256)
);
CREATE INDEX IF NOT EXISTS uploads_committed ON uploads(device_id,record_id,format,receipt);
CREATE TABLE IF NOT EXISTS live_records (
 device_id TEXT NOT NULL REFERENCES devices(id), record_id TEXT NOT NULL,
 record_type INTEGER NOT NULL, created TEXT NOT NULL,
 PRIMARY KEY(device_id,record_id)
);

`
func openStore(root string)(*store,error){
 abs,e:=filepath.Abs(root);if e!=nil{return nil,e}
 if e=os.MkdirAll(abs,0700);e!=nil{return nil,e}
 st,e:=os.Lstat(abs);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return nil,errors.New("data directory must be private and not a symlink")}
 for _,p:=range []string{"objects","server.lock","app.sqlite"}{
  if f,er:=os.Lstat(filepath.Join(abs,p));er==nil&&f.Mode()&os.ModeSymlink!=0{return nil,errors.New("symlink in data directory")}
 }
 if e=os.MkdirAll(filepath.Join(abs,"objects"),0700);e!=nil{return nil,e}
 lock,e:=os.OpenFile(filepath.Join(abs,"server.lock"),os.O_CREATE|os.O_RDWR,0600);if e!=nil{return nil,e}
 if e=syscall.Flock(int(lock.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{lock.Close();return nil,errors.New("another server uses this data directory")}
 clean:=func(){lock.Close()}
 // Apply connection PRAGMAs each time the database/sql pool opens a connection.
 u:=url.URL{Scheme:"file",Path:filepath.Join(abs,"app.sqlite")}
 q:=url.Values{};q.Add("_pragma","busy_timeout(5000)");q.Add("_pragma","foreign_keys(ON)");q.Add("_pragma","synchronous(FULL)")
 u.RawQuery=q.Encode()
 db,e:=sql.Open("sqlite",u.String());if e!=nil{clean();return nil,e}
 db.SetMaxOpenConns(1);db.SetMaxIdleConns(1)
 fail:=func(e error)(*store,error){db.Close();clean();return nil,e}
 var mode string
 if e=db.QueryRow("PRAGMA journal_mode=WAL").Scan(&mode);e!=nil||mode!="wal"{return fail(errors.New("SQLite WAL unavailable"))}
 var ver int
 if e=db.QueryRow("PRAGMA user_version").Scan(&ver);e!=nil{return fail(e)}
 if ver<0||ver>databaseSchemaVersion{return fail(errors.New("unsupported database version"))}
 if ver>0&&ver<12{if _,e=db.Exec("PRAGMA foreign_keys=OFF");e!=nil{return fail(e)}}
 tx,e:=db.Begin();if e!=nil{return fail(e)}
 if _,e=tx.Exec(schemaSQL);e!=nil{tx.Rollback();return fail(e)}
 if ver>0&&ver<12{
  if _,e=tx.Exec(`CREATE TABLE uploads_v12 (
 device_id TEXT NOT NULL REFERENCES devices(id), record_id TEXT NOT NULL,
 format TEXT NOT NULL CHECK(format IN ('mp3','wav','m4a','aac','flac')), sha256 TEXT NOT NULL,
 size INTEGER NOT NULL CHECK(size>0), offset INTEGER NOT NULL DEFAULT 0 CHECK(offset>=0 AND offset<=size),
 receipt TEXT NOT NULL DEFAULT '', PRIMARY KEY(device_id,record_id,format,sha256));
 INSERT INTO uploads_v12 SELECT * FROM uploads;
 DROP TABLE uploads; ALTER TABLE uploads_v12 RENAME TO uploads;
 CREATE INDEX uploads_committed ON uploads(device_id,record_id,format,receipt);`);e!=nil{tx.Rollback();return fail(e)}
 }
 if _,e=tx.Exec(librarySchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(stageBSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(androidIngestSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(androidCompanionSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(imageDocumentSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(imageAISchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec("UPDATE image_ai_jobs SET state='queued',next_at=0,attempts=0,error='' WHERE state='done' AND EXISTS(SELECT 1 FROM image_record_links i WHERE i.device_id=image_ai_jobs.device_id AND i.document_id=image_ai_jobs.document_id) AND NOT EXISTS(SELECT 1 FROM recording_image_fusions f WHERE f.device_id=image_ai_jobs.device_id AND f.document_id=image_ai_jobs.document_id)");e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec("INSERT OR IGNORE INTO image_ai_jobs(device_id,document_id) SELECT device_id,document_id FROM image_documents WHERE state='stored'");e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec("CREATE TABLE IF NOT EXISTS sync_settings (id INTEGER PRIMARY KEY CHECK(id=1), backup_original INTEGER NOT NULL DEFAULT 0); CREATE TABLE IF NOT EXISTS record_primary(device_id TEXT NOT NULL,record_id TEXT NOT NULL,format TEXT NOT NULL CHECK(format IN ('mp3','wav','m4a','aac','flac')),PRIMARY KEY(device_id,record_id))");e!=nil{tx.Rollback();return fail(e)}
 if ver>0&&ver<12{
  if _,e=tx.Exec(`CREATE TABLE record_primary_v12(device_id TEXT NOT NULL,record_id TEXT NOT NULL,format TEXT NOT NULL CHECK(format IN ('mp3','wav','m4a','aac','flac')),PRIMARY KEY(device_id,record_id));
 INSERT INTO record_primary_v12 SELECT * FROM record_primary;
 DROP TABLE record_primary; ALTER TABLE record_primary_v12 RENAME TO record_primary;`);e!=nil{tx.Rollback();return fail(e)}
 }
 if _,e=tx.Exec(importSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(originalNameSchema);e!=nil{tx.Rollback();return fail(e)}
 if e=backfillImportedNames(tx);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(originalDateRepairSchema);e!=nil{tx.Rollback();return fail(e)}
 if ver<15{if e=repairOriginalDatePaths(tx);e!=nil{tx.Rollback();return fail(e)}}
 if _,e=tx.Exec(dualStorageSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(tencentSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(audioMetadataSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(segmentSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(textSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(pwaPreferenceSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(asrSettingsSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(webSetupSchema);e!=nil{tx.Rollback();return fail(e)}
 if _,e=tx.Exec(fmt.Sprintf("PRAGMA user_version=%d",databaseSchemaVersion));e!=nil{tx.Rollback();return fail(e)}
 if ver>0&&ver<12{
  rows,err:=tx.Query("PRAGMA foreign_key_check");if err!=nil{tx.Rollback();return fail(err)}
  bad:=rows.Next();err=rows.Err();rows.Close();if bad||err!=nil{tx.Rollback();return fail(errors.New("database migration foreign key check failed"))}
 }
 if e=tx.Commit();e!=nil{return fail(e)}
 if _,e=db.Exec("PRAGMA foreign_keys=ON");e!=nil{return fail(e)}
 if e=os.Chmod(filepath.Join(abs,"app.sqlite"),0600);e!=nil{return fail(e)}
 return &store{db:db,root:abs,lock:lock,editSlots:make(chan struct{},2)},nil
}
func(s *store)close(){s.db.Close();s.lock.Close()}
func randomHex(n int)(string,error){b:=make([]byte,n);_,e:=rand.Read(b);if e!=nil{return "",e};return hex.EncodeToString(b),nil}
func(s *store)objectPath(id uploadIdentity)string{
 key:=hashHex([]byte(id.Device+"\x00"+id.Record+"\x00"+id.Format+"\x00"+id.SHA))
 return filepath.Join(s.root,"objects",key+".bin")
}
func(s *store)assertWAL()error{
 var mode string;var syncMode,fk int
 if e:=s.db.QueryRow("PRAGMA journal_mode").Scan(&mode);e!=nil{return e}
 if e:=s.db.QueryRow("PRAGMA synchronous").Scan(&syncMode);e!=nil{return e}
 if e:=s.db.QueryRow("PRAGMA foreign_keys").Scan(&fk);e!=nil{return e}
 if mode!="wal"||syncMode!=2||fk!=1{return fmt.Errorf("SQLite safeguards missing: %s/%d/%d",mode,syncMode,fk)}
 return nil
}
