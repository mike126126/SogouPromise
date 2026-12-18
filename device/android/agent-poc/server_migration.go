package main

import (
 "context"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "time"
)

// Every spool/upload entry point shares this gate. Recording and local
// recognition do not depend on it.
var androidMigrationGate sync.RWMutex
var androidMigrationBlocked bool

func androidMigrationRead()bool{
 if !androidMigrationGate.TryRLock(){return false}
 if androidMigrationBlocked{androidMigrationGate.RUnlock();return false}
 return true
}

func(m *cloudManager) startMigrationLocked(raw string)error{
 if m.active||m.syncCancel!=nil||m.disk.Token==""||m.disk.Pending!=nil{return errors.New("请等待当前同步结束并完成绑定")}
 origin,e:=canonicalServerOrigin(raw);if e!=nil{return e}
 if origin==m.disk.Origin{return errors.New("新旧服务器地址相同")}
 if !androidMigrationGate.TryLock(){return errors.New("同步任务正在运行，请稍后重试")}
 if androidMigrationBlocked{androidMigrationGate.Unlock();return errors.New("迁移事务待恢复，请重启")}
 ctx,epoch:=m.begin(8*time.Minute);s:=m.disk
 m.phase="migrating";m.message="正在核对原绑定及同步状态"
 go m.migrateServer(ctx,epoch,s,origin)
 return nil
}
func migrationFingerprint(s cloudDisk)string{return digest([]byte(s.Device+"\n"+s.Origin+"\n"+s.Token))}

func androidMigrationChanges(ctx context.Context,root string,old,next cloudDisk,check migrationClient)(map[string][]byte,error){
 if e:=check.verify(ctx);e!=nil{return nil,e}
 oldFP,newFP:=migrationFingerprint(old),migrationFingerprint(next)
 changes:=map[string][]byte{}
 add:=func(rel string,v any)error{if _,e:=migrationPath(root,rel);e!=nil{return e};raw,e:=migrationJSON(v);if e==nil{changes[rel]=raw};return e}
 var policy autoPolicy
 if e:=readPrivate(filepath.Join(root,"sync-auto-v193.json"),&policy);e==nil{
  if policy.Schema!=1||policy.Binding!=oldFP{return nil,errors.New("原自动同步授权不匹配，拒绝迁移")}
  policy.Binding=newFP
  if e=add("sync-auto-v193.json",policy);e!=nil{return nil,e}
 }else if !os.IsNotExist(e){return nil,errors.New("原自动同步配置异常")}
 update:=func(rel string,p syncProgress)(string,error){
  path,e:=migrationPath(root,rel);if e!=nil{return "",e}
  var m spoolManifest
  if e=readPrivate(path,&m);e!=nil{return "",e}
  fresh,e:=spoolIdentity(root,m.Offer)
  if e!=nil||fresh!=m||m.Binding!=oldFP||m.Device!=old.Device||!validHex(m.Record,32){return "",errors.New("原录音队列身份不一致")}
  if p.Record!=""&&p.Record!=m.Record{return "",errors.New("原同步进度身份不一致")}
  if p.Phase=="done"&&!validHex(p.Receipt,32){return "",errors.New("原同步回执异常")}
  v,exists,e:=check.record(ctx,m.Record);if e!=nil{return "",e}
  if p.Phase=="done"{
   if !exists||v.Deleted!=0{return "",errors.New("目标服务器缺少已同步录音")}
   if v.ASR!="done"&&v.ASR!="no_speech"{return "",errors.New("目标服务器缺少原本地转写结果")}
   if e=check.asset(ctx,v,"wav",m.Offer.SHA,m.Offer.Size,m.Offer.Size,p.Receipt);e!=nil{return "",e}
  }else if exists{
   if v.Deleted!=0{return "",errors.New("目标服务器已有删除记录，需检查后迁移")}
   for _,a:=range v.Assets{if a.Format=="wav"&&(a.SHA!=m.Offer.SHA||a.Size!=m.Offer.Size){return "",errors.New("目标录音文件指纹不一致")}}
  }
  m.Binding=newFP
  return m.Record,add(rel,m)
 }
 legacy:="sync-spool-v19/ready/manifest.json"
 r:=syncRunner{dir:root}
 progress,e:=r.read();if e!=nil{return nil,e}
 if _,e=os.Lstat(filepath.Join(root,legacy));e==nil{
  if _,e=update(legacy,progress);e!=nil{return nil,e}
 }else if !os.IsNotExist(e)||progress.Record!=""{return nil,errors.New("原单条同步队列不完整")}
 q:=autoQueue{dir:root,root:filepath.Join(root,"sync-spool-v193")}
 dirs,e:=os.ReadDir(q.root);if e!=nil&&!os.IsNotExist(e){return nil,e}
 for _,d:=range dirs{
  if !strings.HasPrefix(d.Name(),"ready-"){continue}
  id:=strings.TrimPrefix(d.Name(),"ready-");if !d.IsDir()||!validHex(id,32){return nil,errors.New("原自动同步队列异常")}
  p,e:=q.progress(id);if e!=nil{return nil,e}
  rel:=filepath.Join("sync-spool-v193",d.Name(),"manifest.json")
  rec,e:=update(rel,p);if e!=nil{return nil,e};if rec!=id{return nil,errors.New("录音队列目录身份不一致")}
 }
 if e=add("cloud-binding.json",next);e!=nil{return nil,e}
 return changes,nil
}
func(m *cloudManager) migrateServer(ctx context.Context,epoch uint64,old cloudDisk,origin string){
 msg:="迁移失败，原配置保持不变"
 defer androidMigrationGate.Unlock()
 defer func(){if !strings.Contains(msg,"迁移"){msg="迁移失败："+msg};m.finish(epoch,msg)}()
 next:=old;next.Origin=origin
 check:=migrationClient{m.client,origin,old.Device,old.Token}
 changes,e:=androidMigrationChanges(ctx,m.dir,old,next,check);if e!=nil{msg=e.Error();return}
 m.mu.Lock();defer m.mu.Unlock()
 if ctx.Err()!=nil||m.epoch!=epoch||m.disk!=old||m.syncCancel!=nil{return}
 if e=migrationApply(m.dir,changes);e!=nil{
  androidMigrationBlocked=true;m.storageFailed=true;m.online=false;msg="迁移写入异常，同步已暂停，请重启恢复";return
 }
 m.disk=next;m.online=true;msg="服务器迁移成功，原同步状态已保留"
}
