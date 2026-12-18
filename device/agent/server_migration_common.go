package main

// Server migration is deliberately separate from pairing. It changes an origin
// only after authenticated verification and a recoverable local transaction.
// This file is shared verbatim with Android and is independent of OEM audio.
import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "os"
 "path/filepath"
 "sort"
 "strings"
)

const migrationJournal = "server-migration-v1"
const migrationFileLimit = 16 << 20

type migrationClient struct { client *http.Client; origin, device, token string }
type migrationAsset struct {
 Format string `json:"format"`
 Size int64 `json:"size"`
 SHA string `json:"sha256"`
 Offset int64 `json:"offset"`
 Verified bool `json:"verified"`
 RemoteVerified bool `json:"remote_verified"`
}
type migrationRecord struct {
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Deleted int64 `json:"cloud_deleted_at"`
 ASR string `json:"asr_state"`
 Assets []migrationAsset `json:"assets"`
}
func (c migrationClient) request(ctx context.Context, method,path string,input,out any)(int,error){
 var body io.Reader
 if input!=nil{raw,e:=json.Marshal(input);if e!=nil{return 0,e};body=bytes.NewReader(raw)}
 req,e:=http.NewRequestWithContext(ctx,method,c.origin+path,body);if e!=nil{return 0,errors.New("迁移请求无效")}
 req.Header.Set("Authorization","Bearer "+c.token)
 req.Header.Set("Accept","application/json")
 if input!=nil{req.Header.Set("Content-Type","application/json")}
 // Do not follow a redirect carrying the old bearer to another host.
 client:=*c.client
 client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
 res,e:=client.Do(req);if e!=nil{return 0,errors.New("新服务器 HTTPS 连接失败")}
 defer res.Body.Close()
 if res.StatusCode!=200{return res.StatusCode,nil}
 raw,e:=io.ReadAll(io.LimitReader(res.Body,65537));if e!=nil||len(raw)>65536||json.Unmarshal(raw,out)!=nil{return 0,errors.New("新服务器响应无效")}
 return res.StatusCode,nil
}
func(c migrationClient) verify(ctx context.Context)error{
 var v struct{Device string `json:"device_id"`; Bound bool `json:"bound"`}
 code,e:=c.request(ctx,"POST","/v2/device/status",map[string]string{"device_id":c.device},&v)
 if e!=nil{return e}
 if code!=200||!v.Bound||v.Device!=c.device{return errors.New("新服务器未保留原设备绑定，迁移已取消")}
 return nil
}
func(c migrationClient) record(ctx context.Context,id string)(migrationRecord,bool,error){
 var v migrationRecord
 q:=url.Values{"device_id":{c.device},"record_id":{id}}
 code,e:=c.request(ctx,"GET","/v3/device/library/record?"+q.Encode(),nil,&v)
 if e!=nil{return v,false,e}
 if code==404{return v,false,nil}
 if code!=200||v.Device!=c.device||v.Record!=id{return v,false,errors.New("无法核对原录音索引")}
 return v,true,nil
}
// Verify existing receipts and partial offsets. Never register a recording or
// upload audio during migration. Status is only called after the read-only
// library confirms the exact asset already exists.
func(c migrationClient) asset(ctx context.Context,v migrationRecord,format,sha string,size,offset int64,receipt string)error{
 if offset==0&&receipt==""{return nil}
 if v.Deleted!=0{return errors.New("目标服务器录音删除状态不一致")}
 found:=false
 for _,a:=range v.Assets{if a.Format==format&&a.SHA==sha&&a.Size==size&&a.Offset>=offset{found=true;break}}
 if !found{return errors.New("目标服务器缺少原同步文件或上传进度")}
 id:=map[string]any{"protocol":1,"device_id":c.device,"record_id":v.Record,"format":format,"sha256":sha,"size":size}
 var ack struct{Protocol int `json:"protocol"`;Device string `json:"device_id"`;Record string `json:"record_id"`;Format string `json:"format"`;SHA string `json:"sha256"`;Size int64 `json:"size"`;Offset int64 `json:"offset"`;Verified bool `json:"verified"`;Receipt string `json:"receipt"`}
 code,e:=c.request(ctx,"POST","/v1/uploads/status",id,&ack)
 if e!=nil{return e}
 if code!=200||ack.Protocol!=1||ack.Device!=c.device||ack.Record!=v.Record||ack.Format!=format||ack.SHA!=sha||ack.Size!=size||ack.Offset<offset||ack.Offset>size{return errors.New("原上传进度核验失败")}
 if receipt!=""&&(!ack.Verified||ack.Offset!=size||ack.Receipt!=receipt){return errors.New("原同步回执不匹配")}
 return nil
}

