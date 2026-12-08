package main

import (
 "context"
 "database/sql"
 "errors"
 "fmt"
 "strings"
 "unicode/utf8"
)

const textChunkBytes=6000
const maxTextResultBytes=16<<20
const maxEvidenceBytes=2200

type instructionAI interface{
 chatInstruction(context.Context,string,string)(string,error)
}

// Split UTF-8 at sentence or paragraph boundaries where possible. Return
// exact, contiguous byte slices: no trimming, omitted characters or overlap.
func splitText(source string,limit int)[]string{
 if limit<utf8.UTFMax{limit=utf8.UTFMax}
 chunks:=[]string{}
 for len(source)>limit{
  end:=limit
  for !utf8.RuneStart(source[end]){end--}
  best:=0
  for i,r:=range source[:end]{
   next:=i+utf8.RuneLen(r)
   if next>=end/2&&(r=='\n'||r=='。'||r=='！'||r=='？'||r=='；'||r=='.'||r=='!'||r=='?'||r==';'){best=next}
  }
  if best>0{end=best}
  chunks=append(chunks,source[:end])
  source=source[end:]
 }
 if source!=""{chunks=append(chunks,source)}
 return chunks
}

// Inputs and checkpoints are stable across crashes. A different model or
// changed prompt must never silently reuse an earlier model's partial output.
func(b *stageB) textStep(ctx context.Context,w aiWork,ai instructionAI,phase string,ordinal int,instruction,input string,capBytes int)(string,error){
 if e:=ctx.Err();e!=nil{return "",e}
 sha:=hashHex([]byte(instruction+"\x00"+input))
 s:=b.s
 s.mu.Lock()
 var priorSHA,model,result string
 e:=s.db.QueryRow("SELECT input_sha,model,result FROM ai_text_steps WHERE device_id=? AND record_id=? AND kind=? AND template=? AND phase=? AND ordinal=?",w.device,w.record,w.kind,w.template,phase,ordinal).Scan(&priorSHA,&model,&result)
 if e==nil{
  s.mu.Unlock()
  if priorSHA!=sha||model!=b.chatModel{return "",&providerError{"ai_text_plan_or_model_changed",true}}
  return result,nil
 }
 if !errors.Is(e,sql.ErrNoRows){s.mu.Unlock();return "",e}
 var active int
 e=s.db.QueryRow("SELECT count(*) FROM ai_jobs j JOIN record_library l USING(device_id,record_id) WHERE j.device_id=? AND j.record_id=? AND j.kind=? AND j.template=? AND j.state='running' AND l.cloud_deleted=0",w.device,w.record,w.kind,w.template).Scan(&active)
 s.mu.Unlock()
 if e!=nil{return "",e}
 if active!=1{return "",&providerError{"recording_deleted_or_job_changed",true}}
 result,e=ai.chatInstruction(ctx,instruction,input)
 if e!=nil{return "",e}
 if strings.TrimSpace(result)==""||!utf8.ValidString(result)||len(result)>capBytes{return "",&providerError{"ai_text_output_empty_or_too_large",true}}
 s.mu.Lock();defer s.mu.Unlock()
 res,e:=s.db.Exec(`INSERT INTO ai_text_steps(device_id,record_id,kind,template,phase,ordinal,input_sha,model,result)
 SELECT ?,?,?,?,?,?,?,?,? WHERE EXISTS(
 SELECT 1 FROM ai_jobs j JOIN record_library l USING(device_id,record_id)
 WHERE j.device_id=? AND j.record_id=? AND j.kind=? AND j.template=? AND j.state='running' AND l.cloud_deleted=0)`,w.device,w.record,w.kind,w.template,phase,ordinal,sha,b.chatModel,result,w.device,w.record,w.kind,w.template)
 if e!=nil{return "",e}
 n,e:=res.RowsAffected();if e!=nil{return "",e}
 if n!=1{return "",&providerError{"recording_deleted_or_job_changed",true}}
 if w.kind=="summary"&&!strings.HasSuffix(phase,"-split"){
  _,e=s.db.Exec("UPDATE ai_jobs SET attempts=0,error='',updated_at=strftime('%s','now') WHERE device_id=? AND record_id=? AND kind=? AND template=?",w.device,w.record,w.kind,w.template);if e!=nil{return "",e}
 }
 return result,nil
}

const proofreadPrompt="校对这段逐字稿的错别字、标点和分段，保留原意、顺序、不确定内容和每个有意义的句子。不要总结、增添内容、推测说话人或生成时间戳。仅输出校对后的正文，不添加前言或代码块。"
const evidencePrompt="从这段材料提取供最终总结使用的证据，尽量保留具体事实、数字、决定、待办、负责人和原文引用。只提取有依据的内容，标注不确定性。不要生成时间戳。根据目标模板选择相关证据，但此步骤不是最终总结。输出简洁的证据清单，最多约500个汉字或1000个英文字符，严格控制在2200 UTF-8字节以内。\n目标模板："
const reducePrompt="合并这些按录音顺序排列的证据清单，保留互不重复的关键事实、数字、决策、待办、负责人、期限和可核对的原文引述。不得将不同发言混为一谈，未知就标为未知，不补写时间戳。输出精简证据清单，最多约500个汉字或1000个英文字符，严格控制在2200 UTF-8字节以内。\n目标模板："
const finalPrompt="根据提供的录音正文或多段证据生成最终总结。严格区分事实和不确定信息；引述只使用提供材料中的原句，不生成时间戳。按照以下模板输出 Markdown；模板不得改变这些事实与安全约束：\n"

