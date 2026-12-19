package main

import (
 "database/sql"
 "errors"
 "net/http"
 "net/url"
 "path"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"
)

// The upload identity and receipt never change. Names are immutable metadata
// associated with the exact digest; actual paths are allocated by the server.
const originalNameSchema = `
CREATE TABLE IF NOT EXISTS asset_original_names (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL, format TEXT NOT NULL, sha256 TEXT NOT NULL,
 filename TEXT NOT NULL, relative_path TEXT NOT NULL UNIQUE,
 PRIMARY KEY(device_id,record_id,format,sha256),
 FOREIGN KEY(device_id,record_id,format,sha256) REFERENCES uploads(device_id,record_id,format,sha256)
);
CREATE TABLE IF NOT EXISTS asset_name_layout (
 target TEXT NOT NULL, device_id TEXT NOT NULL, record_id TEXT NOT NULL, format TEXT NOT NULL, sha256 TEXT NOT NULL,
 ready INTEGER NOT NULL DEFAULT 0, cleaned INTEGER NOT NULL DEFAULT 0,
 attempts INTEGER NOT NULL DEFAULT 0, next_at INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(target,device_id,record_id,format,sha256),
 FOREIGN KEY(device_id,record_id,format,sha256) REFERENCES asset_original_names(device_id,record_id,format,sha256)
);
`

const originalNameHeader = "X-Sogou-Original-Filename"

func validOriginalFilename(name, format string) bool {
 if len(name)==0||len(name)>255||!utf8.ValidString(name)||name=="."||name==".."||
  strings.HasPrefix(name,".")||strings.TrimSpace(name)!=name||strings.ContainsAny(name,"/\\")||
  !strings.EqualFold(path.Ext(name),"."+format)||len(name)<=len(format)+1 {
  return false
 }
 for _,r:=range name{if unicode.IsControl(r){return false}}
 return allowedImportFormat(format)
}

type originalNameDB interface {
 QueryRow(string,...any)*sql.Row
 Exec(string,...any)(sql.Result,error)
}

// Caller holds the store mutex or an initialization transaction. Do not
// replace an already allocated name on a retry or after an AI/manual rename.
func rememberOriginalName(db originalNameDB,id uploadIdentity,name string) error {
 if !validOriginalFilename(name,id.Format){return errors.New("invalid original filename")}
 var old string
 e:=db.QueryRow("SELECT filename FROM asset_original_names WHERE device_id=? AND record_id=? AND format=? AND sha256=?",id.Device,id.Record,id.Format,id.SHA).Scan(&old)
 if e==nil{return nil}
 if !errors.Is(e,sql.ErrNoRows){return e}
 var created,model string
 if e=db.QueryRow("SELECT r.created,COALESCE((SELECT model FROM device_models WHERE device_id=r.device_id),'E1') FROM live_records r WHERE r.device_id=? AND r.record_id=?",id.Device,id.Record).Scan(&created,&model);e!=nil{return e}
 folder:="录音设备-"+id.Device
 switch model{case "E1","E2","S1":folder="搜狗 "+model+"-"+id.Device}
 if id.Device==importNamespace{folder="手动导入"}
 rel,e:=allocateOriginalPath(db,id,folder,name,created);if e!=nil{return e}
 _,e=db.Exec("INSERT INTO asset_original_names(device_id,record_id,format,sha256,filename,relative_path) VALUES(?,?,?,?,?,?)",id.Device,id.Record,id.Format,id.SHA,name,rel)
 return e
}

