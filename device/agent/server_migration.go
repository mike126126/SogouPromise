package main

import (
 "context"
 "errors"
 "path/filepath"
 "time"
)

func(m *managedService) startMigrationLocked(raw string)error{
 if m.live==nil||m.disk.Token==""||m.disk.Pending!=nil||m.active||m.migrationBlocked{return errors.New("请先完成绑定并等待同步空闲")}
 origin,e:=canonicalServerOrigin(raw);if e!=nil{return e}
 if origin==m.disk.Origin{return errors.New("新旧服务器地址相同")}
 if _,idle:=m.live.recorder(time.Now());!idle{return errors.New("请先停止录音，等待保存完成")}
 m.live.mu.Lock();fileBusy:=m.live.fileRequest!=nil||m.live.library.DeleteReadyID!=0;m.live.mu.Unlock()
 if fileBusy{return errors.New("请等待当前录音文件操作完成")}
 // TryLock avoids waiting while holding the manager mutex, which the worker
 // also needs. Hand the acquired gate to the migration goroutine.
 if !m.migrationGate.TryLock(){return errors.New("同步正在处理，请稍后重试")}
 m.migrationResult=""
 id,ctx:=m.beginLocked(8*time.Minute);s:=m.disk
 m.phase="migrating";m.message="正在验证迁移，原绑定及录音保留"
 go m.migrateServer(ctx,id,s,origin)
 return nil
}
func(m *managedService) migrateServer(ctx context.Context,id uint64,s managedDisk,origin string){
 msg:="迁移失败，原服务器配置保持不变"
 defer m.migrationGate.Unlock()
 defer func(){m.finish(id,msg)}()
 if ctx.Err()!=nil{return}
 c,e:=m.dial(origin,s.Token);if e!=nil{msg="新服务器 HTTPS 不可用，原配置保留";return};defer c.close()
 check:=migrationClient{c.client,origin,s.Device,s.Token}
 if e=check.verify(ctx);e!=nil{msg=e.Error();return}
 rel:=filepath.Join("live-queues",s.Generation,"queue.json")
 path,e:=migrationPath(m.root,rel);if e!=nil{msg="原同步队列不可用，拒绝重新建立基线";return}
 d,e:=liveLoad(path,s);if e!=nil{msg="原同步队列校验失败";return}
 for rid,r:=range d.Queue.Records{
  if ctx.Err()!=nil{return}
  v,exists,err:=check.record(ctx,rid);if err!=nil{msg=err.Error();return}
  if r.Note==cloudDeletedNote{if !exists||v.Deleted==0{msg="原云端删除状态不匹配";return};continue}
  for _,a:=range []*asset{r.MP3,r.WAV}{
   if a==nil{continue}
   if exists&&v.Deleted==0&&a.SHA256!=""{for _,remote:=range v.Assets{if remote.Format==format(a.Path)&&(remote.SHA!=a.SHA256||remote.Size!=a.Size){msg="目标录音文件指纹不一致";return}}}
   if a.Receipt==""&&a.ConfirmedOffset==0{continue}
   if !exists{msg="目标服务器缺少已同步录音";return}
   if err=check.asset(ctx,v,format(a.Path),a.SHA256,a.Size,a.ConfirmedOffset,a.Receipt);err!=nil{msg=err.Error();return}
  }
 }
 // Preserve generation, history baseline, queue, progress and every receipt.
 d.Origin=origin;next:=s;next.Origin=origin
 queue,e:=migrationJSON(d);if e!=nil{return};binding,e:=migrationJSON(next);if e!=nil{return}
 m.mu.Lock();defer m.mu.Unlock()
 if m.op!=id||m.disk!=s||ctx.Err()!=nil{return}
 if _,idle:=m.live.recorder(time.Now());!idle{msg="录音已开始，迁移取消，原配置保留";return}
 if e=migrationApply(m.root,map[string][]byte{rel:queue,"managed.json":binding});e!=nil{
  // A failed disk transaction may need restart recovery. Do not run sync
  // against potentially mixed state until recovery has completed.
  m.migrationBlocked=true;m.online=false;msg="迁移写入异常，同步已暂停，请重启恢复";return
 }
 m.disk=next;m.online=true;msg="服务器迁移成功，原同步状态已保留"
}