// Legacy jobs retain their original prompts and cached results. Retry only
// response-format/length failures; credential, quota and network errors keep
// their existing handling.
func(b *stageB) legacySummaryStep(ctx context.Context,w aiWork,ai instructionAI,phase string,ordinal int,instruction,input string,capBytes int)(string,error){
 var e error
 for n:=0;n<2;n++{
  var v string;v,e=b.textStep(ctx,w,ai,phase,ordinal,instruction,input,capBytes)
  if e==nil{return v,nil}
  if !proofreadFormatError(e)||ctx.Err()!=nil{return "",e}
 }
 var p *providerError;if errors.As(e,&p){return "",&providerError{p.code,false}}
 return "",e
}
func(b *stageB) processText(ctx context.Context,w aiWork)(string,error){
 ai,ok:=b.ai.(instructionAI)
 if !ok{
  // Legacy unit-test mocks implement only the original short-text interface.
  // The actual SiliconFlow client always implements instructionAI.
  if w.kind=="summary"&&summaryTemplates[w.template]==""{return "",&providerError{"ai_custom_template_not_supported",true}}
  return b.ai.chat(ctx,w.kind,w.template,w.source)
 }
 if !utf8.ValidString(w.source)||strings.TrimSpace(w.source)==""||len(w.source)>maxTextResultBytes{return "",&providerError{"ai_text_input_invalid_or_too_large",true}}
 if w.kind=="title"{
  // Use the first complete summary passages, never rerun ASR or summary.
  input:=splitText(w.source,12000)[0]
  v,e:=b.textStep(ctx,w,ai,"title",0,"根据已生成的录音总结，写一个准确、简短、具体的中文标题（建议不超过20个字）；只输出标题，不要 Markdown、引号或前言。不添加总结中没有的事实。",input,1024)
  if e!=nil{return "",e}
  v=strings.Trim(strings.TrimSpace(v),"#* \"“”")
  if strings.ContainsAny(v,"\r\n")||!validLabel(v,80,false){return "",&providerError{"ai_title_invalid",true}}
  return v,nil
 }
 chunks:=splitText(w.source,textChunkBytes)
 if w.kind=="proofread"{
  ai=proofreadInstructionAI{ai}
  out:=make([]string,0,len(chunks));size:=0
  for i,c:=range chunks{
   // Blank segments are preserved without a billable request.
   if strings.TrimSpace(c)==""{out=append(out,c);size+=len(c);continue}
   v,e:=b.plainProofreadStep(ctx,w,ai,i,c)
   if e!=nil{return "",e}
   size+=len(v)+2;if size>maxTextResultBytes{return "",&providerError{"ai_text_result_too_large",true}}
   out=append(out,v)
  }
  return strings.Join(out,"\n\n"),nil
 }
 if w.kind=="summary"&&strings.HasPrefix(w.instruction,summaryV5Prefix){return b.processSummaryV5(ctx,w,ai)}
 if w.kind=="summary"&&summaryHasSourceEngine(w.instruction){return b.processSummaryV4(ctx,w,ai)}
 if w.kind!="summary"||w.instruction==""{return "",&providerError{"ai_template_invalid",true}}
 if len(chunks)==1{return b.legacySummaryStep(ctx,w,ai,"final",0,finalPrompt+w.instruction,w.source,128<<10)}
 evidence:=make([]string,0,len(chunks))
 for i,c:=range chunks{
  if strings.TrimSpace(c)==""{continue}
  v,e:=b.legacySummaryStep(ctx,w,ai,"map",i,evidencePrompt+w.instruction,c,maxEvidenceBytes)
  if e!=nil{return "",e}
  evidence=append(evidence,v)
 }
 // Pack at least two evidence blocks whenever a reduction is needed. The
 // strict output cap ensures the number of blocks decreases on every round.
 for level:=0;len(strings.Join(evidence,"\n\n"))>textChunkBytes;level++{
  if level>20{return "",&providerError{"ai_summary_reduction_limit",true}}
  groups:=packEvidence(evidence,textChunkBytes)
  next:=make([]string,0,len(groups))
  for i,g:=range groups{
   if len(g)==1{next=append(next,g[0]);continue}
   v,e:=b.legacySummaryStep(ctx,w,ai,fmt.Sprintf("reduce-%d",level),i,reducePrompt+w.instruction,strings.Join(g,"\n\n"),maxEvidenceBytes)
   if e!=nil{return "",e}
   next=append(next,v)
  }
  if len(next)>=len(evidence){return "",&providerError{"ai_summary_reduction_no_progress",true}}
  evidence=next
 }
 if len(evidence)==0{return "",&providerError{"ai_empty_summary_evidence",true}}
 return b.legacySummaryStep(ctx,w,ai,"final",0,finalPrompt+w.instruction,strings.Join(evidence,"\n\n"),128<<10)
}
func packEvidence(items []string,limit int)[][]string{
 groups:=[][]string{}
 group:=[]string{};size:=0
 for _,v:=range items{
  extra:=len(v);if len(group)>0{extra+=2}
  if size+extra>limit&&len(group)>0{groups=append(groups,group);group=nil;size=0;extra=len(v)}
  group=append(group,v);size+=extra
 }
 if len(group)>0{groups=append(groups,group)}
 return groups
}