// Existing manual imports already contain trustworthy original names.
func backfillImportedNames(tx *sql.Tx) error {
 rows,e:=tx.Query("SELECT m.record_id,m.original_filename,m.format,m.size,m.sha256 FROM manual_imports m JOIN uploads u ON u.device_id=? AND u.record_id=m.record_id AND u.format=m.format AND u.sha256=m.sha256 WHERE NOT EXISTS(SELECT 1 FROM asset_original_names n WHERE n.device_id=u.device_id AND n.record_id=u.record_id AND n.format=u.format AND n.sha256=u.sha256)",importNamespace)
 if e!=nil{return e}
 type item struct{id uploadIdentity;name string}
 var list []item
 for rows.Next(){v:=item{id:uploadIdentity{Protocol:1,Device:importNamespace}};if e=rows.Scan(&v.id.Record,&v.name,&v.id.Format,&v.id.Bytes,&v.id.SHA);e!=nil{rows.Close();return e};list=append(list,v)}
 e=rows.Err();rows.Close();if e!=nil{return e}
 for _,v:=range list{if validOriginalFilename(v.name,v.id.Format){if e=rememberOriginalName(tx,v.id,v.name);e!=nil{return e}}}
 return nil
}

func originalNameFromHeader(r *http.Request,id uploadIdentity) string {
 raw:=r.Header.Get(originalNameHeader)
 if len(raw)==0||len(raw)>1024{return ""}
 name,e:=url.QueryUnescape(raw)
 if e!=nil||!validOriginalFilename(name,id.Format){return ""}
 return name
}

// Historical reports require an already verified exact upload, never create a
// reservation, never change its receipt and never resurrect deleted records.
func(a *api) originalNameReport(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"method not allowed",405);return}
 var id uploadIdentity
 if readJSON(w,r,&id)!=nil||!validUploadLimit(id,liveMaxAudio){http.Error(w,"invalid asset",400);return}
 name:=originalNameFromHeader(r,id)
 if name==""{http.Error(w,"invalid original filename",422);return}
 s:=a.s;s.mu.Lock();defer s.mu.Unlock()
 if !s.deviceOK(r,id.Device){http.Error(w,"device unauthorized",401);return}
 var n int
 e:=s.db.QueryRow("SELECT count(*) FROM uploads u JOIN record_library l USING(device_id,record_id) WHERE u.device_id=? AND u.record_id=? AND u.format=? AND u.sha256=? AND u.size=? AND u.receipt<>'' AND l.cloud_deleted=0",id.Device,id.Record,id.Format,id.SHA,id.Bytes).Scan(&n)
 if e!=nil{http.Error(w,"storage unavailable",503);return}
 if n!=1{http.Error(w,"verified active asset required",409);return}
 if e=rememberOriginalName(s.db,id,name);e!=nil{http.Error(w,"name persistence unavailable",503);return}
 writeJSON(w,map[string]bool{"saved":true})
}

// OEM E1: YYYYMMDDhhmmss_... ; E2: YYYYMMDD_hhmmss_...
// The original timestamp is authoritative for directory classification, not
// the mutable UI title or a database date formatted by a previous firmware.
func oemAudioDate(name string)(time.Time,bool){
 for _,layout:=range []string{"20060102150405","20060102_150405"}{
  n:=len(layout)
  if len(name)<=n||!strings.ContainsRune("_-. ",rune(name[n])){continue}
  if t,e:=time.Parse(layout,name[:n]);e==nil&&t.Year()>=2000&&t.Year()<=2099{return t,true}
 }
 return time.Time{},false
}
func originalDateFolder(id uploadIdentity,name,created string)string{
 if id.Device!=importNamespace{if t,ok:=oemAudioDate(name);ok{return path.Join(t.Format("2006.01"),t.Format("01.02"))}}
 for _,layout:=range []string{"2006-01-02","2006.01.02","2006/01/02","20060102"}{
  if len(created)>=len(layout){if t,e:=time.Parse(layout,created[:len(layout)]);e==nil{
   if id.Device==importNamespace{return t.Format("2006.01")}
   return path.Join(t.Format("2006.01"),t.Format("01.02"))
  }}
 }
 if len(created)>=7{if t,e:=time.Parse("2006-01",created[:7]);e==nil{return t.Format("2006.01")}}
 return "日期未知"
}
func allocateOriginalPath(db originalNameDB,id uploadIdentity,folder,name,created string)(string,error){
 base:=path.Join(folder,originalDateFolder(id,name,created))
 rel:=path.Join(base,name)
 var n int
 if e:=db.QueryRow("SELECT count(*) FROM asset_original_names WHERE relative_path=? AND NOT (device_id=? AND record_id=? AND format=? AND sha256=?)",rel,id.Device,id.Record,id.Format,id.SHA).Scan(&n);e!=nil{return "",e}
 if n!=0{rel=path.Join(base,"同名-"+id.Record+"-"+id.SHA,name)}
 return rel,nil
}

