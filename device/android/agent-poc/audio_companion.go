package main

import("bufio";"bytes";"context";"encoding/json";"errors";"io";"net";"net/http";"net/url";"os";"sort";"strings";"time")

const companionSocket="@org.sogoupromise.agent.companion.v1"
type companionPlan struct{
 Record string `json:"record_id"`
 Primary string `json:"primary"`
 Wanted string `json:"wanted"`
 Verified bool `json:"verified"`
}
func(p companionPlan)valid(record string)bool{
 return p.Record==record&&(p.Primary=="wav"||p.Primary=="mp3")&&(p.Wanted==""||p.Wanted=="wav"&&p.Primary=="mp3"||p.Wanted=="mp3"&&p.Primary=="wav")&&(!p.Verified||p.Wanted!="")
}
func(t *syncTransport) companionPlan(ctx context.Context,record string)(companionPlan,error){
 var plan companionPlan
 q:=url.Values{"device_id":{t.binding.Device},"record_id":{record}}
 req,e:=http.NewRequestWithContext(ctx,"GET",t.binding.Origin+"/v3/android/companion?"+q.Encode(),nil)
 if e!=nil{return plan,e};req.Header.Set("Authorization","Bearer "+t.binding.Token)
 res,e:=t.client.Do(req);if e!=nil{return plan,e};defer res.Body.Close()
 if res.StatusCode!=200{return plan,errors.New("companion plan unavailable")}
 raw,e:=io.ReadAll(io.LimitReader(res.Body,16385))
 if e!=nil||len(raw)>16384||json.Unmarshal(raw,&plan)!=nil||!plan.valid(record){return companionPlan{},errors.New("invalid companion plan")}
 return plan,nil
}
type companionRequest struct{
 List bool `json:"list,omitempty"`
 Record string `json:"record_id"`
 Binding string `json:"binding"`
 Format string `json:"format,omitempty"`
 Name string `json:"name,omitempty"`
 Size int64 `json:"size,omitempty"`
 SHA string `json:"sha256,omitempty"`
}
func(r companionRequest)valid()bool{
 if r.List{return r.Record==""&&r.Binding==""&&r.Format==""&&r.Name==""&&r.Size==0&&r.SHA==""}
 if !validHex(r.Record,32)||!validHex(r.Binding,32){return false}
 if r.Format==""{return r.Size==0&&r.Name==""&&r.SHA==""}
 return (r.Format=="wav"||r.Format=="mp3")&&r.Size>44&&r.Size<=64<<20&&validHex(r.SHA,32)&&validAndroidOriginalName(r.Name)&&strings.HasSuffix(r.Name,"."+r.Format)
}
type companionReply struct{
 OK bool `json:"ok"`
 Plan companionPlan `json:"plan"`
 Records []string `json:"records,omitempty"`
 Binding string `json:"binding,omitempty"`
}
func companionReplyTo(c *net.UnixConn,p companionReply){
 _=c.SetWriteDeadline(time.Now().Add(3*time.Second))
 if _,e:=c.Write([]byte{1});e==nil{_=json.NewEncoder(c).Encode(p)}
}
// Only completed, locally authenticated receipts are eligible. The legacy
// single-record preview is read-only here; its state is never rewritten.
func companionParent(q *autoQueue,id string)(spoolManifest,error){
 if q.completed(id){return q.ready(id)}
 r:=syncRunner{dir:q.dir}
 p,e:=r.read();if e!=nil||p.Phase!="done"||p.Record!=id{return spoolManifest{},errors.New("no completed parent")}
 m,e:=r.ready();if e!=nil||m.Record!=id||q.authorized(m)!=nil{return spoolManifest{},errors.New("legacy receipt mismatch")}
 return m,nil
}
func companionRecords(q *autoQueue,binding string,device string)([]string,error){
 files,e:=os.ReadDir(q.root);if e!=nil{return nil,e}
 seen:=map[string]bool{}
 for _,f:=range files{
  if !f.IsDir()||!strings.HasPrefix(f.Name(),"ready-"){continue}
  id:=strings.TrimPrefix(f.Name(),"ready-")
  if !validHex(id,32){continue}
  m,e:=companionParent(q,id)
  if e==nil&&m.Binding==binding&&m.Device==device{seen[id]=true}
 }
 r:=syncRunner{dir:q.dir};p,e:=r.read()
 if e==nil&&p.Phase=="done"{
  m,e:=companionParent(q,p.Record);if e==nil&&m.Binding==binding&&m.Device==device{seen[p.Record]=true}
 }
 if len(seen)>autoQueueMaxRecords+1{return nil,errors.New("companion receipt limit")}
 ids:=make([]string,0,len(seen));for id:=range seen{ids=append(ids,id)};sort.Strings(ids);return ids,nil
}
func(m *cloudManager) companionConnection(c *net.UnixConn){
 defer c.Close()
 uid,e:=peer(c);if e!=nil||uid!=1000{return}
 _=c.SetReadDeadline(time.Now().Add(3*time.Second))
 reader:=bufio.NewReaderSize(c,8192);raw,e:=reader.ReadSlice('\n');if e!=nil{return}
 var in companionRequest
 dec:=json.NewDecoder(bytes.NewReader(raw));dec.DisallowUnknownFields()
 if dec.Decode(&in)!=nil||dec.Decode(new(any))!=io.EOF||!in.valid(){return}
 if !androidMigrationRead(){return};defer androidMigrationGate.RUnlock()
 m.mu.Lock();binding:=m.disk
 if m.active||m.storageFailed||m.syncCancel!=nil||binding.Token==""||binding.Pending!=nil||(!in.List&&migrationFingerprint(binding)!=in.Binding){m.mu.Unlock();return}
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Minute)
 m.syncCancel=cancel;m.mu.Unlock()
 defer func(){cancel();m.mu.Lock();m.syncCancel=nil;m.mu.Unlock()}()
 q:=autoQueue{dir:m.dir,root:m.dir+"/sync-spool-v193"}
 if !q.enabled(){return}
 var manifest spoolManifest
 if !in.List{
  manifest,e=companionParent(&q,in.Record)
  if e!=nil||manifest.Binding!=in.Binding||manifest.Device!=binding.Device{return}
  if in.Format!=""&&in.Format==manifest.Offer.audioFormat(){return}
 }
 _=c.SetWriteDeadline(time.Now().Add(2*time.Second));if _,e=c.Write([]byte{2});e!=nil{return}
 var file *os.File
 if in.Format!=""{
  file,e=stageImage(c,reader,m.dir,documentPage{Size:in.Size,SHA:in.SHA});if e!=nil{return};defer file.Close()
 }
 _=c.SetReadDeadline(time.Now().Add(2*time.Second))
 if b,e:=reader.ReadByte();e!=nil||b!=1{return}
 if in.List{
  ids,e:=companionRecords(&q,migrationFingerprint(binding),binding.Device)
  if e!=nil||!q.enabled(){return}
  companionReplyTo(c,companionReply{OK:true,Records:ids,Binding:migrationFingerprint(binding)});return
 }
 t,e:=newSyncTransport(m.client,binding);if e!=nil{return}
 guard:=func()error{
  if e:=ctx.Err();e!=nil{return e}
  if !q.enabled(){return errors.New("auto sync disabled")}
  m.mu.Lock();defer m.mu.Unlock()
  if m.active||m.storageFailed||m.disk!=binding{return errors.New("binding changed")}
  return nil
 }
 done:=make(chan companionReply,1)
 go func(){
  plan,e:=t.companionPlan(ctx,in.Record)
  if e!=nil||plan.Primary!=manifest.Offer.audioFormat(){done<-companionReply{};return}
  if in.Format!=""{
   if plan.Wanted!=in.Format{done<-companionReply{};return}
   if !plan.Verified{
    meta:=syncRegistration{Device:binding.Device,Record:in.Record,Format:in.Format,Size:in.Size,SHA:in.SHA}
    receipt,e:=t.uploadMode(ctx,meta,file,guard,true,in.Name)
    if e!=nil||!receipt.Verified{done<-companionReply{};return}
    plan.Verified=true
   }
  }
  done<-companionReply{OK:guard()==nil,Plan:plan}
 }()
 finished:=false
 defer func(){cancel();if !finished{<-done}}()
 for{
  select{case result:=<-done:finished=true;if guard()!=nil{result=companionReply{}};companionReplyTo(c,result);return;default:}
  _=c.SetWriteDeadline(time.Now().Add(2*time.Second));if _,e=c.Write([]byte{0});e!=nil{return}
  _=c.SetReadDeadline(time.Now().Add(2*time.Second));if b,e:=reader.ReadByte();e!=nil||b!=1||guard()!=nil{return}
  select{case <-ctx.Done():return;case <-time.After(300*time.Millisecond):}
 }
}
func startCompanions(m *cloudManager)(*net.UnixListener,error){
 l,e:=net.ListenUnix("unix",&net.UnixAddr{Name:companionSocket,Net:"unix"});if e!=nil{return nil,e}
 go func(){for{c,e:=l.AcceptUnix();if e!=nil{return};m.companionConnection(c)}}()
 return l,nil
}