func migrationSyncDir(dir string)error{f,e:=os.Open(dir);if e!=nil{return e};defer f.Close();return f.Sync()}
func migrationWrite(path string,raw []byte)error{
 if len(raw)>migrationFileLimit{return errors.New("迁移文件超出安全大小")}
 dir:=filepath.Dir(path)
 f,e:=os.CreateTemp(dir,".migration-write-");if e!=nil{return e};defer os.Remove(f.Name());defer f.Close()
 if e=f.Chmod(0600);e!=nil{return e}
 if _,e=f.Write(raw);e!=nil{return e};if e=f.Sync();e!=nil{return e};if e=f.Close();e!=nil{return e}
 if e=os.Rename(f.Name(),path);e!=nil{return e};return migrationSyncDir(dir)
}
func migrationPath(root,rel string)(string,error){
 if rel==""||filepath.IsAbs(rel)||filepath.Clean(rel)!=rel||rel=="."||rel==".."||strings.HasPrefix(rel,"../")||strings.HasPrefix(rel,migrationJournal){return "",errors.New("invalid migration path")}
 p:=root
 parts:=strings.Split(rel,string(os.PathSeparator))
 for i,part:=range parts{
  p=filepath.Join(p,part);st,e:=os.Lstat(p);if e!=nil{return "",e}
  if st.Mode()&os.ModeSymlink!=0||st.Mode().Perm()&0077!=0{return "",errors.New("unsafe migration file permissions")}
  if i==len(parts)-1{if !st.Mode().IsRegular()||st.Size()>migrationFileLimit{return "",errors.New("invalid migration file")}}else if !st.IsDir(){return "",errors.New("invalid migration directory")}
 }
 return p,nil
}
func migrationJSON(v any)([]byte,error){return json.MarshalIndent(v,"","  ")}
type migrationPlan struct{Paths []string `json:"paths"`}
func migrationClear(root,j string)error{
 trash,e:=os.MkdirTemp(root,".migration-cleanup-");if e!=nil{return e};if e=os.Remove(trash);e!=nil{return e}
 if e=os.Rename(j,trash);e!=nil{return e};if e=migrationSyncDir(root);e!=nil{return e}
 // A crash while deleting this detached directory cannot affect recovery.
 return os.RemoveAll(trash)
}
// No journal means no changes. An uncommitted journal always rolls back.
// A committed journal only needs cleanup. Call before loading binding state.
func migrationRecover(root string)error{
 j:=filepath.Join(root,migrationJournal)
 st,e:=os.Lstat(j);if os.IsNotExist(e){return nil};if e!=nil{return e}
 if !st.IsDir()||st.Mode()&os.ModeSymlink!=0||st.Mode().Perm()&0077!=0{return errors.New("unsafe migration journal")}
 planRaw,e:=os.ReadFile(filepath.Join(j,"plan.json"))
 if os.IsNotExist(e){return migrationClear(root,j)};if e!=nil{return e}
 var plan migrationPlan
 if json.Unmarshal(planRaw,&plan)!=nil||len(plan.Paths)==0||len(plan.Paths)>512{return errors.New("invalid migration journal")}
 if _,e=os.Stat(filepath.Join(j,"committed"));e==nil{return migrationClear(root,j)}else if !os.IsNotExist(e){return e}
 for i,rel:=range plan.Paths{
  dest,e:=migrationPath(root,rel);if e!=nil{return e}
  raw,e:=os.ReadFile(filepath.Join(j,fmt.Sprintf("%03d.old",i)));if e!=nil{return e}
  if e=migrationWrite(dest,raw);e!=nil{return e}
 }
 return migrationClear(root,j)
}
func migrationApply(root string,changes map[string][]byte)error{
 if len(changes)==0||len(changes)>512{return errors.New("invalid migration transaction")}
 if e:=migrationRecover(root);e!=nil{return e}
 paths:=make([]string,0,len(changes))
 for rel,raw:=range changes{if len(raw)>migrationFileLimit{return errors.New("migration file too large")};if _,e:=migrationPath(root,rel);e!=nil{return e};paths=append(paths,rel)}
 sort.Strings(paths)
 j:=filepath.Join(root,migrationJournal)
 if e:=os.Mkdir(j,0700);e!=nil{return e};if e:=migrationSyncDir(root);e!=nil{return e}
 // No live file changes until all old bytes and the plan are durable.
 execute:=func()error{
  for i,rel:=range paths{
   dest,e:=migrationPath(root,rel);if e!=nil{return e};raw,e:=os.ReadFile(dest);if e!=nil{return e}
   if e=migrationWrite(filepath.Join(j,fmt.Sprintf("%03d.old",i)),raw);e!=nil{return e}
  }
  raw,e:=migrationJSON(migrationPlan{paths});if e!=nil{return e}
  if e=migrationWrite(filepath.Join(j,"plan.json"),raw);e!=nil{return e}
  for _,rel:=range paths{dest,e:=migrationPath(root,rel);if e!=nil{return e};if e=migrationWrite(dest,changes[rel]);e!=nil{return e}}
  return migrationWrite(filepath.Join(j,"committed"),[]byte("1\n"))
 }
 if e:=execute();e!=nil{if recoverErr:=migrationRecover(root);recoverErr!=nil{return errors.New("迁移写入失败，需重启恢复事务")};return e}
 return migrationRecover(root)
}