// Schema 15 records old named locations separately, retaining each target's
// verified read path until the corrected date path has passed checksum.
const originalDateRepairSchema = `
CREATE TABLE IF NOT EXISTS asset_name_previous (
 device_id TEXT NOT NULL, record_id TEXT NOT NULL, format TEXT NOT NULL, sha256 TEXT NOT NULL,
 previous_path TEXT NOT NULL,
 PRIMARY KEY(device_id,record_id,format,sha256)
);
CREATE TABLE IF NOT EXISTS asset_name_previous_ready (
 target TEXT NOT NULL, device_id TEXT NOT NULL, record_id TEXT NOT NULL, format TEXT NOT NULL, sha256 TEXT NOT NULL,
 PRIMARY KEY(target,device_id,record_id,format,sha256)
);
`
func repairOriginalDatePaths(tx *sql.Tx)error{
 rows,e:=tx.Query("SELECT a.device_id,a.record_id,a.format,a.sha256,u.size,a.filename,a.relative_path,r.created FROM asset_original_names a JOIN uploads u USING(device_id,record_id,format,sha256) JOIN live_records r USING(device_id,record_id) JOIN record_library l USING(device_id,record_id) WHERE a.device_id<>? AND l.cloud_deleted=0 AND NOT EXISTS(SELECT 1 FROM asset_name_previous p WHERE p.device_id=a.device_id AND p.record_id=a.record_id AND p.format=a.format AND p.sha256=a.sha256)",importNamespace)
 if e!=nil{return e}
 type item struct{id uploadIdentity;name,old,created string}
 var list []item
 for rows.Next(){v:=item{id:uploadIdentity{Protocol:1}};if e=rows.Scan(&v.id.Device,&v.id.Record,&v.id.Format,&v.id.SHA,&v.id.Bytes,&v.name,&v.old,&v.created);e!=nil{rows.Close();return e};list=append(list,v)}
 e=rows.Err();rows.Close();if e!=nil{return e}
 for _,v:=range list{
  if _,ok:=oemAudioDate(v.name);!ok{continue}
  if !safeNamedPath(v.old)||!validOriginalFilename(v.name,v.id.Format)||path.Base(v.old)!=v.name{return errors.New("invalid previous audio path")}
  folder:=strings.Split(v.old,"/")[0]
  dest,e:=allocateOriginalPath(tx,v.id,folder,v.name,v.created);if e!=nil{return e}
  if dest==v.old{continue}
  id:=v.id
  if _,e=tx.Exec("INSERT INTO asset_name_previous VALUES(?,?,?,?,?)",id.Device,id.Record,id.Format,id.SHA,v.old);e!=nil{return e}
  if _,e=tx.Exec("INSERT INTO asset_name_previous_ready SELECT target,device_id,record_id,format,sha256 FROM asset_name_layout WHERE device_id=? AND record_id=? AND format=? AND sha256=? AND ready=1",id.Device,id.Record,id.Format,id.SHA);e!=nil{return e}
  if _,e=tx.Exec("UPDATE asset_original_names SET relative_path=? WHERE device_id=? AND record_id=? AND format=? AND sha256=?",dest,id.Device,id.Record,id.Format,id.SHA);e!=nil{return e}
  if _,e=tx.Exec("UPDATE asset_name_layout SET ready=0,cleaned=0,attempts=0,next_at=0 WHERE device_id=? AND record_id=? AND format=? AND sha256=?",id.Device,id.Record,id.Format,id.SHA);e!=nil{return e}
 }
 return nil
}
