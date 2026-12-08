package main

import (
 "database/sql"
 "errors"
 "net/http"
 "os"
)

const defaultASRModel = "XingChenAGI/XingChenASR-Diarize-V3.0"
const asrSettingsSchema = `CREATE TABLE IF NOT EXISTS asr_settings (id INTEGER PRIMARY KEY CHECK(id=1), model TEXT NOT NULL);`
type asrOption struct {
 ID string `json:"id"`
 Name string `json:"name"`
 Description string `json:"description"`
 Timestamps bool `json:"timestamps"`
}
var asrOptions=[]asrOption{
 {tencentModel,"腾讯云 · 录音文件识别","每月免费额度 10 小时（以账号及官方规则为准），超额可能收费 · 支持时间戳",true},
 {defaultASRModel,"XingChenASR-Diarize V3.0","硅基流动接口不提供结构化时间戳",false},
 {"XingChenAGI/XingChenASR-V3.2-Ultra","XingChenASR V3.2-Ultra","硅基流动接口不提供结构化时间戳",false},
 {"FunAudioLLM/SenseVoiceSmall","SenseVoiceSmall","轻量多语言 · 不带时间戳",false},
}
func selectableASR(model string)bool{
 for _,v:=range asrOptions{if v.ID==model{return true}}
 return false
}
func supportedASR(model string)bool{return selectableASR(model)||model=="TeleAI/TeleSpeechASR"}

func(s *store) selectedASR(fallback string)(string,error){
 var model string
 e:=s.db.QueryRow("SELECT model FROM asr_settings WHERE id=1").Scan(&model)
 if errors.Is(e,sql.ErrNoRows){
  if fallback==""{fallback=defaultASRModel}
  if !supportedASR(fallback){return "",errors.New("unsupported configured ASR model")}
  return fallback,nil
 }
 if e!=nil{return "",e}
 if !selectableASR(model){return "",errors.New("invalid saved ASR model")}
 return model,nil
}
func(b *stageB) modelForASR(w aiWork)(string,error){
 var pinned string
 e:=b.s.db.QueryRow("SELECT model FROM ai_jobs WHERE device_id=? AND record_id=? AND kind='asr' AND template=''",w.device,w.record).Scan(&pinned)
 if e!=nil{return "",e}
 if pinned!=""{
  if _,ok:=b.ai.(*siliconClient);ok&&!supportedASR(pinned){return "",errors.New("unsupported pinned ASR model")}
  return pinned,nil
 }
 if _,ok:=b.ai.(*siliconClient);!ok{return b.asrModel,nil}
 return b.s.selectedASR(b.asrModel)
}
func(a *api) asrSettings(w http.ResponseWriter,r *http.Request){
 mut:=r.Method=="POST"
 if !mut&&r.Method!="GET"{libraryFail(w,liberr(405,"method_not_allowed","Method not allowed."));return}
 s:=a.s;s.mu.Lock();defer s.mu.Unlock()
 if !a.adminOK(r,mut){libraryFail(w,liberr(403,"admin_required","Login and CSRF required."));return}
 fallback:=os.Getenv("SOGOU_ASR_MODEL")
 configured:=s.phaseB!=nil&&s.phaseB.ai!=nil
 if configured{fallback=s.phaseB.asrModel}
 if mut{
  var req struct{Model string `json:"model"`}
  if readJSON(w,r,&req)!=nil||!selectableASR(req.Model){libraryFail(w,liberr(400,"invalid_asr_model","请选择支持的语音识别模型。"));return}
  if req.Model==tencentModel&&(s.phaseB==nil||s.phaseB.tencent==nil){libraryFail(w,liberr(400,"tencent_credentials_required","请在云服务配置中设置腾讯云密钥。"));return}
  if e:=s.dbWriteBudget();e!=nil{if isDiskPressure(e){libraryFail(w,liberr(507,"storage_pressure","Server disk is low."))}else{libraryFail(w,e)};return}
  if _,e:=s.db.Exec("INSERT INTO asr_settings(id,model) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET model=excluded.model",req.Model);e!=nil{libraryFail(w,e);return}
 }
 model,e:=s.selectedASR(fallback);if e!=nil{libraryFail(w,e);return}
 writeJSON(w,map[string]any{"model":model,"default_model":defaultASRModel,"options":asrOptions,"ai_configured":configured})
}
