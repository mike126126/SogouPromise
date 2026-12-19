package main
import(
 "bytes"
 "context"
 "crypto/aes"
 "crypto/cipher"
 "crypto/rand"
 "database/sql"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "regexp"
 "os"
 "path/filepath"
 "sort"
 "strings"
 "time"
)
type webProviderConfig struct{
 StorageMode,LocalID string
 LocalFolder string
 Provider,Region,S3Endpoint string
 PathStyle bool
 Secondary *webProviderConfig
 Access,Secret,Bucket,Prefix,Physical,Endpoint string
 AIKey,ASR,Proofread,Summary,Vision string
 TencentID,TencentKey string
 TencentOrigin string
 LiveEnabled bool
}
func webKey(s *store,create bool)([]byte,error){
 p:=filepath.Join(s.root,"master.key")
 f,e:=os.Lstat(p)
 if errors.Is(e,os.ErrNotExist)&&create{
  k:=make([]byte,32);if _,e=rand.Read(k);e!=nil{return nil,e}
  file,e:=os.OpenFile(p,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if e!=nil{return nil,e}
  _,e=file.Write(k);if e==nil{e=file.Sync()};ce:=file.Close();if e==nil{e=ce}
  if e!=nil{return nil,e}
  d,e:=os.Open(s.root);if e!=nil{return nil,e};defer d.Close();if e=d.Sync();e!=nil{return nil,e}
  return k,nil
 }
 if e!=nil||!f.Mode().IsRegular()||f.Mode().Perm()!=0600||f.Size()!=32{return nil,errors.New("private master.key missing or invalid; restore backup")}
 return os.ReadFile(p)
}
func providerCipher(k []byte)(cipher.AEAD,error){b,e:=aes.NewCipher(k);if e!=nil{return nil,e};return cipher.NewGCM(b)}
func loadWebProviders(s *store)(webProviderConfig,error){
 var c webProviderConfig;var raw []byte
 e:=s.db.QueryRow("SELECT ciphertext FROM web_provider_config WHERE id=1").Scan(&raw)
 if errors.Is(e,sql.ErrNoRows){return c,nil};if e!=nil{return c,e}
 k,e:=webKey(s,false);if e!=nil{return c,e};a,e:=providerCipher(k);if e!=nil{return c,e}
 if len(raw)<a.NonceSize()+a.Overhead(){return c,errors.New("invalid encrypted configuration")}
 b,e:=a.Open(nil,raw[:a.NonceSize()],raw[a.NonceSize():],[]byte("sogoupromise-web-provider-v1"))
 if e!=nil||json.Unmarshal(b,&c)!=nil{return c,errors.New("provider configuration decryption failed")}
 return c,nil
}
func encryptWebProviders(s *store,c webProviderConfig)([]byte,error){
 var n int;if e:=s.db.QueryRow("SELECT count(*) FROM web_provider_config").Scan(&n);e!=nil{return nil,e}
 k,e:=webKey(s,n==0);if e!=nil{return nil,e};a,e:=providerCipher(k);if e!=nil{return nil,e}
 raw,e:=json.Marshal(c);if e!=nil{return nil,e}
 nonce:=make([]byte,a.NonceSize());if _,e=rand.Read(nonce);e!=nil{return nil,e}
 return a.Seal(nonce,nonce,raw,[]byte("sogoupromise-web-provider-v1")),nil
}
func validSecret(v string)bool{return len(v)>0&&len(v)<=1024&&strings.TrimSpace(v)==v&&!strings.ContainsAny(v,"\r\n\x00")}
func validModel(v string)bool{return len(v)>0&&len(v)<=180&&strings.TrimSpace(v)==v&&!strings.ContainsAny(v,"\r\n\x00")}
func(c webProviderConfig) doge()(*dogeStore,error){
 if c.Access==""&&c.Secret==""&&c.Bucket==""&&c.Prefix==""{return nil,nil}
 if !validSecret(c.Access)||!validSecret(c.Secret)||!dogeLabel.MatchString(c.Bucket)||!dogeLabel.MatchString(c.Prefix){return nil,errors.New("invalid storage settings")}
 return &dogeStore{access:c.Access,secret:c.Secret,bucket:c.Bucket,prefix:c.Prefix,physical:c.Physical,endpoint:c.Endpoint,client:providerClient()},nil
}
// Existing encrypted configurations without StorageMode are DogeCloud and
// keep their original persisted target. Never interpret them as local storage.
func(c webProviderConfig) mode()string{
 if c.StorageMode==""&&c.Bucket!=""{return "cloud"}
 return c.StorageMode
}
func(c webProviderConfig) target()string{
 switch c.mode(){
 case "local":return "local/"+c.LocalID
 case "cloud":
  if c.Provider=="s3"{return "s3/"+c.S3Endpoint+"/"+c.Bucket+"/"+c.Prefix}
  return c.Bucket+"/"+c.Prefix
 }
 return ""
}
func sameStorage(a,b webProviderConfig)bool{
 if a.mode()!=b.mode(){return false};if a.mode()=="local"{return a.LocalFolder==b.LocalFolder};return a.mode()=="cloud"&&a.Provider==b.Provider&&a.Bucket==b.Bucket&&a.S3Endpoint==b.S3Endpoint
}
func(c webProviderConfig) destination(s *store)(storageDestination,error){
 var remote remoteBackend
 switch c.mode(){
 case "":
  if c.AIKey!=""||c.Access!=""||c.Secret!=""||c.Prefix!=""||c.LocalID!=""||c.Physical!=""||c.Endpoint!=""{return storageDestination{},errors.New("storage configuration incomplete")}
  return storageDestination{},nil
 case "local":
  if !validHex(c.LocalID,32)||c.Access!=""||c.Secret!=""||c.Bucket!=""||c.Prefix!=""||c.Physical!=""||c.Endpoint!=""{return storageDestination{},errors.New("invalid local storage settings")}
  if fnosStorageEnabled()&&c.LocalFolder==""{return storageDestination{},errors.New("NAS local folder required")}
  if c.LocalFolder!=""&&!fnosStorageEnabled(){return storageDestination{},errors.New("NAS storage requires explicit NAS mode")}
  remote=c.localBackend(s)
 case "cloud":
  if c.Provider=="s3"{
   d,e:=c.s3();if e!=nil{return storageDestination{},e};remote=d
  }else{
   d,e:=c.doge();if e!=nil||d==nil||c.Physical==""||c.Endpoint==""||c.LocalID!=""{return storageDestination{},errors.New("storage identity missing or invalid")}
   remote=d
  }
 default:return storageDestination{},errors.New("invalid storage mode")
 }
 bindOriginalNaming(remote,s,c.target())
 dest:=storageDestination{target:c.target(),remote:remote}
 switch d:=remote.(type){case *localAudioStore:dest.probe=func(ctx context.Context)error{return d.probe(ctx,false,false)};case *dogeStore:dest.probe=func(ctx context.Context)error{return checkDogeProbe(ctx,d,io.Discard)}}
 return dest,nil
}
func(c webProviderConfig) s3()(*dogeStore,error){
 u,e:=url.Parse(c.S3Endpoint)
 if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||(u.Path!=""&&u.Path!="/")||
 !validSecret(c.Access)||!validSecret(c.Secret)||!dogeLabel.MatchString(c.Bucket)||!dogeLabel.MatchString(c.Prefix)||
 !regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,62}$").MatchString(c.Region){return nil,errors.New("invalid HTTPS S3 endpoint, region or credentials")}
 return &dogeStore{access:c.Access,secret:c.Secret,bucket:c.Bucket,prefix:c.Prefix,physical:c.Bucket,endpoint:u.Host,region:c.Region,pathStyle:c.PathStyle,creds:dogeCredentials{Access:c.Access,Secret:c.Secret},client:providerClient()},nil
}
func(c webProviderConfig) stage(s *store)(*stageB,error){
 dest,e:=c.destination(s);if e!=nil{return nil,e};if dest.remote==nil{return nil,nil}
 b:=&stageB{s:s,remote:dest.remote}
 if c.Secondary!=nil{
  if c.Secondary.Secondary!=nil{return nil,errors.New("at most two storages")}
  second,e:=c.Secondary.destination(s);if e!=nil{return nil,e}
  if second.remote==nil||dest.target==second.target||sameStorage(c,*c.Secondary){return nil,errors.New("duplicate or invalid secondary")}
  b.remote=&dualStore{s:s,home:dest,backup:second}
 }
 if c.AIKey!=""{
  if !validSecret(c.AIKey)||!supportedASR(c.ASR)||!validModel(c.Proofread)||!validModel(c.Summary){return nil,errors.New("invalid AI settings")}
  b.ai=&siliconClient{key:c.AIKey,asrModel:c.ASR,chatModel:c.Proofread,http:providerClient(),base:"https://api.siliconflow.cn/v1"}
  b.asrModel=c.ASR;b.chatModel=c.Proofread;b.summaryModel=c.Summary;b.visionModel=c.Vision
  if c.Vision!=""&&!validModel(c.Vision){return nil,errors.New("invalid vision model")}
  if c.ASR==tencentModel&&(!validSecret(c.TencentID)||!validSecret(c.TencentKey)){return nil,errors.New("腾讯云密钥缺失")};if validSecret(c.TencentID)&&validSecret(c.TencentKey){var origin string;if fnosStorageEnabled(){origin=c.TencentOrigin;if !validOrigin(origin){return nil,errors.New("腾讯云录音识别需要可信 HTTPS 地址")}}else if e=s.db.QueryRow("SELECT origin FROM web_install WHERE id=1").Scan(&origin);e!=nil{return nil,e};b.tencent=&tencentASR{c.TencentID,c.TencentKey,origin,providerClient()}}
 }
 return b,nil
}
func(c webProviderConfig) localBackend(s *store)*localAudioStore{
 d:=localBackend(s,c.LocalID)
 if c.LocalFolder!=""{d.dataDir=c.LocalFolder;d.fnos=true}
 return d
}
type webProviderRequest struct{
 Action string `json:"action"`
 LocalFolder string `json:"local_folder"`
 FolderName string `json:"folder_name"`
 Mode string `json:"storage_mode,omitempty"`
 Provider string `json:"provider"`
 Endpoint string `json:"endpoint"`
 Region string `json:"region"`
 PathStyle bool `json:"path_style"`
 Access string `json:"access_key"`
 Secret string `json:"secret_key"`
 Bucket string `json:"bucket"`
 AIKey string `json:"api_key"`
 ASR string `json:"asr"`
 TextModel string `json:"text_model"`
 Vision *string `json:"vision_model"`
 Proofread string `json:"proofread"`
 Summary string `json:"summary"`
 Consent bool `json:"consent"`
 BackupOriginal bool `json:"backup_original"`
 TencentID string `json:"tencent_id"`
 TencentKey string `json:"tencent_key"`
 LiveEnabled bool `json:"live_enabled"`
}
func(t *webRuntime) providerStatus(w http.ResponseWriter,r *http.Request){
 t.s.mu.Lock();defer t.s.mu.Unlock()
 if !t.handler.api.adminOK(r,false){http.Error(w,"administrator required",403);return}
 t.writeProviderStatus(w)
}
func(t *webRuntime) writeProviderStatus(w http.ResponseWriter){
 fallback:=t.cfg.ASR;if fallback==""{fallback=tencentModel};m,e:=t.s.selectedASR(fallback);if e!=nil{http.Error(w,"model settings unavailable",500);return}
 cfg:=t.cfg
 mode:=cfg.mode()
 info:=map[string]any{"storage_configured":mode!="","storage_mode":mode,"bucket":t.cfg.Bucket,"local_path":filepath.Join(t.s.root,localAudioDir),"ai_configured":t.cfg.AIKey!="","asr":m,"asr_options":asrOptions,"proofread":t.cfg.Proofread,"summary":t.cfg.Summary}
 var backup bool;if e=t.s.db.QueryRow("SELECT COALESCE((SELECT backup_original FROM sync_settings WHERE id=1),0)").Scan(&backup);e!=nil{http.Error(w,"sync settings unavailable",500);return};info["backup_original"]=backup
 info["fnos_storage"]=fnosStorageEnabled()
 info["tencent_configured"]=cfg.TencentID!=""&&cfg.TencentKey!="";info["live_enabled"]=cfg.LiveEnabled;info["provider"]=cfg.Provider;info["endpoint"]=cfg.S3Endpoint;info["region"]=cfg.Region;info["path_style"]=cfg.PathStyle
 if d,ok:=func()(*dualStore,bool){if t.s.phaseB==nil{return nil,false};v,ok:=t.s.phaseB.remote.(*dualStore);return v,ok}();ok{
  a,b,warning,e:=d.roles();if e!=nil{http.Error(w,"storage status unavailable",500);return};n,e:=d.missing(b.target);if e!=nil{http.Error(w,"storage status unavailable",500);return};m,e:=d.missing(a.target);if e!=nil{http.Error(w,"storage status unavailable",500);return}
  active,standby:=cfg,*cfg.Secondary;if a.target!=cfg.target(){active,standby=standby,active};info["storage_mode"]=active.mode();info["bucket"]=active.Bucket;info["provider"]=active.Provider;info["endpoint"]=active.S3Endpoint;info["region"]=active.Region;info["path_style"]=active.PathStyle;cfg=active;mode=active.mode()
  info["dual_storage"]=true;info["primary"]=storageDescription(active);info["secondary"]=storageDescription(standby);info["replica_pending"]=n;info["primary_missing"]=m;info["storage_warning"]=warning
 }
 if t.s.phaseB!=nil{if known,unknown,pending,e:=t.s.phaseB.originalNameStatus();e==nil{info["original_names_known"]=known;info["original_names_unknown"]=unknown;info["original_name_copies_pending"]=pending}}
 info["vision_model"]=t.cfg.Vision
 if t.cfg.Proofread==t.cfg.Summary{info["text_model"]=t.cfg.Proofread}else{info["legacy_text_models"]=true}
 if mode=="local"{
  d:=cfg.localBackend(t.s)
  info["local_path"]=d.path();info["local_folder"]=cfg.LocalFolder
  r,er:=d.open()
  info["local_storage_available"]=er==nil
  if er==nil{if sp,e:=localAudioSpace(r);e==nil{info["local_free_bytes"]=sp.free};r.Close()}
 }
 writeJSON(w,info)
}
func siliconModels(ctx context.Context,key,subtype string)([]string,error){
 if !validSecret(key)||(subtype!="chat"&&subtype!="speech-to-text"){return nil,errors.New("invalid API key or model category")}
 req,e:=http.NewRequestWithContext(ctx,"GET","https://api.siliconflow.cn/v1/models?sub_type="+subtype,nil);if e!=nil{return nil,e}
 req.Header.Set("Authorization","Bearer "+key)
 res,e:=providerClient().Do(req);if e!=nil{return nil,errors.New("无法连接硅基流动，请检查服务器网络后重试")};defer res.Body.Close()
 switch res.StatusCode{
 case 200:
 case 401,403:return nil,errors.New("硅基流动拒绝访问模型列表，请检查密钥是否过期、已冻结或权限不足；旧版密钥请在官方控制台轮转为新版")
 case 402:return nil,errors.New("硅基流动账户额度不足，请检查账户余额")
 case 429:return nil,errors.New("硅基流动请求频率受限，请稍后重试")
 default:return nil,errors.New("硅基流动模型列表请求失败，请稍后重试")
 }
 var v struct{Data []struct{ID string}}
 raw,e:=io.ReadAll(io.LimitReader(res.Body,(2<<20)+1));if e!=nil||len(raw)>2<<20||json.Unmarshal(raw,&v)!=nil{return nil,errors.New("硅基流动返回的模型列表格式异常")}
 seen:=map[string]bool{};ids:=[]string{}
 for _,m:=range v.Data{if validModel(m.ID)&&!seen[m.ID]{seen[m.ID]=true;ids=append(ids,m.ID)}}
 sort.Strings(ids);if len(ids)==0{return nil,errors.New("硅基流动未返回该类别的可用模型")}
 return ids,nil
}
func includesModel(ids []string,v string)bool{for _,x:=range ids{if x==v{return true}};return false}
// Validate individual fields before making provider requests; do not hide
// missing selections and stale catalog entries behind a generic error.
// Accept the unified field, or a legacy client with identical text selections.
func unifiedTextModel(v webProviderRequest)string{
 if v.TextModel!=""{
  if (v.Proofread!=""&&v.Proofread!=v.TextModel)||(v.Summary!=""&&v.Summary!=v.TextModel){return ""}
  return v.TextModel
 }
 if v.Proofread==v.Summary{return v.Proofread}
 return ""
}
func validateAISelection(v webProviderRequest)error{
 if v.ASR==""{return errors.New("请选择语音识别模型")}
 if !selectableASR(v.ASR){return errors.New("所选语音识别模型暂不受支持，请重新选择")}
 if !validModel(unifiedTextModel(v)){return errors.New("请选择统一的文本处理模型")}
 if !v.Consent{return errors.New("请勾选确认 AI 服务可能产生的费用")}
 return nil
}
func validateAICatalog(v webProviderRequest,asr,chat []string)error{
 if v.ASR!=tencentModel&&!includesModel(asr,v.ASR){return errors.New("所选语音识别模型已不在当前可用列表中，请重新获取模型并选择")}
 if !includesModel(chat,unifiedTextModel(v)){return errors.New("所选文本处理模型已不在当前可用列表中，请重新获取模型并选择")}
 return nil
}
func(t *webRuntime) providerChange(w http.ResponseWriter,r *http.Request,origin string){
 if r.Header.Get("Origin")!=origin{http.Error(w,"origin rejected",403);return}
 if !t.configMu.TryLock(){http.Error(w,"configuration test already running",409);return};defer t.configMu.Unlock()
 t.gate.RLock()
 if t.handler==nil||(!t.handler.api.nas&&t.handler.api.origin!=origin){t.gate.RUnlock();http.Error(w,"administrator required",403);return}
 t.s.mu.Lock();ok:=t.handler.api.adminOK(r,true);t.s.mu.Unlock()
 c:=t.cfg;t.gate.RUnlock()
 if !ok{http.Error(w,"administrator required",403);return}
 var v webProviderRequest
 if readJSON(w,r,&v)!=nil{http.Error(w,"invalid settings",400);return}
 _=http.NewResponseController(w).SetWriteDeadline(time.Now().Add(90*time.Second))
 ctx,cancel:=context.WithTimeout(r.Context(),45*time.Second);defer cancel()
 switch v.Action{
 case "fnos_reset_local":
  if !fnosStorageEnabled(){http.NotFound(w,r);return}
  if !v.Consent{http.Error(w,"请确认备份旧标识目录",400);return}
  if e:=fnosResetLocal(t.s,c,v.LocalFolder);e!=nil{http.Error(w,e.Error(),422);return}
  writeJSON(w,map[string]any{"reset":true});return
 case "fnos_mkdir":
  if !fnosStorageEnabled(){http.NotFound(w,r);return}
  if e:=fnosMkdir(v.LocalFolder,v.FolderName);e!=nil{http.Error(w,"无法创建目录，请检查授权、名称及权限",422);return}
  writeJSON(w,map[string]any{"created":true});return
 case "secondary_test","secondary_save","secondary_update","primary_update","secondary_update_test","primary_test":
  if c.mode()==""{http.Error(w,"请先配置主存储",409);return}
  update:=v.Action=="secondary_update"||v.Action=="primary_update"||v.Action=="secondary_update_test"||v.Action=="primary_test"
  testOnly:=v.Action=="secondary_test"||v.Action=="secondary_update_test"||v.Action=="primary_test"
  if c.Secondary!=nil&&!update{http.Error(w,"最多配置两个存储；请先处理现有副存储",409);return}
  if c.Secondary==nil&&update{http.Error(w,"尚未配置副存储",409);return}
  dest:=webProviderConfig{}
  updateHome:=false
  if c.Secondary!=nil{
   d,ok:=t.s.phaseB.remote.(*dualStore);if !ok{http.Error(w,"storage status unavailable",409);return}
   a,_,_,e:=d.roles();if e!=nil{http.Error(w,"storage status unavailable",409);return}
   updateHome=(v.Action=="primary_update"||v.Action=="primary_test")== (a.target==c.target())
   if updateHome{dest=c;dest.Secondary=nil}else{dest=*c.Secondary}
  }
  if e:=prepareStorage(ctx,t.s,&dest,v,!testOnly);e!=nil{msg:=e.Error();if fnosStorageEnabled()&&v.Mode=="local"{msg=fnosStorageMessage(e)};http.Error(w,msg,422);return}
  if !updateHome&&(dest.target()==c.target()||sameStorage(dest,c)){http.Error(w,"不能选择同一个本地存储或目标",409);return}
  if testOnly{writeJSON(w,map[string]any{"verified":true});return}
  if updateHome{dest.Secondary=c.Secondary;dest.TencentID=c.TencentID;dest.TencentKey=c.TencentKey;dest.TencentOrigin=c.TencentOrigin;dest.LiveEnabled=c.LiveEnabled;c=dest}else{c.Secondary=&dest}
 case "sync_policy":
  t.s.mu.Lock();defer t.s.mu.Unlock();if !t.handler.api.adminOK(r,true){http.Error(w,"administrator required",403);return};if _,e:=t.s.db.Exec("INSERT INTO sync_settings(id,backup_original) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET backup_original=excluded.backup_original",v.BackupOriginal);e!=nil{http.Error(w,"无法保存同步策略",500);return};t.writeProviderStatus(w);return
 case "storage_switch","storage_disable_secondary":
  if c.Secondary==nil||!v.Consent{http.Error(w,"请确认主副存储切换或停用",400);return}
 case "storage_test","storage_save":
  if c.Secondary!=nil{http.Error(w,"请在双存储管理中操作",409);return}
  if c.mode()!=""&&v.Mode!=""&&c.mode()!=v.Mode{http.Error(w,"切换存储方式需要迁移；请新增副存储",409);return}
  if e:=prepareStorage(ctx,t.s,&c,v,v.Action=="storage_save");e!=nil{msg:=e.Error();if fnosStorageEnabled()&&v.Mode=="local"{msg=fnosStorageMessage(e)};http.Error(w,msg,422);return}
  if v.Action=="storage_test"{writeJSON(w,map[string]any{"verified":true,"storage_mode":c.mode(),"report":"存储读写、校验、分段读取及隐私检测通过。"});return}
 case "ai_models","ai_save":
  if v.AIKey!=""{c.AIKey=v.AIKey}
  if !validSecret(c.AIKey){http.Error(w,"请输入有效的硅基流动 API Key",400);return}
  if v.Action=="ai_save"{
   if c.mode()==""{http.Error(w,"请先配置存储，再启用 AI 服务",409);return}
   if e:=validateAISelection(v);e!=nil{http.Error(w,e.Error(),400);return}
  }
  lookup:=t.lookupModels;if lookup==nil{lookup=siliconModels}
  chat,e:=lookup(ctx,c.AIKey,"chat");if e!=nil{http.Error(w,"文本模型："+e.Error(),422);return}
  asr,e:=lookup(ctx,c.AIKey,"speech-to-text");if e!=nil{http.Error(w,"语音识别模型："+e.Error(),422);return}
  if v.Action=="ai_models"{writeJSON(w,map[string]any{"chat":chat,"asr":asr});return}
  if e=validateAICatalog(v,asr,chat);e!=nil{http.Error(w,e.Error(),400);return}
  if v.Vision!=nil{if *v.Vision!=""&&(!validModel(*v.Vision)||!includesModel(chat,*v.Vision)){http.Error(w,"图片识别模型不在当前可用列表中",400);return};c.Vision=*v.Vision}
  if v.TencentID!=""{c.TencentID=v.TencentID};if v.TencentKey!=""{c.TencentKey=v.TencentKey};if v.ASR==tencentModel&&(!validSecret(c.TencentID)||!validSecret(c.TencentKey)){http.Error(w,"请填写腾讯云 SecretId 和 SecretKey",400);return};c.LiveEnabled=v.LiveEnabled
  if fnosStorageEnabled()&&validSecret(c.TencentID)&&validSecret(c.TencentKey){if strings.HasPrefix(origin,"https://"){c.TencentOrigin=origin};if !validOrigin(c.TencentOrigin){http.Error(w,"腾讯云文件识别需要先通过可信 HTTPS 地址配置",422);return}}
  c.ASR=v.ASR;c.Proofread=unifiedTextModel(v);c.Summary=c.Proofread
 default:http.Error(w,"unknown action",400);return
 }
 // Adding the first replica does not change the active primary. Its
 // in-flight writes register a copy at commit. Destructive role/credential
 // changes still wait for the primary's current operation.
 if v.Action!="secondary_save"{t.storageWork.Lock();defer t.storageWork.Unlock()}
 t.gate.Lock();defer t.gate.Unlock()
 if r.Context().Err()!=nil{return}
 if ctx.Err()!=nil{http.Error(w,"存储操作尚未到达安全切换点，请稍后重试",409);return}
 s:=t.s;s.mu.Lock();defer s.mu.Unlock()
 if !t.handler.api.adminOK(r,true){http.Error(w,"administrator required",403);return}
 if e:=s.dbWriteBudget();e!=nil{http.Error(w,"insufficient database storage",507);return}
 if v.Action=="sync_policy"{
  if _,e:=s.db.Exec("INSERT INTO sync_settings(id,backup_original) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET backup_original=excluded.backup_original",v.BackupOriginal);e!=nil{http.Error(w,"无法保存同步策略",500);return}
  t.writeProviderStatus(w);return
 }
 old:=t.cfg
 // Image copy topology is immutable until image migration/replica repair is implemented.
 if v.Action=="secondary_save"||v.Action=="storage_disable_secondary"{var n int;if e:=s.db.QueryRow("SELECT count(*) FROM image_documents WHERE state<>'deleted'").Scan(&n);e!=nil||n>0{http.Error(w,"存在图片文档，暂不能增减副存储；请先完成图片存储迁移。",409);return}}
 if v.Action=="storage_switch"||v.Action=="storage_disable_secondary"{
  d,ok:=s.phaseB.remote.(*dualStore);if !ok{http.Error(w,"双存储不可用",409);return}
  a,b,_,e:=d.roles();if e!=nil{http.Error(w,"存储状态异常",500);return}
  target:=b;if v.Action=="storage_disable_secondary"{target=a}
  n,e:=d.missing(target.target);if e!=nil||n!=0{http.Error(w,"目标存储尚未补齐，不能切换或停用",409);return}
  if e=target.probe(ctx);e!=nil{http.Error(w,"目标存储不可用",422);return}
  if v.Action=="storage_switch"{
   if _,e=s.db.Exec("UPDATE storage_roles SET active=?,failures=0,warning='' WHERE id=1",b.target);e!=nil{http.Error(w,"切换失败",500);return}
   t.writeProviderStatus(w);return
  }
  var deletes int
  if e=s.db.QueryRow("SELECT count(*) FROM remote_assets a JOIN record_library l USING(device_id,record_id) WHERE l.cloud_deleted<>0 AND a.state<>'deleted'").Scan(&deletes);e!=nil||deletes>0{http.Error(w,"尚有待删除文件，暂不可停用副存储",409);return}
  if a.target!=c.target(){v:=*c.Secondary;v.AIKey=c.AIKey;v.ASR=c.ASR;v.Proofread=c.Proofread;v.Summary=c.Summary;v.Vision=c.Vision;v.TencentID=c.TencentID;v.TencentKey=c.TencentKey;v.TencentOrigin=c.TencentOrigin;v.LiveEnabled=c.LiveEnabled;c=v}
  c.Secondary=nil
 }
 b,e:=c.stage(s);if e!=nil{http.Error(w,"invalid provider settings",400);return}
 raw,e:=encryptWebProviders(s,c);if e!=nil{http.Error(w,"cannot encrypt settings; existing configuration unchanged",500);return}
 tx,e:=s.db.Begin();if e!=nil{http.Error(w,"cannot save settings",500);return};defer tx.Rollback()
 target:=c.target()
 if old.Secondary==nil&&c.Secondary!=nil{
  if e=seedDual(tx,target,c.Secondary.target());e!=nil{http.Error(w,"cannot initialize replica state",500);return}
 }
 if v.Action=="storage_disable_secondary"{
  if _,e=tx.Exec("UPDATE stageb_config SET target=? WHERE id=1",target);e!=nil{http.Error(w,"cannot save active target",500);return}
  if _,e=tx.Exec("DELETE FROM storage_roles");e!=nil{http.Error(w,"cannot save storage role",500);return}
  if _,e=tx.Exec("DELETE FROM storage_copies");e!=nil{http.Error(w,"cannot clear inactive receipts",500);return}
 }
 if _,e=tx.Exec("INSERT OR IGNORE INTO stageb_config(id,target) VALUES(1,?)",target);e!=nil{http.Error(w,"cannot save storage target",500);return}
 var saved string;if e=tx.QueryRow("SELECT target FROM stageb_config WHERE id=1").Scan(&saved);e!=nil||saved!=target{http.Error(w,"storage migration required",409);return}
 if _,e=tx.Exec("INSERT INTO web_provider_config(id,ciphertext) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET ciphertext=excluded.ciphertext",raw);e!=nil{http.Error(w,"cannot save settings",500);return}
 if v.Action=="ai_save"{
  if old.ASR!=c.ASR{
   if _,e=tx.Exec(`DELETE FROM ai_segments WHERE EXISTS(SELECT 1 FROM ai_jobs j WHERE j.device_id=ai_segments.device_id AND j.record_id=ai_segments.record_id AND j.kind='asr' AND j.state='blocked' AND j.model<>?)`,c.ASR);e!=nil{http.Error(w,"cannot reset failed jobs",500);return}
   if _,e=tx.Exec(`UPDATE ai_jobs SET state='queued',model='',attempts=0,next_at=0,error='' WHERE kind='asr' AND state='blocked' AND model<>? AND NOT EXISTS(SELECT 1 FROM tencent_tasks t WHERE t.device_id=ai_jobs.device_id AND t.record_id=ai_jobs.record_id)`,c.ASR);e!=nil{http.Error(w,"cannot reset failed jobs",500);return}
  };if _,e=tx.Exec("DELETE FROM ai_pause");e!=nil{http.Error(w,"cannot resume AI",500);return}
  if _,e=tx.Exec("INSERT INTO asr_settings(id,model) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET model=excluded.model",c.ASR);e!=nil{http.Error(w,"cannot save model",500);return}
 }
 if e=tx.Commit();e!=nil{http.Error(w,"cannot save settings",500);return}
 t.cfg=c;s.phaseB=b;t.writeProviderStatus(w)
}




