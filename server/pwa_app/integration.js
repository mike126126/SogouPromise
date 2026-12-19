'use strict';
// Production integration. No server record, transcript, token or audio is written
// to IndexedDB, Web Storage, CacheStorage or a public URL.
let webProviderMode=false,providerSettings=null,syncPolicyRequest=null,syncPolicyRevision=0;
let session=null, resumeOnReconnect=false, remoteEpoch=0, remoteLoading=false, remoteFailure='', remoteDevices=[], remoteStatuses=[], remoteTemplates=[], remoteStorage=null, detailSeq=0, detailBusy=false;
const pause=ms=>new Promise(resolve=>setTimeout(resolve,ms));
const identity=r=>({device_id:r.remote.device_id,record_id:r.remote.record_id});
const query=r=>new URLSearchParams(identity(r)).toString();
const hex=(v,n)=>typeof v==='string'&&v.length===n&&/^[0-9a-f]+$/.test(v);
const cloudID=v=>v.device_id+':'+v.record_id;
const serverTemplate=id=>id==='smart'?'general':id;
const uiTemplate=id=>id==='general'?'smart':id;
const byteSize=n=>Number.isFinite(n)&&n>=0?(n/1048576).toFixed(2)+' MiB':'未知';
const timestamp=n=>n?new Date(n*1000).toLocaleString():'尚未上报';
const errorText=e=>e?.message||'操作未完成';
function requestID(){return Array.from(crypto.getRandomValues(new Uint8Array(16)),v=>v.toString(16).padStart(2,'0')).join('')}
async function apiCall(path,body,raw=false){
 if(!path.startsWith('/v1/')&&!path.startsWith('/v2/'))throw Error('非法接口');
 const method=body===undefined?'GET':'POST',headers={Accept:'application/json'};
 if(method==='POST'){headers['Content-Type']=raw?'application/octet-stream':'application/json';if(session)headers['X-CSRF-Token']=session.csrf_token}
 let res;
 try{res=await fetch(path,{method,headers,body:body===undefined?undefined:raw?body:JSON.stringify(body),credentials:'same-origin',cache:'no-store',redirect:'error',...(typeof AbortSignal.timeout==='function'?{signal:AbortSignal.timeout(path==='/v1/admin/settings/providers'?90000:30000)}:{})})}catch{throw Error('服务器暂时不可达，请检查网络后重试')}
 if(!res.ok){
  const txt=(await res.text()).slice(0,1000);let v;try{v=JSON.parse(txt)}catch{}
  const e=Error(v?.message||txt.trim()||'HTTP '+res.status);e.status=res.status;e.code=v?.code;
  if(session&&(res.status===401||res.status===403&&v?.code==='admin_required')){lockCloud();showLogin('会话已失效，请重新登录。')}
  throw e;
 }
 return res.json();
}
function lockCloud(){
 abortTabSwipe();resetImageLibrary();
 remoteEpoch++;detailSeq++;sessionRefreshed=0;remoteSearchIDs=new Set();remoteSearchQuery='';session=null;webProviderMode=false;providerSettings=null;syncPolicyRequest=null;syncPolicyRevision++;remoteDevices=[];remoteStatuses=[];remoteTemplates=[];remoteStorage=null;remoteLoading=false;remoteFailure='';detailBusy=false;
 stopPlayback();audio.removeAttribute('src');audio.load();
 records=[];resumeOnReconnect=false;state.bound=false;state.selection=null;state.seconds=0;state.mobileDetail=false;
}
function showLogin(message=''){
 app.classList.add("login-viewport");
 if(dialog.open){closingFromPop=true;dialogHistory=false;dialog.close()}
 app.innerHTML='<div class="integration-login panel section-card">'+brand()+'<h2>登录搜狗之约</h2><p>登录你的自托管服务器。录音、逐字稿和总结不会缓存到浏览器。</p><form id="loginForm"><label for="loginUser">管理员账号</label><input id="loginUser" name="username" autocomplete="username" required><label for="loginPassword">密码</label><input id="loginPassword" name="password" type="password" autocomplete="current-password" required><button class="primary" type="submit">登录</button><p role="status" id="loginStatus">'+esc(message)+'</p></form><p class="muted">'+esc(location.origin)+'</p></div>';
 document.querySelector('#loginForm').onsubmit=async e=>{
  e.preventDefault();const form=e.currentTarget,b=form.querySelector('button'),status=form.querySelector('#loginStatus');b.disabled=true;status.textContent='正在登录…';
  try{const fields=new FormData(form);const x=await apiCall('/v1/admin/login',{username:fields.get('username'),password:fields.get('password')});form.reset();session={csrf_token:x.csrf_token};await enterCloud()}
  catch(e){if(status.isConnected)status.textContent=errorText(e)}finally{b.disabled=false}
 };

}
async function enterCloud(){
 try{providerSettings=await apiCall('/v1/admin/settings/providers');webProviderMode=true}catch{webProviderMode=false;providerSettings=null}
 if(!session)return;
 state.page='library';state.selection=null;state.mobileDetail=false;history.replaceState({page:'library'},'','#library');render();
 await refreshAll();await refreshDetail(selected());
}
async function resumeSession(){
 resumeOnReconnect=false;
 try{session=await apiCall('/v1/admin/session');await enterCloud()}
 catch(e){if(!session){resumeOnReconnect=!navigator.onLine;showLogin(resumeOnReconnect?'当前离线，联网后将自动尝试恢复登录。':e.status===401?'请登录服务器。':'暂时无法连接服务器，请检查网络后重试。')}}
}
async function logoutCloud(){
 if(!session){stopPlayback();showLogin();return}
 if(records.some(r=>r.remote&&r.transcript?.draft)){toast('请先保存或放弃云端逐字稿草稿。');return}
 try{await apiCall('/v1/admin/logout',{});lockCloud();showLogin('已退出登录。')}catch(e){toast(errorText(e))}
}
async function pages(path){
 const result=[];
 for(let offset=0;offset<100000;offset+=100){
  const v=await apiCall(path+(path.includes('?')?'&':'?')+'limit=100&offset='+offset);
  if(!Array.isArray(v.items))throw Error('服务器分页响应无效');
  result.push(...v.items);if(v.items.length<100||Number.isInteger(v.total)&&result.length>=v.total)return result;
 }
 throw Error('录音过多，当前客户端分页上限为 100000 条，请缩小服务器查询范围');
}
let remoteSearchIDs=new Set(),remoteSearchQuery='',remoteSearchTimer,remoteSearchSeq=0;
function scheduleRemoteSearch(delay=250){
 clearTimeout(remoteSearchTimer);const q=state.search.trim().toLowerCase(),seq=++remoteSearchSeq,epoch=remoteEpoch;
 if(!session||!q){remoteSearchIDs=new Set();remoteSearchQuery='';return}
 remoteSearchTimer=setTimeout(async()=>{try{const found=await pages('/v1/admin/records?q='+encodeURIComponent(q));if(seq!==remoteSearchSeq||epoch!==remoteEpoch||q!==state.search.trim().toLowerCase())return;remoteSearchIDs=new Set(found.map(cloudID));remoteSearchQuery=q;
 if(tabSwipe)return;
 const list=document.querySelector('#recordList'),count=document.querySelector('#listCount');
 if(list&&count){list.innerHTML=recordList();count.textContent='共 '+filtered().length+' 条录音';if(!state.activePlayback&&!filtered().some(r=>r.id===state.selection)){state.selection=filtered()[0]?.id??null;state.seconds=0;state.detailTab='summary';const dp=document.querySelector('.detail-panel');if(dp)dp.outerHTML=detail(selected());refreshDetail(selected())}}else safeRender()}catch(e){if(seq===remoteSearchSeq)toast('搜索失败：'+errorText(e))}},delay)
}
let sessionRefreshed=0;
function remoteRecord(v,pref,previous){
 if(!hex(v.device_id,32)||!hex(v.record_id,64)||v.cloud_deleted_at)return null;
 const asset=(Array.isArray(v.assets)?v.assets:[]).filter(a=>a.verified&&['mp3','wav','m4a','aac','flac'].includes(a.format));
 const mp3=asset.find(a=>a.format==='mp3'),wav=asset.find(a=>a.format==='wav'),chosen=mp3||wav||asset[0];
 const created=typeof v.created==='string'?v.created:'',match=created.match(/^(\d{4}[-:]\d{2}[-:]\d{2})[ T](\d{2}:\d{2})/);
 const id=cloudID(v),title=String(v.display_title||v.name||'未命名录音'),base='/v1/admin/records/audio?'+new URLSearchParams({device_id:v.device_id,record_id:v.record_id}).toString();
 const same=previous?.remote?.revision===v.revision;
 return {id,remote:v,title,date:match?.[1]?.replace(/:/g,'-')||'未知日期',time:match?.[2]||'--:--',created,duration:v.duration_ms>0?v.duration_ms/1000:previous?.duration||0,size:chosen?byteSize(chosen.size):'尚未验证',format:asset.map(a=>a.format.toUpperCase()).join(' / ')||'等待同步',filename:v.original_filename||String(v.name||title)+'.'+(chosen?.format||'mp3'),device:v.source==='import'?'云端导入':recorderLabel(remoteDevices.find(d=>d.device_id===v.device_id)),fav:!!pref?.favorite,summaryTemplate:uiTemplate(pref?.template||'general'),summaryDone:previous?.summaryTemplate===uiTemplate(pref?.template||'general')?previous.summaryDone||[]:[],summaryDoneByTemplate:previous?.summaryDoneByTemplate||{},summarySubmitting:!!previous?.summarySubmitting,processing:previous?.processing,recordImages:previous?.recordImages,transcript:previous?.transcript,transcriptRevision:previous?.transcriptRevision,detailError:previous?.detailError,summaryMarkdown:previous?.summaryMarkdown,originalTitle:v.display_title?String(v.name||created):'',url:chosen?base+'&format='+chosen.format:null,audioBase:base,asset,localState:v.local_state,category:v.category||'',durationKnown:v.duration_ms>0||previous?.durationKnown||false,asrState:v.asr_state,proofState:v.proof_state,summaryDoneState:!!v.summary_done,summaryState:v.summary_state};
}
async function refreshAll(){
 if(!session||remoteLoading)return;
 if(Date.now()-sessionRefreshed>86400000){try{session=await apiCall('/v1/admin/session');sessionRefreshed=Date.now()}catch(e){if(!session)return}}
 const epoch=remoteEpoch;remoteLoading=true;remoteFailure='';
 try{
  if(webProviderMode&&!syncPolicyRequest){const revision=syncPolicyRevision;try{const current=await apiCall('/v1/admin/settings/providers');if(session&&epoch===remoteEpoch&&revision===syncPolicyRevision&&!syncPolicyRequest)providerSettings=current}catch{}}
  const [items,prefs,devices,statuses,templates,storage]=await Promise.all([pages('/v1/admin/records'),pages('/v1/admin/pwa/preferences'),apiCall('/v1/admin/devices'),apiCall('/v1/admin/devices/library-status'),apiCall('/v1/admin/summary-templates'),apiCall('/v1/admin/storage')]);
  if(epoch!==remoteEpoch||!session)return;
  const prev=new Map(records.filter(r=>r.remote).map(r=>[r.id,r])),pref=new Map(prefs.map(p=>[cloudID(p),p]));
  if(!Array.isArray(devices)||!Array.isArray(statuses.items)||!Array.isArray(templates.items))throw Error('服务器设备或模板响应无效');
  remoteDevices=devices;remoteStatuses=statuses.items;remoteTemplates=templates.items||[];remoteStorage=storage;
  const remote=items.map(v=>remoteRecord(v,pref.get(cloudID(v)),prev.get(cloudID(v)))).filter(Boolean);
  records=remote;state.bound=devices.some(d=>!d.revoked);
  if(!selected()){stopPlayback();audio.removeAttribute('src');audio.load();state.selection=null;state.seconds=0}
  remoteLoading=false;safeRender();if(state.search.trim())scheduleRemoteSearch();
 }catch(e){if(epoch===remoteEpoch&&session){remoteFailure=errorText(e);toast('同步失败：'+remoteFailure);safeRender()}}
 finally{if(epoch===remoteEpoch)remoteLoading=false}
}
function safeRender(){
 if(!session)return;
 if(state.page==='images'||dialog.open||tabSwipe||document.activeElement?.matches('#searchBox,[data-segment-edit],[data-speaker-edit]'))return;
 render(true);
}
function textSegments(text){
 // ASR supplies no speaker/time annotations; split only to bound editor fields.
 return String(text||'').split(/\n/).filter(x=>x.trim()).flatMap(x=>Array.from(x).reduce((a,c,i)=>{if(i%3500===0)a.push('');a[a.length-1]+=c;return a},[])).map(text=>({start:null,speaker:'',text}));
}
// Keep list badges current when a detail refresh follows a manual retry or template selection.
function applyProcessingBadges(record,jobs){
 const list=Array.isArray(jobs)?jobs:[];
 record.asrState=list.find(j=>j.kind==='asr'&&j.template==='')?.state||'';
 record.proofState=list.find(j=>j.kind==='proofread'&&j.template==='')?.state||'';
 const summaries=list.filter(j=>j.kind==='summary');
 record.summaryDoneState=summaries.some(j=>j.state==='done'&&String(j.result||'').trim());
 record.summaryState=['running','queued','retry'].find(status=>summaries.some(j=>j.state===status))
  ||(record.summaryDoneState?'done':summaries.some(j=>j.state==='blocked')?'blocked':'');
}
async function refreshDetail(r){
 if(!r?.remote||!session||r.transcript?.draft)return;
 const seq=++detailSeq,epoch=remoteEpoch;
 detailBusy=true;
 try{
  const result=await apiCall('/v1/admin/records/processing?'+query(r));
  let transcript=null;
  if(result.transcript_revision>0)transcript=await apiCall('/v1/admin/records/transcript?'+query(r));
  let photos=null;
  try{const linked=await apiCall('/v1/admin/images/record?'+query(r));photos=validateRecordingImages(linked,r)}catch(e){/* Legacy servers and temporarily unavailable storage do not block audio. */}
  const templateAtRequest=serverTemplate(r.summaryTemplate);
  const prefs=await apiCall('/v1/admin/pwa/preferences?'+query(r)+'&template='+encodeURIComponent(templateAtRequest));
  if(epoch!==remoteEpoch||seq!==detailSeq||!session)return;
  const current=records.find(x=>x.id===r.id);
  if(!current||current.transcript?.draft)return;
  current.recordImages=photos;
  current.processing=result;applyProcessingBadges(current,result.jobs);current.detailError='';current.summaryDoneByTemplate={...current.summaryDoneByTemplate,[templateAtRequest]:prefs.done||[]};if(serverTemplate(current.summaryTemplate)===templateAtRequest)current.summaryDone=prefs.done||[];
  current.transcriptRevision=transcript?.revision||0;
  current.transcript=transcript?{source:transcript.source,status:transcript.source==='manual'?'reviewed':'ready',segments:Array.isArray(transcript.segments)&&transcript.segments.length?transcript.segments:textSegments(transcript.text)}:null;
  if(selected()?.id===r.id)safeRender();
 }catch(e){if(epoch===remoteEpoch&&seq===detailSeq){const current=records.find(x=>x.id===r.id);if(current){current.detailError=errorText(e);safeRender()}}}
 finally{if(seq===detailSeq)detailBusy=false}
}
async function syncCloud(){await refreshAll();await refreshDetail(selected())}
function cloudDevicesPage(){
 const metric=(label,value,description='')=>'<div class="device-metric"><dt>'+esc(label)+'</dt><dd'+(description?' title="'+esc(description)+'"':'')+'>'+esc(value)+'</dd></div>';
 const cards=remoteDevices.map(d=>{
  const s=remoteStatuses.find(x=>x.device_id===d.device_id),used=s?.storage_used_percent;
  const report=s?.reported_at,cap=s?.capabilities||[],count=records.filter(r=>r.remote?.device_id===d.device_id).length;
  const storage=Number.isInteger(used)&&used>=0?used+'%'+(used>=90?' · 严重不足':used>=80?' · 空间不足':''):'未知';
  return '<section class="panel device-compact-card" aria-label="'+esc(recorderLabel(d))+'">'+
   '<div class="device-compact-head">'+recorderImage(d,'device-photo',59,120)+'<div class="device-info"><h3>'+esc(recorderLabel(d))+'</h3><span class="pill">'+(d.revoked?'已解绑':'已绑定')+'</span></div></div>'+
   '<dl class="device-metrics">'+metric('录音记录',count+' 条')+metric('已确认上传',String(d.verified_assets??0)+' 份','已确认上传不代表远端存储验证')+metric('录音笔存储',storage)+metric('文件操作',cap.length?'支持':'暂不支持')+'</dl>'+
   '<div class="device-report"><span>最后上报</span><span>'+esc(timestamp(report))+'</span></div>'+
   '<details class="device-more"><summary>设备详情</summary><div class="device-more-body"><div class="device-full-id">设备编号：<code>'+esc(d.device_id)+'</code></div><p>已确认上传音频不代表远端验证。'+(cap.length?'文件操作：'+esc(cap.join('、')):'当前设备暂不支持远程文件操作。')+'</p>'+(d.revoked?'':'<button class="secondary danger" data-act="unbind" data-device="'+esc(d.device_id)+'">解除绑定</button>')+'</div></details></section>'
 }).join('');
 return '<div class="main-inner devices-page">'+intro('设备管理','管理连接到自托管服务的录音设备。','<button class="primary" data-act="bind">'+icon('plus')+'绑定设备</button>')+'<div class="device-toolbar"><span>已绑定不代表实时在线</span><button class="secondary" data-act="sync">'+icon('refresh')+'刷新状态</button></div><div class="page-scroll device-scroll"><div class="device-grid">'+(cards||'<section class="panel device-compact-card device-empty-card"><div class="empty-state"><strong>还没有绑定设备</strong><span>使用录音笔绑定页面的二维码。</span><button class="primary" data-act="bind">绑定设备</button></div></section>')+'</div></div></div>';
}
function requireCloud(){if(!session)throw Error('请先登录自托管服务器');if(!navigator.onLine)throw Error('离线时无法操作服务器')}
function bindCloud(){
 if(!session){showLogin();return}
 const markup='<div id="bindCamera"><div class="bind-view"><video id="bindVideo" muted playsinline autoplay aria-label="二维码扫描预览"></video><div class="bind-guide" aria-hidden="true"></div></div><p class="muted bind-privacy">将录音笔上的二维码对准扫描框。必要时画面仅发送到你自己的服务器进行解码。</p></div><div id="bindFallback" hidden><label for="bindInput">配对码</label><textarea id="bindInput" autocomplete="off" placeholder="完整 E1P2 配对码"></textarea></div><div class="bind-methods"><button type="button" id="bindScan" hidden>打开相机扫码</button><button type="button" id="bindManual">手动输入配对码</button><button type="button" id="bindChoose">选择本地照片</button><input type="file" id="bindPhoto" accept="image/png,image/jpeg" hidden></div><p id="bindStatus" role="status" aria-live="polite"></p>';
 let stream=null,timer=null,epoch=0,busy=false,mode='camera',form,video,status,submit,photo,detector=null;
 const active=()=>form?.isConnected&&dialog.open;
 const stop=()=>{epoch++;clearTimeout(timer);timer=null;if(stream)stream.getTracks().forEach(t=>t.stop());stream=null;if(video)video.srcObject=null};
 const message=t=>{if(active())status.textContent=t};
 const confirm=async descriptor=>{
  if(descriptor.version!==2||descriptor.lan_origin!=='')throw Error('需要新版 E1P2 配对信息');
  const reply=await apiCall('/v2/admin/pair/approve',descriptor);if(reply.state!=='approved')throw Error('服务器未确认授权');
  if(!active())return false;
  message('授权已通过，等待录音笔主动注册…');
  for(let i=0;i<30&&active();i++){const ds=await apiCall('/v1/admin/devices');if(!active())return false;if(ds.some(x=>x.device_id===descriptor.device_id&&!x.revoked)){await refreshAll();if(active()){toast('录音笔已完成绑定');return true}return false}await pause(1000)}
  message('授权已通过，设备尚未完成注册。请检查录音笔网络，稍后刷新状态。');return false
 };
 const execute=async load=>{
  if(busy||!active())return false;busy=true;stop();submit.disabled=true;
  for(const b of form.querySelectorAll('.bind-methods button'))b.disabled=true;
  try{requireCloud();const descriptor=await load();if(!active())return false;return await confirm(descriptor)}
  catch(e){message(errorText(e));return false}
  finally{busy=false;if(active()){submit.disabled=false;for(const b of form.querySelectorAll('.bind-methods button'))b.disabled=false;form.querySelector('#bindScan').hidden=false}}
 };
 openDialog('绑定录音设备','在 E1 上设置当前 HTTPS 服务器地址，打开绑定二维码。',markup,'绑定',async()=>{
  if(mode!=='manual')return false;
  const code=form.querySelector('#bindInput').value.trim();if(!code){message('请输入完整 E1P2 配对码');return false}
  return execute(()=>apiCall('/v1/admin/pair/text',{text:code}))
 });
 form=dialog.querySelector('form');video=form.querySelector('#bindVideo');status=form.querySelector('#bindStatus');submit=form.querySelector('[type=submit]');photo=form.querySelector('#bindPhoto');
 const camera=form.querySelector('#bindCamera'),fallback=form.querySelector('#bindFallback'),scan=form.querySelector('#bindScan');
 const setMode=name=>{stop();mode=name;camera.hidden=name!=='camera';fallback.hidden=name!=='manual';submit.hidden=name!=='manual';scan.hidden=name==='camera';form.querySelector('#bindManual').hidden=name==='manual';message('')};
 let canvas=document.createElement('canvas');
 async function frame(id){
  if(!active()||epoch!==id||!stream||busy)return;
  try{
   if(video.readyState>=2&&video.videoWidth&&video.videoHeight){
    let descriptor;
    if(detector){
     let codes=[];try{codes=await detector.detect(video)}catch{detector=null}
     if(!active()||id!==epoch)return;
     const code=codes.find(c=>typeof c.rawValue==='string'&&c.rawValue.startsWith('E1P2'))?.rawValue;
     if(code)descriptor=await apiCall('/v1/admin/pair/text',{text:code});
    }
    if(!detector){
     const scale=Math.min(1,960/Math.max(video.videoWidth,video.videoHeight));canvas.width=Math.max(1,Math.round(video.videoWidth*scale));canvas.height=Math.max(1,Math.round(video.videoHeight*scale));canvas.getContext('2d').drawImage(video,0,0,canvas.width,canvas.height);
     const blob=await new Promise(resolve=>canvas.toBlob(resolve,'image/jpeg',0.83));if(!active()||id!==epoch)return;
     if(blob&&blob.size<=2*1048576)descriptor=await apiCall('/v1/admin/pair/decode',blob,true);
    }
    if(!active()||id!==epoch)return;
    if(descriptor){if(await execute(()=>Promise.resolve(descriptor))&&active())dialog.close();return}
   }
  }catch(e){
   if(!active()||epoch!==id)return;
   if(e.status!==422&&e.status!==400){stop();scan.hidden=false;message(errorText(e));return}
  }
  if(active()&&epoch===id)timer=setTimeout(()=>frame(id),detector?400:1400);
 }
 async function startCamera(){
  if(busy||!active())return;setMode('camera');const id=epoch;message('正在打开相机…');
  try{
   if(!navigator.mediaDevices?.getUserMedia)throw Error('当前浏览器不支持相机，请手动输入或选择照片');
   const s=await navigator.mediaDevices.getUserMedia({video:{facingMode:{ideal:'environment'}},audio:false});
   if(!active()||epoch!==id){s.getTracks().forEach(t=>t.stop());return}
   stream=s;video.srcObject=s;await video.play();
   if(!active()||epoch!==id)return;
   try{detector='BarcodeDetector' in window?new BarcodeDetector({formats:['qr_code']}):null}catch{detector=null}
   message('请将二维码放入扫描框');frame(id)
  }catch(e){if(active()&&epoch===id){stop();scan.hidden=false;message(e.name==='NotAllowedError'?'相机权限未开启，可手动输入配对码或选择本地照片。':'相机暂不可用，可手动输入配对码或选择本地照片。')}}
 }
 scan.onclick=startCamera;
 form.querySelector('#bindManual').onclick=()=>{setMode('manual');form.querySelector('#bindInput').focus()};
 form.querySelector('#bindChoose').onclick=()=>{setMode('photo');photo.click()};
 photo.onchange=async()=>{const file=photo.files[0];photo.value='';if(!file)return;if(file.size>2*1048576){message('请选择不超过 2 MiB 的清晰二维码照片');return}if(await execute(()=>apiCall('/v1/admin/pair/decode',file,true))&&active())dialog.close()};
 const hidden=()=>{if(document.hidden){stop();if(active()&&mode==='camera'){scan.hidden=false;message('扫描已暂停，请重新打开相机')}}};
 const close=()=>{stop();document.removeEventListener('visibilitychange',hidden)};
 dialog.addEventListener('close',close,{once:true});document.addEventListener('visibilitychange',hidden);
 startCamera();
}
function unbindCloud(id){
 if(!hex(id,32))return;
 openDialog('解除设备绑定？','撤销设备同步凭据，不删除已上传录音。','','解除绑定',async()=>{requireCloud();await apiCall('/v1/admin/devices/revoke',{device_id:id});await refreshAll();toast('设备已解除绑定')})
}
async function recordAction(r,action,extra={}){
 requireCloud();
 const body={...identity(r),request_id:requestID(),action,expected_revision:r.remote.revision,...extra};
 try{const result=await apiCall('/v1/admin/records/action',body);await refreshAll();return result}
 catch(e){if(e.status===409)await refreshAll();throw e}
}
function supports(r,action){
 if(action==='delete_cloud'||action==='set_category')return true;
 if(r.remote.source==='import')return action==='rename';
 const s=remoteStatuses.find(x=>x.device_id===r.remote.device_id);
 return !!s?.capabilities?.includes(action)&&(action!=='delete_local'||r.remote.local_delete_allowed)
}
function cloudRename(r){
 if(!supports(r,'rename')){toast('当前设备暂不支持远程重命名。');return}
 openDialog('重命名录音','更改名称并等待录音笔执行回执。','<label for="nameInput">录音名称</label><input id="nameInput" required maxlength="80" value="'+esc(r.title)+'">','保存',async d=>{const v=d.querySelector('input').value.trim();if(!v)return false;const result=await recordAction(r,'rename',{name:v});toast(result.state==='pending'?'指令已提交，等待设备执行':'服务器已确认操作');state.menu=false;render(true)})
}
function cloudCategory(r){
 openDialog('录音分类','分类仅保存在服务器，不修改原厂录音。','<label>分类名称</label><input maxlength="40" value="'+esc(r.category)+'">','保存',async d=>{await recordAction(r,'set_category',{category:d.querySelector('input').value.trim()});state.menu=false;render(true);toast('分类已保存')})
}
function cloudDelete(r){
 const actions=r.remote.source==='import'?[['delete_cloud','删除云端录音（不可撤销）']]:[['delete_cloud','仅删除云端（不可撤销，本机保留）'],['delete_local','仅删除录音笔本地'],['delete_both','同时删除云端及录音笔']];
 openDialog('删除录音？','云端删除会同时删除相应转写和总结；仅显示当前支持的操作。','<div class="template-options">'+actions.map(([a,n],i)=>'<label class="template-option"><input type="radio" name="delete-scope" value="'+a+'" '+(i===0?'checked':'')+' '+(supports(r,a)?'':'disabled')+'><span>'+n+(supports(r,a)?'':' · 暂不可用')+'</span></label>').join('')+'</div>','确认删除',async d=>{const action=d.querySelector('input:checked').value;const result=await recordAction(r,action);state.menu=false;render(true);toast(result.state==='pending'?'等待设备确认':'云端记录已标记删除，远端清理按服务器状态执行')})
}
function cloudRestore(r){
 if(!supports(r,'restore_local')){toast('当前设备暂不支持恢复，暂不可用。');return}
 openDialog('恢复至录音笔','通过服务器恢复录音，等待录音笔实际确认。','','恢复',async()=>{const result=await recordAction(r,'restore_local');toast(result.state==='pending'?'等待设备恢复确认':'服务器已确认操作')})
}
async function savePreference(r,body){requireCloud();return apiCall('/v1/admin/pwa/preferences',{...identity(r),...body})}
async function favoriteCloud(r){
 try{const value=!r.fav;await savePreference(r,{action:'favorite',favorite:value});r.fav=value;safeRender();toast(value?'已加入收藏':'已取消收藏')}catch(e){toast(errorText(e))}
}
function cloudDownload(r){
 if(!r.asset.length){toast('音频尚未验证，不能下载');return}
 const start=format=>{const a=document.createElement('a');a.href=r.audioBase+'&format='+format+'&download=1';a.download=r.title+'.'+format;a.click();toast('已发起下载')};
 if(r.asset.length===1){start(r.asset[0].format);return}
 openDialog('下载原音','选择已经验证的音频文件。','<div class="template-options">'+r.asset.map((a,i)=>'<label class="template-option"><input type="radio" name="download-format" value="'+a.format+'" '+(a.format==='wav'?'checked':'')+'><span>'+a.format.toUpperCase()+' · '+byteSize(a.size)+'</span></label>').join('')+'</div>','下载',d=>{start(d.querySelector('input:checked')?.value||r.asset[0].format)})
}
function cloudJob(r,kind,template=''){return r.processing?.jobs?.find(j=>j.kind===kind&&j.template===template)}
function jobLabel(j){return j?({queued:'排队中',running:'处理中',retry:'等待重试',blocked:'处理受阻',done:'已完成',no_speech:'未识别到说话内容'}[j.state]||j.state)+(j.error?' · '+({ai_mp3_invalid_or_no_safe_split_boundary:'音频分段失败，建议改用腾讯云录音文件识别',ai_empty_transcript:'未识别到说话内容',tencent_credentials_required:'请配置腾讯云密钥',tencent_recognition_failed:'腾讯云识别失败，请检查录音及服务配置',tencent_cloud_audio_unavailable:'云存储音频尚未就绪或签名下载检测失败，请检查云存储连接及同步状态',ai_proofread_alignment_invalid:'校对结果无法与时间戳对齐，请重试校对',ai_proofread_output_invalid:'AI 返回格式异常，已保留有效校对结果',ai_network_error:'AI 网络请求超时或失败',ai_rate_limited:'AI 请求频率受限',ai_incomplete_response_check_model_context:'AI 返回不完整，已保留有效处理结果',ai_text_output_empty_or_too_large:'AI 返回为空或超出长度限制，重试可继续已有断点',ai_summary_output_invalid:j.state==='blocked'?'总结格式校验失败，已保留有效断点，可重试':'AI 返回格式异常，已保留有效断点，等待自动恢复',ai_summary_recovery_retry:j.state==='blocked'?'多次自动恢复仍失败，已保留有效断点，请检查模型或重试':'正在自动恢复未完成部分，已保留有效断点',ai_summary_checkpoint_invalid:'总结断点校验失败，请重新生成该模板',ai_input_rejected_check_model_or_audio_limits:'AI 模型拒绝输入，请检查模型或长度限制',ai_insufficient_balance:'AI 服务余额不足',ai_key_or_permission_invalid:'AI 密钥或权限无效',ai_text_plan_or_model_changed:'校对断点与模型不匹配'}[j.error]||j.error):''):'尚未创建任务'}
function proofreadProgressLabel(j){
 const p=j?.progress;
 if(!p||!Number.isInteger(p.completed)||!Number.isInteger(p.total)||p.total<=0||p.completed<0||p.completed>p.total)return '';
 const unit=p.unit==='segments'?'段':'批';
 // While all batches are durable but publication is still pending, say so
 // rather than claiming that a final reviewed transcript is available.
 const pct=p.completed===p.total?100:Math.min(99.9,Math.round(p.completed*1000/p.total)/10);
 return pct.toFixed(1)+'%（'+p.completed+'/'+p.total+' '+unit+'）'+(p.completed===p.total&&j.state!=='done'?' · 正在等待保存完整校对稿':'');
}
function proofreadStatus(j){
 if(!j)return '待校对';
 if(j.state==='done')return 'AI 校对已完成';
 return ({queued:'等待 AI 校对',running:'AI 校对中',retry:'等待自动重试',blocked:'AI 校对受阻'}[j.state]||'待校对');
}
function aiProgressMarkup(j,stage,label){
 if(!j||['done','no_speech'].includes(j.state))return '';
 const p=j.progress,known=p&&Number.isInteger(p.completed)&&Number.isInteger(p.total)&&p.total>0&&p.completed>=0&&p.completed<=p.total;
 const active=['queued','running','retry'].includes(j.state);
 if(!known&&!active)return '';
 const detail=known?((p.completed===p.total&&j.state!=='done')?' · 正在保存结果':''):' · 服务未提供精确百分比';
 const pct=known?(p.completed*100/p.total).toFixed(1)+'%':'';
 const units=stage==='proofread'?(proofreadProgressLabel(j)||detail):known?pct+'（'+p.completed+'/'+p.total+(p.unit==='summary_segments'?' 项处理单元':' 段')+'）'+detail:detail;
 return '<div class="proofread-progress" role="status"><span>'+esc(label+(units?' '+units:''))+'</span><progress aria-label="'+esc(label)+'" '+(known?'max="'+p.total+'" value="'+p.completed+'"':'')+'></progress>'+(j.error?'<small>'+esc(jobLabel(j))+'</small>':'')+'</div>';
}
function proofreadProgressMarkup(j){return aiProgressMarkup(j,'proofread',proofreadStatus(j))}
function asrProgressMarkup(r){
 const j=cloudJob(r,'asr');if(!j)return '';
 const segments=r.processing?.segments||[];
 const matching=segments.filter(s=>s.model===j.model);
 return aiProgressMarkup({...j,progress:matching.length?{completed:matching.filter(s=>s.done).length,total:matching.length,unit:'segments'}:null},'asr','语音转文字');
}
function summaryProgressMarkup(j){return aiProgressMarkup(j,'summary','智能总结')}
async function retryJob(r,kind,template=''){
 try{requireCloud();await apiCall('/v1/admin/records/processing',{...identity(r),action:'retry',kind,template});await refreshDetail(r);toast('已请求重试')}catch(e){toast(errorText(e))}
}
async function startCloudTranscript(r){
 await refreshDetail(r);const v=records.find(x=>x.id===r.id)||r,j=cloudJob(v,'asr');
 if(j&&['retry','blocked'].includes(j.state))return retryJob(v,'asr');
 toast(!v.processing?.ai_configured?'尚未配置硅基流动':jobLabel(j)+'；MP3 远端验证后自动开始转写')
}
async function saveCloudReview(r){
 const draft=r.transcript?.draft;if(!draft)return;
 const segments=draft.map(x=>({start:Number.isFinite(x.start)?x.start:null,speaker:String(x.speaker||'').trim(),text:x.text.trim()})).filter(x=>x.text);const text=segments.map(x=>x.text).join('\n');if(!text){toast('请至少保留一段文字');return}
 try{requireCloud();const result=await apiCall('/v1/admin/records/transcript',{...identity(r),expected_revision:r.transcriptRevision,text,segments});r.transcriptRevision=result.revision;r.transcript={source:result.source,status:'reviewed',segments:result.segments?.length?result.segments:textSegments(result.text)};await refreshDetail(r);render(true);toast('校对已保存至服务器')}
 catch(e){toast('未保存：'+errorText(e)+'；草稿仍在当前页面，可复制后重新加载。')}
}
function cloudTemplateList(){
 const base=summaryTemplates.map(x=>({...x,serverID:serverTemplate(x.id)}));
 const known=new Set(base.map(x=>x.serverID));
 return [...base,...remoteTemplates.filter(x=>!known.has(x.id)).map(x=>({id:uiTemplate(x.id),serverID:x.id,name:x.name,group:x.id==='meeting'?'工作与沟通':x.id==='study'?'学习与生活':'自定义模板',desc:x.id==='meeting'?'梳理议题、决策、分歧与后续任务':x.id==='study'?'整理概念、推理、案例和复习计划':x.instruction,revision:x.revision,builtin:x.builtin}))];
}
function cloudTemplateFor(r){const known=cloudTemplateList().find(t=>t.id===r.summaryTemplate);if(known)return known;const j=cloudJob(r,'summary',serverTemplate(r.summaryTemplate));return j?{id:r.summaryTemplate,serverID:j.template,name:j.template_name||'已删除模板'}:cloudTemplateList()[0]}
const templateIconNames={smart:'sparkles',visual:'layout',interview:'people',client:'handshake',mentor:'guide',training:'lightbulb',class:'board',child:'heart',elder:'history',medical:'medical',meeting:'meeting',study:'book'};
function templateStatus(r,t,current){
 const job=cloudJob(r,'summary',t.serverID);
 const label=job?.state==='done'&&job.result?'已整理':job&&['queued','running','retry'].includes(job.state)?'整理中':job?.state==='blocked'?'整理受阻':'';
 return label?'<span class="template-status '+(label==='已整理'?'organized':'')+'">'+label+'</span>':'';
}
function cloudPicker(r){
 const templates=cloudTemplateList(),current=cloudTemplateFor(r);
 const body='<div class="template-groups summary-template-grid">'+[...new Set(templates.map(t=>t.group))].map(g=>'<section class="template-group"><h3>'+esc(g)+'</h3><div class="template-options">'+templates.filter(t=>t.group===g).map(t=>'<label class="template-option"><input type="radio" name="summary-template" value="'+esc(t.id)+'" '+(t.id===current.id?'checked':'')+'><span class="template-card-icon">'+icon(templateIconNames[t.id]||'file')+(t.id===current.id?'<span class="template-current">正在用</span>':'')+'</span><span class="template-label"><span class="template-name"><strong>'+esc(t.name)+'</strong>'+templateStatus(r,t,current)+'</span><small>'+esc(t.desc)+'</small></span></label>').join('')+'</div></section>').join('')+'</div>';
 openDialog('切换总结模板','已整理的总结会保留，切换回来即可直接查看。',body,'切换模板',async d=>{
  const id=d.querySelector('input:checked')?.value,t=templates.find(x=>x.id===id);
  if(!t)return false;
  if(id===current.id)return true;
  await savePreference(r,{action:'template',template:t.serverID});
  const v=records.find(x=>x.id===r.id)||r;
  v.summaryTemplate=id;v.summaryDone=v.summaryDoneByTemplate?.[t.serverID]||[];state.detailTab='summary';
  const j=cloudJob(v,'summary',t.serverID);
  // Render completed results immediately from the already loaded server data.
  render(true);
  if(!j&&(v.transcriptRevision||v.processing?.transcript_revision||0)>1&&v.processing?.ai_configured){
   try{await apiCall('/v1/admin/records/processing',{...identity(v),action:'summary',kind:'',template:t.serverID})}catch(e){toast(errorText(e))}
  }
  // Updating the selected template doesn't change any other job or task.
  refreshDetail(v);toast(j?.state==='done'?'已切换到已整理的总结':'模板已切换');
 })
}
async function generateCloud(r,regenerate=false){
 if(r.summarySubmitting)return;
 r.summarySubmitting=true;
 toast('正在提交总结任务…');
 render(true);
 try{
  requireCloud();const t=cloudTemplateFor(r),j=cloudJob(r,'summary',t.serverID);
  if(regenerate){await apiCall('/v1/admin/records/summary',{...identity(r),template:t.serverID,expected_generation:j?.generation||0})}
  else{await apiCall('/v1/admin/records/processing',{...identity(r),action:'summary',kind:'',template:t.serverID})}
  await refreshDetail(r);toast('已提交总结任务');
 }catch(e){toast(errorText(e))}finally{r.summarySubmitting=false;const current=records.find(x=>x.id===r.id);if(current)current.summarySubmitting=false;render(true)}
}
function mdInline(v){return esc(v).replace(/\*\*([^*]+)\*\*/g,'<strong>$1</strong>').replace(/`([^`]+)`/g,'<code>$1</code>').replace(/\*([^*]+)\*/g,'<em>$1</em>').replace(/(?<!_)_([^_]+)_(?!_)/g,'<em>$1</em>')}
function safeMarkdown(raw,seekDuration=null){
 const inline=(v,allow=false)=>{const m=allow&&Number.isFinite(seekDuration)&&String(v).match(/^\[音频 (\d{2,3}):(\d{2}):(\d{2})\]\s*/);if(!m)return mdInline(v);const sec=Number(m[1])*3600+Number(m[2])*60+Number(m[3]);if(Number(m[2])>=60||Number(m[3])>=60||sec>seekDuration)return mdInline(v);return '<button class="summary-time" data-act="seek-summary" data-seconds="'+sec+'" title="播放此处音频">'+esc(m[1]+':'+m[2]+':'+m[3])+'</button> '+mdInline(String(v).slice(m[0].length))};
 const lines=String(raw||'').replace(/\r\n/g,'\n').split('\n'),out=[],stack=[];
 const close=()=>{while(stack.length){const x=stack.pop();out.push('</li></'+x.tag+'>')}};
 const cells=line=>line.trim().replace(/^\||\|$/g,'').split('|').map(v=>v.trim());
 const isDivider=line=>line&&line.includes('|')&&cells(line).every(v=>/^:?-{3,}:?$/.test(v));
 for(let i=0;i<lines.length;i++){const line=lines[i],h=line.match(/^\s*(#{1,6})\s+(.+)$/),item=line.match(/^(\s*)(?:([-*+])|(\d+[.)、]))\s+(.+)$/);
  if(item){
   const indent=item[1].replace(/\t/g,'    ').length,tag=item[2]?'ul':'ol',task=item[4].match(/^\[([ xX])\]\s*(.*)$/);
   while(stack.length&&indent<stack.at(-1).indent){out.push('</li></'+stack.pop().tag+'>')}
   if(stack.length&&indent===stack.at(-1).indent&&tag!==stack.at(-1).tag){out.push('</li></'+stack.pop().tag+'>')}
   if(!stack.length||indent>stack.at(-1).indent){out.push('<'+tag+'><li>');stack.push({tag,indent})}else out.push('</li><li>');
   out.push(task?(task[1]===' '?'☐ ':'☑ ')+mdInline(task[2]):mdInline(item[4]));continue;
  }
  close();
  if(line.includes('|')&&isDivider(lines[i+1])){const head=cells(line);i++;out.push('<table><thead><tr>'+head.map(v=>'<th>'+mdInline(v)+'</th>').join('')+'</tr></thead><tbody>');while(i+1<lines.length&&lines[i+1].includes('|')&&lines[i+1].trim()){const row=cells(lines[++i]);out.push('<tr>'+head.map((_,n)=>'<td>'+mdInline(row[n]||'')+'</td>').join('')+'</tr>')}out.push('</tbody></table>');continue}
  if(h){const level=Math.min(h[1].length+2,6);out.push('<h'+level+'>'+inline(h[2],true)+'</h'+level+'>')}
  else if(/^\s*>/.test(line))out.push('<blockquote>'+inline(line.replace(/^\s*>\s*/,''),true)+'</blockquote>');
  else if(line.trim())out.push('<p>'+mdInline(line)+'</p>');
 }
 close();return out.join('')
}
function summaryTasks(raw,engine){const tasks=splitSummary(raw,engine).todos.split(/\n/).filter(x=>/^\s*(?:[-*]|\d+[.)、])\s+/.test(x)).slice(0,100),seen=new Set();return tasks.map((raw,index)=>({raw,index,text:raw.replace(/^\s*(?:[-*]|\d+[.)、])\s+(?:\[[ xX]\]\s*)?/,'').trim()})).filter(t=>{const key=t.text.replace(/\*\*/g,'').replace(/\s+/g,' ').toLowerCase();if(!key||seen.has(key))return false;seen.add(key);return true})}
function cloudSummary(r){
 const t=cloudTemplateFor(r),j=cloudJob(r,'summary',t.serverID),p=r.processing;
 const ready=(r.transcriptRevision||p?.transcript_revision||0)>1;
 const asr=cloudJob(r,'asr'),proof=cloudJob(r,'proofread');
 const waiting=asr?.state==='no_speech'?'未识别到说话内容，无需生成总结':asr?.state==='blocked'?'语音转写受阻，请前往逐字稿检查':proof?.state==='blocked'?'逐字稿校对受阻，请前往逐字稿检查':asr?.state==='done'?'正在等待逐字稿自动校对，完成后自动生成总结':'正在等待语音转写，完成后将自动校对并生成总结';
 if(!j||j.state!=='done'){
  return '<section class="summary-panel" id="summary-panel" role="tabpanel" aria-label="智能总结"><div class="summary-empty"><span class="summary-empty-symbol">'+icon('library')+'</span><h3>'+esc(t.name)+'</h3><p>'+esc(r.detailError||(!p?'正在读取处理状态…':!p.ai_configured?'服务器尚未配置 AI':p.ai_paused_reason?'AI 已暂停：'+p.ai_paused_reason:!j&&!ready?waiting:jobLabel(j)))+'</p>'+(j?summaryProgressMarkup(j):!ready&&asr?.state==='done'?proofreadProgressMarkup(proof):!ready?asrProgressMarkup(r):'')+'<button class="primary" data-act="cloud-summary-generate" '+(r.summarySubmitting||j&&!['retry','blocked'].includes(j.state)||!p?.ai_configured||!ready?'disabled':'')+'>'+(r.summarySubmitting?'正在提交…':j?'重试总结':'生成总结')+'</button><button class="secondary" data-act="summary-transcript">前往逐字稿</button><button class="text-button" data-act="choose-template">选择模板 · '+esc(t.name)+'</button></div></section>'
 }
 // Treat provider text as untrusted. Parse only explicit known headings and
 // list items; otherwise retain the entire result as plain escaped text.
 const sections=splitSummary(j.result,j.summary_engine),names=[['overview','智能总结'],['chapters','章节概要'],['quotes','金句精选'],['todos','待办事项']];
 const tasks=summaryTasks(j.result,j.summary_engine);
 return '<section class="summary-panel" id="summary-panel" role="tabpanel" aria-label="智能总结"><div class="summary-head"><div><div class="summary-kicker"><span class="summary-dot"></span>AI 总结'+(j.stale?' · 已保留原总结，可重新生成':'')+'</div><h3>'+esc(t.name)+'</h3><button class="summary-template-link" data-act="choose-template">当前模板 · '+esc(t.name)+'</button></div><div class="summary-controls"><div class="summary-format" role="group" aria-label="总结格式"><button data-act="summary-mode" data-mode="visual" aria-pressed="'+!r.summaryMarkdown+'">可视化</button><button data-act="summary-mode" data-mode="markdown" aria-pressed="'+!!r.summaryMarkdown+'">Markdown</button></div><div class="summary-control-actions"><button class="secondary" data-act="summary-copy">'+icon('copy')+'复制总结</button><button class="secondary" data-act="cloud-summary-regenerate">重新生成</button></div></div></div>'+(r.summaryMarkdown?'<pre class="summary-raw">'+esc(j.result)+'</pre>':'<div class="summary-index">'+names.map(([k,n],i)=>'<button data-act="jump-summary" data-section="'+k+'"><span>0'+(i+1)+'</span>'+n+'</button>').join('')+'</div>'+names.map(([k,n],i)=>'<section class="summary-section" id="summary-'+k+'"><div class="summary-section-title"><span>0'+(i+1)+'</span><h4>'+n+'</h4></div><div class="summary-overview integration-pre">'+(k==='todos'?safeMarkdown(sections[k].split('\n').filter(x=>!/^\s*(?:[-*]|\d+[.)、])\s+/.test(x)).join('\n')):(k==='chapters'&&sections[k]?recordingChapterMarkup(r,sections[k]):safeMarkdown(sections[k]||'模型未提供可单独识别的内容。',[2,3,4,5].includes(j.summary_engine)&&['chapters','quotes'].includes(k)?r.duration:null)))+'</div>'+(k==='todos'?tasks.map((task)=>'<button class="todo-item" data-act="cloud-todo" data-index="'+task.index+'" data-task-state="unknown" role="checkbox" aria-checked="false"><span class="todo-box"></span><span><strong>'+mdInline(task.text)+'</strong></span></button>').join(''):'')+'</section>').join(''))+'<p class="summary-end">'+([2,3,4,5].includes(j.summary_engine)?'AI 生成内容需结合原音核对；如有时间标记，来自逐字稿。':'AI 生成内容需结合原音核对；没有可靠语句时间戳。')+'</p></section>'
}
function splitSummary(raw,engine){
 const out={overview:'',chapters:'',quotes:'',todos:''};let key='overview';
 for(const line of String(raw||'').split('\n')){
  const label=line.replace(/^\s*#{1,6}\s*/,'').replace(/^\s*\d+[.、]\s*/,'').replace(/\*\*/g,'').replace(/[:：]\s*$/,'').trim();
  const match={'智能总结':'overview','章节概要':'chapters','金句精选':'quotes','原文金句':'quotes','待办事项':'todos'}[label];
  if(match&&(engine===5?/^#\s+/.test(line):/^\s*(?:#|\*\*|\d+[.、])/.test(line))){key=match;continue}
  out[key]+=line+'\n'
 }
 for(const k of Object.keys(out))out[k]=out[k].trim();return out;
}
async function taskKey(j,task,index){
 const b=await crypto.subtle.digest('SHA-256',new TextEncoder().encode(j.generation+'\0'+index+'\0'+task));return Array.from(new Uint8Array(b),x=>x.toString(16).padStart(2,'0')).join('')
}
async function paintTasks(r){
 if(!r?.remote||state.detailTab!=='summary')return;
 const j=cloudJob(r,'summary',cloudTemplateFor(r).serverID);if(!j||j.state!=='done')return;
 const tasks=splitSummary(j.result,j.summary_engine).todos.split(/\n/).filter(x=>/^\s*(?:[-*]|\d+[.)、])\s+/.test(x)).slice(0,100);
 const buttons=[...document.querySelectorAll('[data-act=cloud-todo]')];
 for(const b of buttons){const i=Number(b.dataset.index);if(!tasks[i])continue;const key=await taskKey(j,tasks[i],i);if(!b.isConnected||selected()?.id!==r.id)continue;const done=r.summaryDone.includes(key);b.dataset.key=key;b.dataset.taskState='ready';b.setAttribute('aria-checked',String(done));b.classList.toggle('checked',done);b.querySelector('.todo-box').innerHTML=done?icon('check','tiny'):''}
}
async function cloudTodo(r,btn){
 if(btn.dataset.taskState!=='ready')return;
 const j=cloudJob(r,'summary',cloudTemplateFor(r).serverID),key=btn.dataset.key,done=!r.summaryDone.includes(key);
 try{await savePreference(r,{action:'todo',template:j.template,generation:j.generation,key,done});r.summaryDone=done?[...new Set([...r.summaryDone,key])]:r.summaryDone.filter(x=>x!==key);r.summaryDoneByTemplate={...r.summaryDoneByTemplate,[j.template]:r.summaryDone};await paintTasks(r)}catch(e){toast(errorText(e))}
}
async function copyCloudSummary(r){
 const j=cloudJob(r,'summary',cloudTemplateFor(r).serverID);if(!j||j.state!=='done')return;
 if(r.summaryMarkdown){try{await navigator.clipboard.writeText(j.result);toast('已复制 Markdown 原文');return}catch{openDialog('复制总结','手动复制 Markdown 原文。','<textarea readonly>'+esc(j.result)+'</textarea>','关闭',()=>true);return}}
 const sections=splitSummary(j.result,j.summary_engine),names=[['overview','智能总结'],['chapters','章节概要'],['quotes','金句精选'],['todos','待办事项']];
 const tasks=summaryTasks(j.result,j.summary_engine),done=new Set(r.summaryDone||[]);
 const statuses=await Promise.all(tasks.map(async t=>done.has(await taskKey(j,t.raw,t.index))));
 const html=names.map(([k,n])=>'<h2>'+n+'</h2>'+safeMarkdown(k==='todos'?sections[k].split('\n').filter(x=>!/^\s*(?:[-*]|\d+[.)、])\s+/.test(x)).join('\n'):sections[k])+(k==='todos'?'<ul>'+tasks.map((t,i)=>'<li>'+(statuses[i]?'☑ ':'☐ ')+mdInline(t.text)+'</li>').join('')+'</ul>':'')).join('');
 const plain=names.map(([k,n])=>n+'\n'+(k==='todos'?tasks.map((t,i)=>(statuses[i]?'☑ ':'☐ ')+t.text).join('\n'):sections[k])).join('\n\n');
 try{if(window.ClipboardItem&&navigator.clipboard.write){await navigator.clipboard.write([new ClipboardItem({'text/html':new Blob([html],{type:'text/html'}),'text/plain':new Blob([plain],{type:'text/plain'})})]);toast('已复制富文本总结');return}}catch{}
 try{await navigator.clipboard.writeText(plain);toast('当前环境不支持富文本，已复制纯文本')}catch{openDialog('复制总结','当前环境不能自动复制，可选取下方文档手动复制。','<div class="summary-overview" style="user-select:text">'+html+'</div>','关闭',()=>true)}
}
function manageTemplates(){
 if(!session){showLogin();return}
 const custom=remoteTemplates.filter(x=>!x.builtin);
 openDialog('自定义总结模板','保存至服务器，修改或删除模板不会改变已经生成的总结。','<label>选择模板</label><select id="customSelect"><option value="">新建模板</option>'+custom.map(x=>'<option value="'+esc(x.id)+'">'+esc(x.name)+'</option>').join('')+'</select><label>名称</label><input id="customName" required maxlength="40"><label>总结要求</label><textarea id="customInstruction" required maxlength="1200"></textarea><label><input type="checkbox" id="customDelete"> 删除选中模板（不可撤销）</label>','保存',async d=>{
  const old=custom.find(x=>x.id===d.querySelector('#customSelect').value),del=d.querySelector('#customDelete').checked;
  if(del&&!old)throw Error('请选择要删除的模板');
  const body=del?{action:'delete',id:old.id,expected_revision:old.revision}: {action:old?'update':'create',...(old?{id:old.id,expected_revision:old.revision}:{}),name:d.querySelector('#customName').value,instruction:d.querySelector('#customInstruction').value};
  await apiCall('/v1/admin/summary-templates',body);remoteTemplates=(await apiCall('/v1/admin/summary-templates')).items||[];render(true);toast(del?'模板已删除':'模板已保存')
 });
 dialog.querySelector('#customSelect').onchange=e=>{const x=custom.find(x=>x.id===e.target.value);dialog.querySelector('#customName').value=x?.name||'';dialog.querySelector('#customInstruction').value=x?.instruction||'';dialog.querySelector('#customDelete').checked=false}
}
async function openProviderSettings(){
 if(!session||!webProviderMode)return;
 const epoch=remoteEpoch;
 try{
  const current=await apiCall('/v1/admin/settings/providers');
  if(!session||epoch!==remoteEpoch||state.page!=='settings'||dialog.open)return;
  providerSettings=current;
  openDialog('云服务配置','在此配置录音存储与 AI 服务，无需重新安装。','<div id="provider-panel"></div><p id="provider-status" class="provider-status" role="status" aria-live="polite"></p>','关闭',()=>true);
  const panel=dialog.querySelector('#provider-panel'),status=dialog.querySelector('#provider-status'),footer=dialog.querySelector('.dialog-actions');
  footer.querySelector('[data-cancel]').hidden=true;
  panel.addEventListener('keydown',e=>{if(e.key==='Enter'&&e.target.matches('input'))e.preventDefault()});
  let busy=false;
  const preventCancel=e=>{if(busy)e.preventDefault()};
  dialog.addEventListener('cancel',preventCancel);
  dialog.addEventListener('close',()=>{dialog.removeEventListener('cancel',preventCancel);controller.destroy();status.textContent='';},{once:true});
  const controller=ProviderPanel.mount(panel,{api:apiCall,initial:current,notify:v=>{if(dialog.open&&panel.isConnected)status.textContent=v||''},onSaved:v=>{
   if(session&&epoch===remoteEpoch){providerSettings=v;refreshAll()}
  },onBusy:v=>{busy=v;footer.querySelector('[type=submit]').disabled=v}});
 }catch(e){toast(errorText(e))}
}
// The switch is the inverse of the existing server-side backup_original
// policy. Never treat it as a browser preference or mutate the device's files.
function recordingSyncPolicyRow(){
 if(!session||!webProviderMode)return '';
 const label='快速同步',known=typeof providerSettings?.backup_original==='boolean',enabled=known&&!providerSettings.backup_original,busy=!!syncPolicyRequest;
 const desc='默认只同步降噪后的高品质 MP3（推荐）。关闭后同时同步未经降噪的 WAV 原文件，耗时更长、占用更多云端空间。';
 return '<div class="info-row sync-policy-row"><div><div class="row-label">'+label+'</div><div class="row-detail" id="sync-policy-description">'+desc+' 仅有一种格式时仍会同步。</div>'+(busy?'<div class="row-detail" role="status">正在保存…</div>':!known?'<div class="row-detail" role="status">暂无法读取同步设置</div>':'')+'</div><button class="toggle '+(enabled?'on':'')+'" role="switch" aria-checked="'+enabled+'" aria-label="'+label+'" aria-describedby="sync-policy-description"'+(busy||!known?' disabled aria-disabled="true"':'')+' data-act="record-sync-policy"></button></div>';
}
function toggleRecordingSyncPolicy(){
 if(!session||!webProviderMode||syncPolicyRequest||dialog.open||typeof providerSettings?.backup_original!=='boolean')return;
 if(providerSettings.backup_original)return setRecordingSyncPolicy(false);
 const epoch=remoteEpoch;
 openDialog('确定同时同步 WAV 原始录音？',
  '关闭「快速同步」后，除降噪 MP3 外，录音笔还会在后台同步 WAV 原始录音。',
  '<div class="sync-policy-warning">'+
  '<p><strong>听感与清晰度</strong><br>搜狗 E1 的 MP3 经过录音笔内置算法处理，人声更清晰、音量更均衡。实际对比试听发现，WAV 原文件可能音量忽大忽小，部分人声很轻、甚至听不清；无损格式并不意味着听感更好。</p>'+
  '<p><strong>同步与存储</strong><br>WAV 文件体积通常远大于 MP3，同时同步会明显增加上传耗时和云端存储占用。</p>'+
  '<p>除非需要保留原始音频进行后期处理或备份，否则建议保持开启。</p></div>',
  '确认关闭',async d=>{
   if(!session||epoch!==remoteEpoch)return false;
   const cancel=d.querySelector('[data-cancel]'),submit=d.querySelector('[type=submit]');
   cancel.disabled=true;submit.textContent='正在保存…';
   const preventCancel=e=>e.preventDefault();
   d.addEventListener('cancel',preventCancel);
   try{return await setRecordingSyncPolicy(true)}
   finally{d.removeEventListener('cancel',preventCancel);cancel.disabled=false;submit.textContent='确认关闭'}
  });
 // Only this confirmation makes the recommended, non-mutating action primary.
 const cancel=dialog.querySelector('[data-cancel]'),submit=dialog.querySelector('[type=submit]');
 cancel.textContent='保持开启';cancel.classList.replace('secondary','primary');
 submit.classList.replace('primary','secondary');cancel.parentElement.insertBefore(submit,cancel);
 cancel.focus({preventScroll:true});
}
async function setRecordingSyncPolicy(backupOriginal){
 if(!session||!webProviderMode||syncPolicyRequest||typeof backupOriginal!=='boolean'||typeof providerSettings?.backup_original!=='boolean')return false;
 if(providerSettings.backup_original===backupOriginal)return true;
 const request={epoch:remoteEpoch};
 syncPolicyRequest=request;syncPolicyRevision++;
 if(state.page==='settings'&&!dialog.open)render(true);
 try{
  const status=await apiCall('/v1/admin/settings/providers',{action:'sync_policy',backup_original:backupOriginal});
  if(!session||request.epoch!==remoteEpoch||syncPolicyRequest!==request)return false;
  if(status?.backup_original!==backupOriginal)throw Error('服务器未确认同步设置');
  providerSettings=status;
  toast('同步设置已保存，录音笔联网后自动应用');
  return true;
 }catch(e){
  if(session&&request.epoch===remoteEpoch&&syncPolicyRequest===request)toast('同步设置保存失败：'+errorText(e));
  return false;
 }finally{
  if(syncPolicyRequest===request){
   syncPolicyRequest=null;syncPolicyRevision++;
   if(session&&state.page==='settings'&&!dialog.open){render(true);document.querySelector('[data-act="record-sync-policy"]')?.focus({preventScroll:true})}
  }
 }
}
function serverSettings(){
 const v=remoteStorage;
 return (session&&webProviderMode?'<section class="settings-section"><h2>云服务配置</h2><div class="settings-group">' +row('录音存储',providerSettings?.storage_mode==='local'?'本地存储':providerSettings?.storage_configured?'云存储':'待配置','管理主副存储、本地目录或 S3 兼容服务。')+(providerSettings?.dual_storage?row('副存储',providerSettings.replica_pending?'待备份 '+providerSettings.replica_pending+' 份文件':'已补齐',providerSettings.storage_warning?'存储异常或恢复中，请打开配置查看':'后台异步备份'):'')+row('硅基流动',providerSettings?.ai_configured?'已配置':'待配置','管理 API 密钥和模型。')+'<div class="settings-detail-actions"><button class="secondary" data-act="configure-providers">配置云服务</button></div></div></section>':'')+(!webProviderMode?asrSettingsSection():'')+'<section class="settings-section"><h2>服务器与账号</h2><div class="settings-group">'+row('登录状态',session?'已登录':'未登录')+(v?row('服务器暂存',byteSize(v.spool_used_bytes)+' / '+byteSize(v.spool_limit_bytes))+row('上传预留',byteSize(v.upload_reserved_bytes))+row('AI 暂存预留',byteSize(v.work_reserved_bytes))+row('服务器磁盘剩余',byteSize(v.object_volume_free_bytes))+row('存储状态',esc(v.state)):'')+'<div class="settings-detail-actions"><button class="secondary" data-act="sync">刷新状态</button><button class="secondary" data-act="manage-templates">自定义总结模板</button><button class="secondary" data-act="logout">'+(session?'退出登录':'登录服务器')+'</button></div></div></section>'
}

function cloudFileInfo(r){
 const labels={present:'本地存在',absent:'本地缺失',unknown:'无法确认'},cloud={uploading:'正在上传',mp3_ready:'MP3 已就绪',complete:'已同步',deleted:'云端已删除'};
 return '<div class="detail-section" id="file-panel" role="tabpanel" aria-label="文件信息"><h3>文件信息</h3>'+row('录音名称',esc(r.title))+row('设备时间（原值）',esc(r.created||'未知'))+row('分类',esc(r.category||'未分类'))+row('本地状态',labels[r.localState]||'未知')+row('服务器状态',cloud[r.remote.cloud_state]||'未知')+(r.remote.assets||[]).map(a=>row(esc(a.format.toUpperCase()),byteSize(a.size),a.remote_verified?'服务器存储完整验证':a.verified?'服务器暂存已验证':'等待完整验证')).join('')+(r.processing?.assets?.some(a=>a.format==='wav'&&['retry','queued','running'].includes(a.state))&&r.remote.assets?.some(a=>a.format==='mp3'&&a.remote_verified)?'<p class="muted">原始录音后台备份尚未完成；主录音同步状态不受影响。</p>':'')+(r.detailError?'<p class="muted">'+esc(r.detailError)+'</p>':'')+'<div class="device-action"><button class="secondary" data-act="category">设置分类</button><button class="secondary" data-act="restore" '+(supports(r,'restore_local')?'':'disabled')+'>恢复到录音笔</button></div></div>'
}
function cloudTranscriptEmpty(r){
 if(cloudJob(r,'asr')?.state==='no_speech'||r.asrState==='no_speech')return '<section class="transcript" id="transcript-panel"><div class="transcript-empty">'+icon('transcript')+'<strong>未识别到说话内容</strong><p>录音已完成识别，没有可转写的语音文字。</p></div></section>';
 const p=r.processing,j=cloudJob(r,'asr');
 return '<section class="transcript" id="transcript-panel" role="tabpanel" aria-label="逐字稿校对"><div class="transcript-empty">'+icon('transcript')+'<strong>语音转文字</strong><p>'+esc(r.detailError||(!p?'正在读取处理状态…':!p.ai_configured?'服务器尚未配置硅基流动':p.ai_paused_reason?'AI 已暂停：'+p.ai_paused_reason:jobLabel(j)))+'</p>'+asrProgressMarkup(r)+'<p>MP3 在所选存储方式验证成功后自动进入转写队列。</p><button class="primary" data-act="start-transcript">'+(j&&['retry','blocked'].includes(j.state)?'重试转写':'刷新处理状态')+'</button></div></section>'
}
function cloudTranscriptExtras(r){
 const j=cloudJob(r,'proofread'),raw=cloudJob(r,'asr');
 return proofreadProgressMarkup(j)+'<div class="device-action">'+(raw?.state==='done'?'<button class="secondary" data-act="cloud-raw">原始转写</button>':'')+(j?.state==='done'?'<button class="secondary" data-act="cloud-proofread">AI 校对稿</button>':j&&['retry','blocked'].includes(j.state)?'<button class="secondary" data-act="cloud-retry-proofread">重试 AI 校对</button>':'')+'</div>'
}
function viewCloudText(r,kind){const j=cloudJob(r,kind);if(j?.state==='done')openDialog(kind==='asr'?'原始转写':'AI 校对稿','原始结果保留，不覆盖当前人工修订。','<textarea readonly>'+esc(j.result)+'</textarea>','关闭',()=>true)}

function asrSettingsSection(){
 return '<section class="settings-section"><h2>AI 服务</h2><div class="settings-group">'+row('语音识别模型','硅基流动','选择适合录音场景的模型。')+'<div class="settings-detail-actions"><button class="secondary" data-act="asr-model">选择语音识别模型</button></div></div></section>'
}
async function openASRSettings(){
 if(!session){showLogin();return}
 try{
  const v=await apiCall('/v1/admin/settings/asr');
  if(!Array.isArray(v.options)||v.options.length===0)throw Error('模型列表暂不可用');
  const chosen=v.options.some(x=>x.id===v.model)?v.model:'';
  const options='<fieldset class="asr-options"><legend class="sr-only">语音识别模型</legend>'+v.options.map(m=>'<label class="asr-option"><input type="radio" name="asr-model" value="'+esc(m.id)+'" '+(chosen===m.id?'checked':'')+'><span class="asr-choice"><strong>'+esc(m.name)+(m.id===v.default_model?' <span class="asr-recommended">推荐</span>':'')+'</strong><small>'+esc(m.description)+'</small></span><span class="asr-indicator" aria-hidden="true"></span></label>').join('')+'</fieldset>';
  openDialog('语音识别模型',(v.ai_configured?'':'硅基流动尚未配置；可先保存模型偏好。')+'新任务使用保存的模型，已开始的任务保持原模型。',options,'保存',async d=>{
   const model=d.querySelector('input[name=asr-model]:checked')?.value;
   if(!model)throw Error('请选择模型');
   await apiCall('/v1/admin/settings/asr',{model});
   toast('语音识别模型已保存');
  });
 }catch(e){toast(errorText(e))}
}

