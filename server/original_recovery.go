package main

import (
 "database/sql"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "strings"
)

type sourceInventoryFile struct {
 Filename string `json:"filename"`
 Format string `json:"format"`
 Size int64 `json:"size"`
 SHA string `json:"sha256"`
}
type sourceInventoryRequest struct{
 Device string `json:"device_id"`
 Files []sourceInventoryFile `json:"files"`
 Apply bool `json:"apply"`
}
type sourceInventoryResult struct{
 Matched int `json:"matched"`
 Already int `json:"already"`
 Unmatched int `json:"unmatched"`
 Ambiguous int `json:"ambiguous"`
}
type inventoryKey struct{format,sha string;size int64}
// Match a complete source inventory to already-committed assets of ONE
// device. Never create uploads or guess names for duplicate content.
func recoverInventory(tx *sql.Tx,v sourceInventoryRequest)(sourceInventoryResult,error){
 var out sourceInventoryResult
 names:=map[inventoryKey]map[string]int{}
 for _,f:=range v.Files{
  if !validOriginalFilename(f.Filename,f.Format)||(f.Format!="wav"&&f.Format!="mp3")||!validHex(f.SHA,32)||f.Size<=0||f.Size>liveMaxAudio{return out,errors.New("invalid source inventory")}
  k:=inventoryKey{f.Format,f.SHA,f.Size};if names[k]==nil{names[k]=map[string]int{}};names[k][f.Filename]++
 }
 rows,e:=tx.Query("SELECT u.record_id,u.format,u.sha256,u.size,COALESCE(n.filename,'') FROM uploads u JOIN record_library l USING(device_id,record_id) LEFT JOIN asset_original_names n USING(device_id,record_id,format,sha256) WHERE u.device_id=? AND u.receipt<>'' AND l.cloud_deleted=0",v.Device)
 if e!=nil{return out,e}
 type item struct{id uploadIdentity;name string}
 groups:=map[inventoryKey][]item{}
 for rows.Next(){x:=item{id:uploadIdentity{Protocol:1,Device:v.Device}};if e=rows.Scan(&x.id.Record,&x.id.Format,&x.id.SHA,&x.id.Bytes,&x.name);e!=nil{rows.Close();return out,e};k:=inventoryKey{x.id.Format,x.id.SHA,x.id.Bytes};groups[k]=append(groups[k],x)}
 e=rows.Err();rows.Close();if e!=nil{return out,e}
 for k,items:=range groups{
  candidates:=names[k];count:=0;var name string
  for n,c:=range candidates{name=n;count+=c}
  for _,x:=range items{
   if x.name!=""{out.Already++;continue}
   if count==0{out.Unmatched++;continue}
   if count!=1||len(items)!=1{out.Ambiguous++;continue}
   if v.Apply{if e=rememberOriginalName(tx,x.id,name);e!=nil{return out,e}}
   out.Matched++
  }
 }
 return out,nil
}
func(a *api) recoverOriginalInventory(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"||!strings.HasPrefix(r.Header.Get("Content-Type"),"application/json"){http.Error(w,"invalid request",400);return}
 var v sourceInventoryRequest
 dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,2<<20));dec.DisallowUnknownFields()
 if dec.Decode(&v)!=nil||dec.Decode(new(any))!=io.EOF||!validHex(v.Device,16)||v.Device==importNamespace||len(v.Files)==0||len(v.Files)>10000{http.Error(w,"invalid source inventory",400);return}
 s:=a.s;s.mu.Lock();defer s.mu.Unlock()
 if !a.adminOK(r,true){http.Error(w,"administrator required",403);return}
 tx,e:=s.db.Begin();if e!=nil{http.Error(w,"database unavailable",503);return};defer tx.Rollback()
 out,e:=recoverInventory(tx,v);if e!=nil{http.Error(w,"无法恢复原名，请检查文件清单",400);return}
 if v.Apply{if e=tx.Commit();e!=nil{http.Error(w,"database unavailable",503);return}}
 writeJSON(w,out)
}
