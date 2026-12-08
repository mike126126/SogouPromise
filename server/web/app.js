'use strict';
const $=id=>document.getElementById(id), sleep=ms=>new Promise(r=>setTimeout(r,ms));
let csrf='', stream=null, scanning=false, pairing=false, page='login', timer=null, swWaiting=null;
const online=()=>navigator.onLine;
const status=(msg='',error=false)=>{const e=$('status');e.hidden=!msg;e.textContent=msg;e.classList.toggle('error',error)};
const network=()=>{const e=$('network');e.hidden=online();e.textContent='当前离线。可打开界面，恢复网络后才能登录、绑定或查看设备。';};
async function api(path,{method='GET',body,raw=false}={}){
 const headers={};if(method!=='GET'){headers['Content-Type']=raw?'application/octet-stream':'application/json';if(csrf)headers['X-CSRF-Token']=csrf;}
 const res=await fetch(path,{method,headers,body:body===undefined?undefined:raw?body:JSON.stringify(body),credentials:'same-origin',cache:'no-store',redirect:'error'});
 if(!res.ok){const error=new Error((await res.text()).slice(0,180).trim()||('HTTP '+res.status));error.status=res.status;throw error;}
 return res.json();
}
function stopCamera(){
 scanning=false;if(stream){stream.getTracks().forEach(t=>t.stop());stream=null}
 $('camera').srcObject=null;$('camera').hidden=true;$('scanHint').hidden=false;$('startCamera').hidden=false;$('stopCamera').hidden=true;
}
function show(next,push=false){
 if(next!=='scanner')stopCamera();
 page=next;for(const k of ['login','dashboard','scanner'])$(k).hidden=k!==next;
 $('logout').hidden=next==='login';
 if(push)history.pushState({page:next},'',next==='scanner'?'#bind':'#devices');
 if(next==='dashboard')loadDevices();
}
function toLogin(){csrf='';stopCamera();clearTimeout(timer);$('deviceList').replaceChildren();$('code').value='';$('photo').value='';history.replaceState({page:'login'},'','#login');show('login');}
window.addEventListener('popstate',()=>{if(!csrf){show('login');return}show(location.hash==='#bind'?'scanner':'dashboard');});
window.addEventListener('pagehide',stopCamera);
document.addEventListener('visibilitychange',()=>{if(document.hidden)stopCamera();});
window.addEventListener('online',()=>{network();if(csrf&&page==='dashboard')loadDevices()});window.addEventListener('offline',()=>{network();stopCamera()});
network();toLogin();
$('loginForm').addEventListener('submit',async e=>{
 e.preventDefault();const f=e.currentTarget,b=f.querySelector('button');b.disabled=true;status('正在登录…');
 try{const data=new FormData(f);const reply=await api('/v1/admin/login',{method:'POST',body:{username:data.get('username'),password:data.get('password')}});csrf=reply.csrf_token;f.reset();history.replaceState({page:'dashboard'},'','#devices');show('dashboard');status();}
 catch(err){status('登录失败：'+err.message,true)}finally{b.disabled=false}
});
$('logout').onclick=async()=>{try{await api('/v1/admin/logout',{method:'POST',body:{}});toLogin();status('已退出。')}catch(err){status('退出失败：'+err.message,true)}};
$('add').onclick=()=>{if(!online()){status('离线时无法绑定。',true);return}status();show('scanner',true)};
$('back').onclick=()=>{status();history.back()};
$('reload').onclick=()=>loadDevices();
function el(tag,text,cls){const x=document.createElement(tag);x.textContent=text;if(cls)x.className=cls;return x}
async function loadDevices(){
 clearTimeout(timer);if(!csrf||page!=='dashboard')return;
 if(!online()){ $('deviceList').replaceChildren(el('div','离线：尚未加载设备。','empty'));return; }
 try{const devices=await api('/v1/admin/devices');if(page!=='dashboard')return;const list=$('deviceList');list.replaceChildren();
 if(!devices.length)list.append(el('div','还没有设备。点击右上角绑定你的录音笔。','empty'));
 for(const d of devices){const card=el('article','','device'),top=el('div','','row');top.append(el('h2','搜狗 E1'),el('span',d.revoked?'已解绑':'已绑定',d.revoked?'pill revoked':'pill'));card.append(top,el('div','设备 '+d.device_id,'id'),el('div','已验证音频文件：'+d.verified_assets+' 份（含此前测试资产）','muted'));
 if(!d.revoked){const b=el('button','解绑设备','quiet');b.onclick=async()=>{if(!confirm('解绑后此设备的同步凭据失效，已上传文件仍保留。确认解绑？'))return;b.disabled=true;try{await api('/v1/admin/devices/revoke',{method:'POST',body:{device_id:d.device_id}});status('设备已解绑。');await loadDevices()}catch(err){status('解绑失败：'+err.message,true);b.disabled=false}};card.append(b)}
 list.append(card)}
 timer=setTimeout(loadDevices,2000);
 }catch(err){if(err.status===401){toLogin();status('登录已失效，请重新登录。',true)}else{status('设备列表加载失败：'+err.message,true);timer=setTimeout(loadDevices,5000)}}
}
async function pair(d){
 if(pairing)return;pairing=true;stopCamera();status('二维码已识别，正在向服务器确认配对…');
 try{
  if(d.version!==2||d.lan_origin!=='')throw new Error('请使用新版 E1P2 配对二维码');
  const reply=await api('/v2/admin/pair/approve',{method:'POST',body:d});
  if(reply.state!=='approved')throw new Error('服务器未确认绑定授权');
  status('授权已通过，等待录音笔主动连接服务器…');
  for(let i=0;i<30;i++){
   const devices=await api('/v1/admin/devices');
   if(devices.some(x=>x.device_id===d.device_id&&!x.revoked)){
    $('code').value='';$('photo').value='';history.replaceState({page:'dashboard'},'','#devices');
    show('dashboard');status('绑定成功。此阶段仅验证独立运行和绑定管理。');return;
   }
   await sleep(1000);
  }
  throw new Error('服务器已授权，但录音笔尚未完成注册。请检查录音笔的网络及服务器地址，或返回设备列表查看状态。');
 }catch(err){
  if(err.status===403)status('绑定未完成：二维码已过期、无效、服务器地址不一致，或登录授权已失效。请核对 E1 配置的服务器后重试。',true);
  else status('绑定未完成：'+err.message,true);
 }finally{pairing=false}
}
async function decodeText(text){return api('/v1/admin/pair/text',{method:'POST',body:{text}})}
$('codeForm').onsubmit=async e=>{e.preventDefault();try{await pair(await decodeText($('code').value.trim()))}catch(err){status('配对码无效：'+err.message,true)}};
async function imageBlob(source){
 const c=document.createElement('canvas'),w=source.videoWidth||source.naturalWidth,h=source.videoHeight||source.naturalHeight;if(!w||!h)throw new Error('照片尚未就绪');const scale=Math.min(1,1200/Math.max(w,h));c.width=Math.max(1,Math.round(w*scale));c.height=Math.max(1,Math.round(h*scale));c.getContext('2d').drawImage(source,0,0,c.width,c.height);return new Promise((resolve,reject)=>c.toBlob(b=>b?resolve(b):reject(new Error('无法读取图片')),'image/jpeg',.83));
}
async function decodeImage(source){const blob=await imageBlob(source);return api('/v1/admin/pair/decode',{method:'POST',body:blob,raw:true})}
$('photo').onchange=async e=>{const file=e.target.files[0];if(!file)return;stopCamera();const url=URL.createObjectURL(file);try{const img=new Image();img.src=url;await img.decode();status('正在识别二维码…');await pair(await decodeImage(img))}catch(err){status('识别失败：请拍摄清晰、完整的 E1 二维码。'+err.message,true)}finally{URL.revokeObjectURL(url);e.target.value=''}};
$('startCamera').onclick=async()=>{
 if(!window.isSecureContext||!navigator.mediaDevices?.getUserMedia){status('相机需要可信 HTTPS。可选择二维码照片或输入配对码；不要关闭浏览器安全校验。',true);return}
 if(scanning||pairing)return;if(!confirm('允许启动相机扫描二维码？若此浏览器没有原生二维码识别，画面将发送到自己的临时服务器进行识别，不会保存。'))return;
 try{stream=await navigator.mediaDevices.getUserMedia({audio:false,video:{facingMode:{ideal:'environment'},width:{ideal:1280}}});if(page!=='scanner'){stopCamera();return}const v=$('camera');v.srcObject=stream;v.hidden=false;$('scanHint').hidden=true;$('startCamera').hidden=true;$('stopCamera').hidden=false;scanning=true;await v.play();
 let detector=null;if('BarcodeDetector' in window){try{if((await BarcodeDetector.getSupportedFormats()).includes('qr_code'))detector=new BarcodeDetector({formats:['qr_code']})}catch(_){}}
 status('请将 E1 二维码对准相机。');
 while(scanning&&page==='scanner'&&!pairing){try{let d;if(detector){const r=await detector.detect(v);if(r.length)d=await decodeText(r[0].rawValue)}else{d=await decodeImage(v)}if(d){await pair(d);break}}catch(err){if(err.status!==422&&err.status!==400){status('扫码服务异常：'+err.message,true);break}}await sleep(900)}
 }catch(err){status('无法使用相机：'+err.message+'。可改用二维码照片。',true)}finally{stopCamera()}
};
$('stopCamera').onclick=stopCamera;
if('serviceWorker' in navigator&&window.isSecureContext){navigator.serviceWorker.register('/sw.js').then(reg=>{const announce=()=>{if(reg.waiting&&navigator.serviceWorker.controller){swWaiting=reg.waiting;$('update').hidden=false}};announce();reg.addEventListener('updatefound',()=>reg.installing?.addEventListener('statechange',announce));}).catch(()=>{});$('refresh').onclick=()=>{if(swWaiting)swWaiting.postMessage('activate')};navigator.serviceWorker.addEventListener('controllerchange',()=>{if(swWaiting)location.reload()});}