// Use exact existing destination identity for credential repair; a different
// destination must be added as secondary and copied before promotion.
func storageDescription(c webProviderConfig)map[string]any{
 return map[string]any{"mode":c.mode(),"provider":c.Provider,"bucket":c.Bucket,"endpoint":c.S3Endpoint,"region":c.Region,"path_style":c.PathStyle,"local_folder":c.LocalFolder}
}
func prepareStorage(ctx context.Context,s *store,c *webProviderConfig,v webProviderRequest,save bool)error{
 mode:=v.Mode;if mode==""{mode="cloud"}
 if mode!="local"&&mode!="cloud"{return errors.New("请选择本地存储或云存储")}
 fresh:=c.mode()==""
 if !fresh&&c.mode()!=mode{return errors.New("切换存储方式需要迁移；请新增副存储")}
 c.StorageMode=mode
 if mode=="local"{
  if v.Access!=""||v.Secret!=""||v.Bucket!=""{return errors.New("本地存储不需要密钥")}
  if fnosStorageEnabled(){
   if !fresh&&v.LocalFolder!=""&&v.LocalFolder!=c.LocalFolder{return errors.New("更换目录需要通过新增副存储迁移")}
   if fresh{c.LocalFolder=v.LocalFolder}
   r,e:=fnosOpenFolder(c.LocalFolder);if e!=nil{return errors.New("请选择飞牛已授权的存储目录")};r.Close()
  }else if v.LocalFolder!=""||c.LocalFolder!=""{return errors.New("自定义目录仅在飞牛模式启用")}
  if fresh{
   k,e:=webKey(s,true);if e!=nil{return e}
   seed:=append([]byte("sogoupromise-local-storage-v1:"),k...)
   if c.LocalFolder!=""{seed=append(append([]byte("sogoupromise-fnos-storage-v1:"),k...),[]byte("\x00"+c.LocalFolder)...)}
   c.LocalID=hashHex(seed)
  }
  return c.localBackend(s).probe(ctx,fresh,save)
 }
 provider:=v.Provider;if provider==""{provider="doge"}
 previous:=c.Provider;if previous==""{previous="doge"}
 if !fresh&&(provider!=previous||v.Bucket!=c.Bucket||provider=="s3"&&(strings.TrimSuffix(v.Endpoint,"/")!=c.S3Endpoint||v.Region!=c.Region||v.PathStyle!=c.PathStyle)){return errors.New("更换存储目标需先迁移，原数据保留")}
 if v.Access!=""{c.Access=v.Access};if v.Secret!=""{c.Secret=v.Secret}
 c.Bucket=v.Bucket
 if c.Prefix==""{var e error;c.Prefix,e=randomHex(16);if e!=nil{return e}}
 var d *dogeStore;var e error
 switch provider{
 case "doge":c.Provider="";d,e=c.doge()
 case "s3":c.Provider="s3";c.S3Endpoint=strings.TrimSuffix(v.Endpoint,"/");c.Region=v.Region;c.PathStyle=v.PathStyle;d,e=c.s3()
 default:return errors.New("不支持的云存储类型")
 }
 if e!=nil||d==nil{return errors.New("存储配置无效，请检查密钥和存储空间名称")}
 var report bytes.Buffer
 if e=checkDogeProbe(ctx,d,&report);e!=nil{return errors.New("云存储检测失败：\n"+report.String())}
 if provider=="doge"{c.Physical=d.physical;c.Endpoint=d.endpoint}
 return nil
}
