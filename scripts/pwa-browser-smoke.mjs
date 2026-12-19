// Real headless Chromium smoke against the embedded Go server on localhost.
// Certificate bypass and no-sandbox are limited to this isolated CI fixture.
import fs from 'node:fs/promises';
import {spawn} from 'node:child_process';
import assert from 'node:assert/strict';
const [origin,tmp,chrome,webOrigin]=process.argv.slice(2);
assert.match(origin,/^https:\/\/127\.0\.0\.1:\d+$/);
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
const proc=spawn(chrome,['--headless=new','--no-sandbox','--disable-dev-shm-usage','--disable-gpu','--ignore-certificate-errors','--remote-debugging-port=0','--user-data-dir='+tmp+'/chrome','about:blank'],{stdio:'ignore'});
let ws,serial=0;
const pending=new Map(),exceptions=[];
async function wait(fn,desc,ms=15000){const end=Date.now()+ms;while(Date.now()<end){try{const v=await fn();if(v)return v}catch{}await sleep(150)}throw Error('Timeout: '+desc)}
async function cdp(method,params={}){const id=++serial;return new Promise((resolve,reject)=>{const timer=setTimeout(()=>{pending.delete(id);reject(Error('CDP timeout '+method))},20000);pending.set(id,{resolve:v=>{clearTimeout(timer);resolve(v)},reject:e=>{clearTimeout(timer);reject(e)}});ws.send(JSON.stringify({id,method,params}))})}
async function evaluate(expression){const r=await cdp('Runtime.evaluate',{expression,returnByValue:true,awaitPromise:true});if(r.exceptionDetails)throw Error('Browser evaluation failed: '+r.exceptionDetails.text);return r.result.value}
const click=selector=>evaluate('document.querySelector('+JSON.stringify(selector)+').click();true');
const exists=selector=>evaluate('!!document.querySelector('+JSON.stringify(selector)+')');
const text=()=>evaluate('document.body.innerText');
const contains=async str=>(await text()).includes(str);
const waitText=str=>wait(()=>contains(str),str);
async function input(selector,value){await evaluate('(()=>{const e=document.querySelector('+JSON.stringify(selector)+');e.value='+JSON.stringify(value)+';e.dispatchEvent(new Event("input",{bubbles:true}));return true})()')}
async function submit(){await evaluate('document.querySelector("dialog form").requestSubmit();true')}
try{
 const port=await wait(async()=>{const s=await fs.readFile(tmp+'/chrome/DevToolsActivePort','utf8');return Number(s.split('\n')[0])},'Chrome port',30000);
 const targets=await (await fetch('http://127.0.0.1:'+port+'/json/list')).json();
 const page=targets.find(x=>x.type==='page');assert(page);
 ws=new WebSocket(page.webSocketDebuggerUrl);
 await new Promise((res,rej)=>{ws.onopen=res;ws.onerror=rej});
 ws.onmessage=e=>{const msg=JSON.parse(e.data);if(msg.id&&pending.has(msg.id)){const p=pending.get(msg.id);pending.delete(msg.id);msg.error?p.reject(Error(msg.error.message)):p.resolve(msg.result)}else if(msg.method==='Runtime.exceptionThrown'){exceptions.push(msg.params.exceptionDetails.exception?.description||msg.params.exceptionDetails.text)}};
 await cdp('Runtime.enable');await cdp('Page.enable');
 await cdp('Emulation.setDeviceMetricsOverride',{width:1280,height:900,deviceScaleFactor:1,mobile:false});
 await cdp('Page.navigate',{url:origin+'/'});
 await wait(()=>exists('#loginForm'),'login screen');
 assert(await evaluate("getComputedStyle(document.documentElement).scrollbarWidth==='none'&&getComputedStyle(document.querySelector('.login-viewport')).scrollbarWidth==='none'"),'scrollbars hidden on login and root');
 assert(!(await exists('#localOnly'))&&!(await exists('#backupInput')),'browser-local recording mode and backup input removed');
 assert(!(await contains('集成测试录音')),'private record visible before login');
 await input('#loginUser','admin');await input('#loginPassword','BrowserTest123!');
 await evaluate('document.querySelector("#loginForm").requestSubmit();true');
 await waitText('集成测试录音');
 assert(await evaluate("(()=>{const d=document.querySelectorAll('.sidebar .device-preview');return d.length===1&&d[0].querySelector('img').getAttribute('src')==='device-e1.webp'&&d[0].querySelector('strong').textContent==='搜狗 E1'&&d[0].querySelector('.device-sub').textContent==='已绑定'})()"),'desktop uses authentic photo, model and binding status');
 assert(await evaluate("(()=>{const original=remoteDevices,installed=PWA.installed;try{PWA.installed=true;render(true);const noLabel=!document.querySelector('.topbar .server-status').textContent.trim()&&getComputedStyle(document.querySelector('.topbar .server-status')).display==='none';remoteDevices=[{...original[0],revoked:1},...Array.from({length:4},(_,i)=>({...original[0],device_id:'preview-test-'+i}))];render(true);const three=[...document.querySelectorAll('.sidebar .device-preview')];const limit=three.length===3&&three.every(d=>d.querySelector('img').getBoundingClientRect().right<d.querySelector('.device-preview-info').getBoundingClientRect().left);remoteDevices=[];render(true);return noLabel&&limit&&!document.querySelector('.sidebar .device-preview')&&document.querySelector('.sidebar .device-preview-empty').textContent.includes('未绑定设备')}finally{remoteDevices=original;PWA.installed=installed;render(true)}})()"),'desktop installed label hidden; revoked devices excluded, real devices capped at three, unbound state retained');
 await cdp('Emulation.setDeviceMetricsOverride',{width:1024,height:768,deviceScaleFactor:1,mobile:false});
 await wait(()=>evaluate('innerWidth===1024'),'compact tablet viewport');
 assert(await evaluate("(()=>{const box=document.querySelector('.sidebar .device-mini'),p=box.querySelector('.device-preview'),photo=p.querySelector('img').getBoundingClientRect(),info=p.querySelector('.device-preview-info').getBoundingClientRect();return getComputedStyle(box).display!=='none'&&photo.height>photo.width*2&&photo.right<info.left&&info.right<=box.getBoundingClientRect().right&&p.querySelector('.device-sub').textContent==='已绑定'})()"),'compact tablet sidebar retains left photo and right model/status');
 await cdp('Emulation.setDeviceMetricsOverride',{width:1280,height:900,deviceScaleFactor:1,mobile:false});
 await wait(()=>evaluate('innerWidth===1280'),'desktop viewport restored');
 assert(await evaluate("['.main','.list-scroll','.detail-panel'].every(selector=>getComputedStyle(document.querySelector(selector)).scrollbarWidth==='none')"),'desktop workspace scrollbars hidden');
 assert(await evaluate("document.querySelector('.record').innerText.includes('已转写')&&document.querySelector('.record').innerText.includes('未校对')&&document.querySelector('.record').innerText.includes('未总结')"));
 assert(await evaluate("(()=>{const r=document.querySelector('.record'),heading=r.querySelector('.record-heading'),end=heading.querySelector('.record-end'),meta=r.querySelector('.record-meta'),badges=[...meta.querySelectorAll('.record-transcript-status')];return end.firstElementChild.tagName.toLowerCase()==='svg'&&end.lastElementChild.tagName.toLowerCase()==='span'&&badges.length===3&&badges[0].classList.contains('is-complete')&&!badges[1].classList.contains('is-complete')&&!badges[2].classList.contains('is-complete')&&badges[2].textContent==='未总结'})()"),'two-row record markup with status icon left of duration and independent completed styling');

 assert(await evaluate("(()=>{const s=getComputedStyle(document.querySelector('.search'));return s.outlineStyle==='none'&&s.borderTopWidth==='0px'&&s.boxShadow==='none'&&parseFloat(s.borderRadius)>=45})()"),'desktop borderless capsule search');
 assert(await evaluate(`(()=>{const r=records[0],original={...r};try{
  for(const [asr,proof,summary,expected] of [
   ['running','','','转写中'],['done','running','','校对中'],['done','done','running','总结中'],
   ['done','done','retry','总结中'],['done','done','blocked','总结受阻']]){
    Object.assign(r,{asrState:asr,proofState:proof,summaryState:summary,summaryDoneState:false,transcript:null});render(true);
    const badges=[...document.querySelector('.record').querySelectorAll('.record-transcript-status')],b=badges.find(x=>x.textContent===expected);
    if(!b||badges.length!==3||b.classList.contains('is-active')!==(summary!=='blocked'))return false;
    if(summary==='retry'&&!b.title.includes('等待自动重试'))return false;
    if(summary!=='blocked'&&getComputedStyle(b).backgroundColor!=='rgb(255, 240, 223)')return false;
  }return true;
 }finally{Object.assign(r,original);render(true)}})()`),'all three in-progress badges and blocked/retry semantics on the actual desktop list');
 await input('#searchBox','第一段测试文字');
 await wait(()=>evaluate("remoteSearchQuery==='第一段测试文字'&&document.querySelectorAll('.record').length===1"),'server full transcript search without opening detail');
 await input('#searchBox','');
 await wait(()=>evaluate("document.querySelectorAll('.record').length===1"),'clear search');
 await click('[data-act=sort]');await click('[data-sort=short]');
 assert.equal(await evaluate('state.sort'),'short');
 await wait(()=>exists('[data-act="play"]'),'audio controls');
 await click('[data-act="play"]');
 await wait(()=>evaluate('selected()?.durationKnown===true&&audio.duration>0'),'real WAV duration');
 await click('[data-act="favorite"]');
 await waitText('已加入收藏');
 assert(await evaluate('selected().fav===true'));
 await click('[data-detail-tab="transcript"]');
 await waitText('第一段测试文字');
 assert(await evaluate(`(()=>{const r=selected(),old=r.processing;try{
   const j={kind:'proofread',template:'',state:'retry',error:'ai_network_error',progress:{completed:1088,total:2776,unit:'segments'}};
   r.processing={...old,jobs:[...(old?.jobs||[]).filter(x=>x.kind!=='proofread'),j]};
   render(true);
   const p=document.querySelector('.proofread-progress progress'),label=document.querySelector('.proofread-progress').textContent;
   return p?.value===1088&&p?.max===2776&&label.includes('39.2%')&&label.includes('等待自动重试')&&label.includes('网络请求')&&proofreadProgressLabel({progress:{completed:99,total:98,unit:'segments'}})==='';
 }finally{r.processing=old;render(true)}})()`),'actual validated AI proofreading progress and retry message');
 await click('[data-act="review"]');
 await input('[data-segment-edit="0"]','人工修订测试');
 await input('[data-speaker-edit="0"]','手动说话人');
 await click('[data-act="mark-segment"]');
 await click('[data-act="save-review"]');
 await waitText('校对已保存至服务器');
 await waitText('人工修订测试');
 await click('[data-detail-tab="summary"]');
 await click('[data-act="choose-template"]');
 await waitText('看诊记录');
 assert(await evaluate("['dialog','.template-groups'].every(selector=>getComputedStyle(document.querySelector(selector)).scrollbarWidth==='none')"),'nested template and dialog scrollbars hidden');
 assert.equal(await evaluate('document.querySelectorAll("input[name=summary-template]").length'),12);
 assert(await evaluate(`(()=>{const g=document.querySelector('.summary-template-grid .template-options');return getComputedStyle(g).gridTemplateColumns.split(' ').length===2&&document.querySelectorAll('.summary-template-grid .template-card-icon svg').length===12&&document.querySelectorAll('.summary-template-grid .template-current').length===1&&!document.querySelector('.summary-template-grid .template-no')})()`),'two-column icon template chooser');

 await evaluate('document.querySelector("input[value=medical]").checked=true;true');
 await submit();
 await wait(()=>evaluate('!document.querySelector("dialog").open'),'template dialog closed');
 await waitText('看诊记录');
 await click('[data-act="menu"]');await click('[data-act="category"]');
 await input('dialog input','验收分类');await submit();await waitText('分类已保存');
 await click('[data-nav="devices"]');await waitText('85%');
 // Layout regression with three synthetic devices; retain the real list after test.
 await evaluate("window.__compactRealDevices=remoteDevices;remoteDevices=Array.from({length:3},(_,i)=>({...window.__compactRealDevices[0],device_id:'compact-test-'+i}));render(true);true");
 for(const [width,height,mobile] of [[390,844,true],[768,1024,false],[1280,900,false]]){
  await cdp('Emulation.setDeviceMetricsOverride',{width,height,deviceScaleFactor:1,mobile});
  await wait(()=>evaluate('innerWidth==='+width),'device layout viewport');
  assert(await evaluate("(()=>{const a=[...document.querySelectorAll('.device-compact-card')].map(x=>x.getBoundingClientRect());return a.length===3&&a.every(x=>x.left>=0&&x.right<=innerWidth+1)&&a[0].height<245&&"+(width>=600?"Math.abs(a[0].top-a[1].top)<2":"a[1].bottom<=innerHeight-68&&a[2].top<innerHeight-68")+"})()"),'compact device cards at '+width);
 }
 await evaluate("remoteDevices=window.__compactRealDevices;delete window.__compactRealDevices;render(true);true");
 await waitText('85%');
 await evaluate("Object.defineProperty(navigator.mediaDevices,'getUserMedia',{configurable:true,value:async()=>{throw new DOMException('denied','NotAllowedError')}});true");
 await click('[data-act=bind]');await waitText('相机权限未开启');
 assert(await evaluate("!document.querySelector('#bindManual').hidden&&!document.querySelector('#bindChoose').hidden&&!document.querySelector('#bindScan').hidden"));
 await click('#bindManual');assert(await evaluate("!document.querySelector('#bindFallback').hidden"));
 await click('dialog [data-cancel]');await wait(()=>evaluate('!dialog.open&&!history.state?.modal'),'pair dialog closed');

 await click('[data-nav="settings"]');await waitText('服务器地址');
 await click('[data-act="asr-model"]');
 await wait(()=>exists('dialog[open] .asr-option'),'custom ASR picker');
 assert.equal(await evaluate('document.querySelectorAll(".asr-option small").length'),4);
 assert.equal(await evaluate('document.querySelector("input[name=asr-model]:checked").value'),'XingChenAGI/XingChenASR-Diarize-V3.0');
 await evaluate('document.querySelectorAll(".asr-option")[2].click();true');
 await submit();await waitText('语音识别模型已保存');
 // Closing a dialog leaves its old inputs in the DOM until the async request returns.
 await wait(()=>evaluate('!document.querySelector("dialog").open&&!history.state?.modal'),'previous ASR dialog history settled');
 await click('[data-act="asr-model"]');
 await wait(()=>exists('dialog[open] .asr-option'),'reopen saved ASR picker');
 assert.equal(await evaluate('document.querySelector("input[name=asr-model]:checked").value'),'XingChenAGI/XingChenASR-V3.2-Ultra');
 await click('dialog [data-cancel]');
 await wait(()=>evaluate('!document.querySelector("dialog").open'),'ASR picker closed');

 assert(await evaluate('document.querySelector(".settings-server-address").textContent===location.origin'));
 assert(!(await evaluate('!!document.querySelector(".settings-server-row input,.settings-server-row button")')));
 assert(!(await contains('本机资料'))&&!(await exists('#settings-local'))&&!(await exists('[data-act=import-backup]')),'settings no longer exposes browser-local recording storage');
 assert(await exists('[data-act=check-update]'),'PWA update entry retained');
 await cdp('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:2,mobile:true});
 assert(await evaluate(`(()=>{const id='1'.repeat(32),doc='2'.repeat(64),r={remote:{device_id:id,record_id:'3'.repeat(64)},duration:24,recordImages:[{document_id:doc,state:'stored',timing_source:'native_mark_filename_crosscheck',offset_ms:[8593,17474],pages:[{ordinal:0},{ordinal:1}],fusion:{summary:'图文共同内容 <script>',transcript_revision:1,source_mode:'transcript'}}]};
 const placed=recordingImagePlacements(r,[0,10,20]);
 return placed.get(0)?.[0]===0&&placed.get(1)?.[0]===1&&recordingImagePlacements(r,[0,null,20]).size===0&&recordingFusionPanel(r).includes('&lt;script&gt;')&&recordingImageSeconds(r,r.recordImages[0],1)===17.474})()`),'recording photo placement and fused text rendering');
 await click('.mobile-nav [data-nav=library]');
 assert(await evaluate("(()=>{const e=document.querySelector('.search'),p=document.querySelector('.list-panel'),r=e.getBoundingClientRect(),b=p.getBoundingClientRect(),s=getComputedStyle(e);return s.outlineStyle==='none'&&s.borderTopWidth==='0px'&&s.boxShadow==='none'&&parseFloat(s.borderRadius)>=45&&r.top>=b.top-.5&&r.left>=b.left-.5&&r.right<=b.right+.5})()"),'mobile borderless search fully contained in the list panel');
 assert(await evaluate("document.querySelectorAll('.mobile-nav [data-nav]').length===4&&document.querySelectorAll('.bound-mini button').length===1"));
 assert(await evaluate("(()=>{const r=document.querySelector('.record'),h=r.querySelector('.record-heading').getBoundingClientRect(),m=r.querySelector('.record-meta').getBoundingClientRect(),i=r.querySelector('.record-meta-info').getBoundingClientRect(),b=[...r.querySelectorAll('.record-transcript-status')].map(e=>e.getBoundingClientRect());return Math.abs(h.right-m.right)<1&&i.top>=h.bottom&&b.every(x=>Math.abs(x.top+x.height/2-i.top-i.height/2)<2)&&r.getBoundingClientRect().height>=73})()"),'mobile record metadata occupies full available width on one line without a reduced minimum row height');
 assert(await evaluate(`(()=>{const r=records[0],old={...r};try{
  for(const [asr,proof,summary] of [['running','',''],['done','running',''],['done','done','running']]){
   Object.assign(r,{asrState:asr,proofState:proof,summaryState:summary,summaryDoneState:false,transcript:null});render(true);
   const row=document.querySelector('.record'),meta=row.querySelector('.record-meta'),info=meta.querySelector('.record-meta-info').getBoundingClientRect(),badges=[...meta.querySelectorAll('.record-transcript-status')];
   if(badges.length!==3||badges.filter(b=>b.classList.contains('is-active')).length!==1||!badges.every(b=>{const p=b.getBoundingClientRect();return Math.abs(p.top+p.height/2-info.top-info.height/2)<2&&p.right<=meta.getBoundingClientRect().right+.5}))return false;
  }return true;
 }finally{Object.assign(r,old);render(true)}})()`),'mobile active badges preserve the full-width second line');

 assert(await evaluate("(()=>{const original=remoteDevices;try{remoteDevices=Array.from({length:4},()=>({...original[0]}));render(true);const imgs=[...document.querySelectorAll('.bound-mini img')],rs=imgs.map(i=>i.getBoundingClientRect());return imgs.length===3&&imgs.every(i=>i.getAttribute('src')==='device-e1.webp')&&rs.every((r,i)=>r.height>2*r.width&&(i===0||r.left>rs[i-1].right))}finally{remoteDevices=original;render(true)}})()"),'up to three authentic tall recorder photos');
 assert(await evaluate(`(async()=>{
   const touch=(target,type,x,y)=>target.dispatchEvent(new PointerEvent(type,{bubbles:true,cancelable:true,isPrimary:true,pointerType:'touch',pointerId:7,clientX:x,clientY:y}));
   const selector=()=>state.page==='library'?'.list-body':state.page==='images'?'.image-library':state.page==='devices'?'.device-scroll':'.settings-scroll';
   const swipe=async(dx,dy,expect,check=false)=>{
     const p=document.querySelector(selector()),target=p.querySelector('.record')||p,old=state.page+':'+state.filter;
     touch(target,'pointerdown',200,350);touch(target,'pointermove',200+dx/2,350+dy/2);
     if(check){
       const g=tabSwipe,nav=document.querySelector('.mobile-nav'),pos=Number(nav.style.getPropertyValue('--nav-index'));
       if(!g?.preview?.isConnected||!g.host.inert||g.surface.style.transform==='none'||Math.abs(g.offset-dx/2)>1||state.page+':'+state.filter!==old)return false;
       if(g.next.page!==state.page&&!(Math.abs(pos-navIndex(state.page))>0&&Math.abs(pos-navIndex(g.next.page))>0))return false;
     }
     touch(target,'pointerup',200+dx,350+dy);await new Promise(r=>setTimeout(r,290));
     if(state.page==='images'){for(let i=0;i<60&&imageLibrary.busy;i++)await new Promise(r=>setTimeout(r,25))}
     return (state.page==='library'?state.filter:state.page)===expect&&!state.mobileDetail&&!document.querySelector('.swipe-preview-host')&&!tabSwipe;
   };
   return await swipe(-140,2,'device',true)&&await swipe(-140,2,'local',true)&&await swipe(-140,2,'fav',true)&&await swipe(-140,2,'images',true)&&await swipe(-140,2,'devices',true)&&await swipe(-140,2,'settings',true)&&await swipe(-140,2,'all',true)&&await swipe(140,2,'settings',true)&&await swipe(140,2,'devices',true)&&await swipe(140,2,'images',true)&&await swipe(140,2,'fav',true)&&await swipe(140,2,'local')&&await swipe(0,110,'local')&&await swipe(20,1,'local')&&await swipe(140,2,'device')&&await swipe(140,2,'all')&&getComputedStyle(document.querySelector('.list-body')).touchAction.includes('pan-y');
 })()`),'mobile library and main navigation follow finger, cycle both ways, and snap or cancel');

 assert(await evaluate("(()=>{const l=document.querySelector('.mobile-nav').getBoundingClientRect(),r=document.querySelector('.mobile-import').getBoundingClientRect();return l.right<r.left&&r.left-l.right>=20&&Math.abs(l.bottom-r.bottom)<2})()"),'floating navigation is separate and aligned');
 assert(await evaluate("(()=>{const nav=document.querySelector('.mobile-nav'),imp=document.querySelector('.mobile-import'),l=nav.getBoundingClientRect(),r=imp.getBoundingClientRect(),active=nav.querySelector('button.active'),cs=getComputedStyle(nav),dot=getComputedStyle(active.querySelector('.mobile-icon'),'::before').content;return l.height>=64&&r.height===l.height&&innerHeight-l.bottom>=26&&Math.abs(r.left-l.right-r.width/2)<2&&dot==='none'&&active.getAttribute('aria-current')==='page'&&cs.backgroundImage.includes('rgba')&&cs.backdropFilter.includes('blur(6px)')})()"),'raised translucent glass navigation, no selection dot');
 assert(await evaluate("(()=>{const p=document.querySelector('.mobile-nav-indicator').getBoundingClientRect(),a=document.querySelector('.mobile-nav .active').getBoundingClientRect();return p.width>0&&Math.abs((p.left+p.right)-(a.left+a.right))<4})()"),'single selection background aligns with active tab');
 assert(await evaluate("(()=>{const nav=getComputedStyle(document.querySelector('.mobile-nav')),imp=getComputedStyle(document.querySelector('.mobile-import'));return imp.borderTopWidth==='0px'&&imp.boxShadow==='none'&&imp.backdropFilter===nav.backdropFilter&&imp.backgroundImage.includes('rgba')})()"),'borderless orange import glass without rim or glow');
 // Populate the visible list with harmless DOM-only copies to exercise actual scrolling.
 assert(await evaluate("(()=>{const p=document.querySelector('.list-body'),l=document.querySelector('#recordList'),first=l.querySelector('.record'),headers=['.intro h1','.bound-mini','.search','.list-filter'].map(x=>document.querySelector(x)),before=headers.map(x=>x.getBoundingClientRect().top),copies=Array.from({length:24},()=>first.cloneNode(true));l.append(...copies);p.scrollTop=400;const ok=getComputedStyle(p).scrollbarWidth==='none'&&p.scrollTop>0&&document.querySelector('.main').scrollTop===0&&headers.every((x,i)=>Math.abs(x.getBoundingClientRect().top-before[i])<1);copies.forEach(x=>x.remove());p.scrollTop=0;return ok})()"),'mobile library full header remains fixed');
 await click('.mobile-nav [data-nav=images]');await waitText('暂无云端图片文档');
 assert(await evaluate(`(()=>{const previous=imageLibrary;try{
  const e={device_id:'1'.repeat(32),document_id:'2'.repeat(64),title:'图片测试 <script>',date:'2026.12/12.19',page_count:2};
  imageLibrary={...previous,detail:{entry:e,status:{document_id:e.document_id,state:'stored',processing:'done',summary:'**智能图片总结**',raw_pages:['第一行\\n第二行 <script>','第二页原文'],stored_pages:[0,1]},pages:[{ordinal:0,relative_path:'2026.12/12.19/20261219_213751_238_doc.jpg'},{ordinal:1,relative_path:'2026.12/12.19/20261219_213752_239_doc.jpg'}]},tab:'summary',preview:-1};
  render(true);
  if(document.querySelector('.image-content strong')?.textContent!=='智能图片总结'||document.querySelector('.image-detail h2')?.textContent!==e.title)return false;
  document.querySelector('[data-image-act=raw]').click();
  return document.querySelectorAll('.image-raw-page').length===2&&document.querySelector('.image-raw-page pre')?.textContent==='第一行\\n第二行 <script>'&&!document.querySelector('.image-content script')&&document.querySelectorAll('.image-page-button').length===2;
 }finally{imageLibrary=previous;render(true)}})()`),'image library keeps original text and page order with safe rendering');
 await click('.mobile-nav [data-nav=library]');
 await click('.mobile-nav [data-nav=devices]');await waitText('绑定设备');
 assert(await evaluate("(()=>{const p=document.querySelector('.device-scroll'),h=document.querySelector('.intro'),before=h.getBoundingClientRect().top,grid=p.querySelector('.device-grid'),card=grid.querySelector('.device-compact-card'),copies=Array.from({length:8},()=>card.cloneNode(true));grid.append(...copies);p.scrollTop=250;const ok=getComputedStyle(p).scrollbarWidth==='none'&&p.scrollTop>0&&Math.abs(h.getBoundingClientRect().top-before)<1&&!Array.from(p.querySelectorAll('h2')).some(x=>x.textContent==='搜狗录音笔 E1');copies.forEach(x=>x.remove());p.scrollTop=0;return ok})()"),'mobile devices full header remains fixed and redundant heading removed');
 await click('.mobile-nav [data-nav=library]');
 await click('[data-filter=fav]');await wait(()=>exists('.record'),'favorites now within the library');
 await click('.record');
 await wait(()=>evaluate('document.querySelector(".library-layout")?.classList.contains("mobile-detail")'),'mobile detail');
 assert(await evaluate("(()=>{const p=document.querySelector('.main'),probe=document.createElement('div');probe.style.cssText='height:70vh;min-height:70vh;flex-shrink:0';document.querySelector('.detail-panel').append(probe);p.scrollTop=160;const ok=getComputedStyle(p).scrollbarWidth==='none'&&p.scrollTop>0;probe.remove();p.scrollTop=0;return ok})()"),'mobile detail scrolls while scrollbar stays invisible');
 assert(await evaluate("(()=>{const h=document.querySelector('.mobile-header.detail-header'),b=[...h.querySelectorAll('.mobile-detail-actions button')];return b.map(x=>x.dataset.act).join(',')==='back,favorite,download,menu'&&b.every(x=>!x.textContent.trim().length)&&!document.querySelector('.detail-panel .detail-top')})()"),'mobile detail has exactly four fixed header icon actions');
 assert(await evaluate(`(async()=>{
   const touch=(target,type,x,y)=>target.dispatchEvent(new PointerEvent(type,{bubbles:true,cancelable:true,isPrimary:true,pointerType:'touch',pointerId:8,clientX:x,clientY:y}));
   const swipe=async(dx,dy,expected,target=document.querySelector('.detail-tab-content'),check=false)=>{
     const prev=state.detailTab;touch(target,'pointerdown',200,350);touch(target,'pointermove',200+dx/2,350+dy/2);
     if(check&&(!tabSwipe?.preview?.isConnected||Math.abs(tabSwipe.offset-dx/2)>1||state.detailTab!==prev))return false;
     touch(target,'pointerup',200+dx,350+dy);await new Promise(r=>setTimeout(r,290));
     return state.detailTab===expected&&state.mobileDetail&&!document.querySelector('.swipe-preview-host')&&!tabSwipe;
   };
   return await swipe(-140,2,'transcript',undefined,true)&&await swipe(-140,2,'file',undefined,true)&&await swipe(-140,2,'file')&&await swipe(0,110,'file')&&await swipe(140,2,'transcript',undefined,true)&&await swipe(140,2,'transcript',document.querySelector('.player'))&&await swipe(140,2,'summary',undefined,true)&&await swipe(20,2,'summary');
 })()`),'mobile detail previews follow finger and preserve bounded tabs and player interaction');
 // Render a completed summary using synthetic in-memory text (no AI request).
 assert(await evaluate(`(()=>{const r=selected(),previous=r.processing;try{
   r.processing={...previous,jobs:[...(previous?.jobs||[]).filter(j=>j.kind!=='summary'),{kind:'summary',state:'done',template:cloudTemplateFor(r).serverID,result:'测试总结'}]};
   render(true);
   const h=document.querySelector('.summary-head'),left=h.firstElementChild.getBoundingClientRect(),controls=h.querySelector('.summary-controls'),format=controls.querySelector('.summary-format').getBoundingClientRect(),actions=controls.querySelector('.summary-control-actions').getBoundingClientRect();
   return left.right<=format.left+1&&left.right<=actions.left+1&&format.bottom<=actions.top&&Math.abs(format.right-actions.right)<2&&actions.right<=h.getBoundingClientRect().right+1;
 }finally{r.processing=previous;render(true)}})()`),'summary format and action controls occupy two rows on the right of the heading');
 await click('.mobile-header [data-act=menu]');await wait(()=>exists('.mobile-header .action-menu'),'detail more menu stays attached to fixed header');await click('.mobile-header [data-act=menu]');

 await click('[data-act=back]');await wait(()=>evaluate('!document.querySelector(".library-layout")?.classList.contains("mobile-detail")'),'mobile back');
 await click('.mobile-nav [data-nav=settings]');
 await waitText('服务器与账号');
 assert(await evaluate("(()=>{const p=document.querySelector('.settings-scroll'),h=document.querySelector('.settings-heading'),before=h.getBoundingClientRect().top;p.scrollTop=250;const ok=getComputedStyle(p).scrollbarWidth==='none'&&p.scrollTop>0&&Math.abs(h.getBoundingClientRect().top-before)<1&&document.querySelector('.main').scrollTop===0;p.scrollTop=0;return ok})()"),'mobile settings full header remains fixed');
 await evaluate("window.dispatchEvent(new Event('appinstalled'));true");
 await wait(()=>evaluate("document.querySelector('.settings-app-actions [data-act=install]')?.textContent.includes('已安装')&&document.querySelector('.settings-app-actions [data-act=install]').disabled"),'installed status');
 // The static shell opens without a browser-local recording database. An existing valid HTTP-only
 // session is recovered after network reconnection; no recording content is persisted for offline use.
 await wait(()=>evaluate('!!navigator.serviceWorker.controller'),'active PWA shell',30000);
 await cdp('Network.enable');
 await cdp('Network.emulateNetworkConditions',{offline:true,latency:0,downloadThroughput:0,uploadThroughput:0});
 try{
  await cdp('Page.reload');
  await wait(()=>exists('#loginForm'),'offline cached shell');
  await waitText('当前离线，联网后将自动尝试恢复登录');
  assert(!(await exists('#localOnly'))&&!(await contains('集成测试录音')),'offline shell does not expose private cached records');
 }finally{
  await cdp('Network.emulateNetworkConditions',{offline:false,latency:0,downloadThroughput:-1,uploadThroughput:-1});
 }
 await waitText('集成测试录音');
 await click('.mobile-nav [data-nav=settings]');
 await waitText('服务器与账号');
  await click('[data-act=logout]');await wait(()=>exists('#loginForm'),'logout');
 assert(await evaluate("document.documentElement.scrollHeight<=innerHeight+1&&document.querySelector('#app').scrollHeight<=document.querySelector('#app').clientHeight+1"),'mobile login needlessly scrolls');
 assert(!(await contains('集成测试录音')),'cloud record retained after logout');
 // Session and private data must not be persisted in browser storage.
 const stored=await evaluate('JSON.stringify(localStorage)');
 assert(!stored.includes('集成测试录音')&&!stored.includes('人工修订测试')&&!stored.includes('csrf_token'));
 const cached=await evaluate('(async()=>{const keys=await caches.keys();const urls=[];for(const k of keys){for(const r of await (await caches.open(k)).keys())urls.push(r.url)}return urls})()');
 assert(!cached.some(x=>/\/v[123]\//.test(x)));
 assert.deepEqual(exceptions,[]);
 console.log('PASS: Chromium HTTPS login, server recording, audio playback metadata, favorites, annotated transcript, template picker, category, device storage, readonly server address, mobile back, logout and private cache boundary');
 if(webOrigin){
  assert.match(webOrigin,/^https:\/\/127\.0\.0\.1:\d+$/);
  await cdp('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:2,mobile:true});
  await cdp('Page.navigate',{url:webOrigin+'/'});
  await wait(()=>exists('#next'),'fresh setup environment');
  assert(await evaluate("document.querySelector('link[rel=icon]').getAttribute('href')==='/icon-192.png'"));
  assert(await evaluate("(async()=>{const r=await fetch('/icon-192.png');return r.ok&&r.headers.get('content-type')==='image/png'})()"));
  await click('#next');await input('#username','admin');await input('#password','BrowserTest123!');await input('#confirm','BrowserTest123!');
  await evaluate('document.querySelector("#admin-form").requestSubmit();true');
  await wait(()=>exists('#provider-skip'),'storage choices');
  assert.equal(await evaluate('document.querySelectorAll("input[name=provider-storage-mode]").length'),2);
  assert(await exists('#local-asr-notice'));
  assert(!(await exists('#original-recover')));
  await click('input[name=provider-storage-mode][value=cloud]');await wait(()=>exists('#provider-access'),'cloud credentials visible');
  assert(!(await exists('#local-asr-notice')));
  await click('input[name=provider-storage-mode][value=local]');await wait(()=>contains('录音保存目录'),'local storage explanation');
  assert(await exists('#local-asr-notice'));
  assert(!(await exists('#provider-access')));
  await click('#provider-skip');await wait(()=>exists('#provider-api-key'),'AI setup');
  await click('#provider-skip');await wait(()=>exists('a[href="/"]'),'installation complete');
  await click('a[href="/"]');await wait(()=>exists('.mobile-nav [data-nav=settings]'),'PWA after installation');
  await click('.mobile-nav [data-nav=settings]');await wait(()=>exists('[data-act=configure-providers]'),'in-page provider button');
  // The server-backed switch defaults to MP3-only. Disabling requires
  // confirmation; re-enabling is direct.
  const syncPolicySwitch='[data-act=record-sync-policy]';
  assert(await evaluate("(()=>{const b=document.querySelector('[data-act=record-sync-policy]'),a=document.querySelector('[data-toggle=autoSync]');return b.getAttribute('role')==='switch'&&b.getAttribute('aria-checked')==='true'&&a.closest('.info-row').nextElementSibling===b.closest('.info-row')})()"));
  assert(!(await contains('仅 Wi-Fi 同步'))&&!(await contains('设置录音同步'))&&!(await evaluate("[...document.querySelectorAll('.settings-section h2')].some(h=>h.textContent==='录音同步')")));
  await click(syncPolicySwitch);
  await waitText('确定同时同步 WAV 原始录音？');
  assert(await evaluate("(()=>{const b=document.querySelector('[data-act=record-sync-policy]'),keep=dialog.querySelector('[data-cancel]'),off=dialog.querySelector('[type=submit]');return b.getAttribute('aria-label')==='快速同步'&&dialog.innerText.includes('关闭「快速同步」后')&&!dialog.innerText.includes('仅同步降噪音频')&&off.textContent==='确认关闭'&&off.classList.contains('secondary')&&keep.textContent==='保持开启'&&keep.classList.contains('primary')&&off.nextElementSibling===keep&&off.getBoundingClientRect().right<=keep.getBoundingClientRect().left&&document.activeElement===keep})()"),'quick sync rename and recommended keep-on button on the right');
  assert(await evaluate("(async()=>dialog.open&&document.querySelector('[data-act=record-sync-policy]').getAttribute('aria-checked')==='true'&&(await apiCall('/v1/admin/settings/providers')).backup_original===false)()"));
  await click('dialog [data-cancel]');
  await wait(()=>evaluate('!dialog.open&&!history.state?.modal'),'cancel WAV confirmation');
  assert(await evaluate("(async()=>document.querySelector('[data-act=record-sync-policy]').getAttribute('aria-checked')==='true'&&(await apiCall('/v1/admin/settings/providers')).backup_original===false)()"));
  await click(syncPolicySwitch);await waitText('确定同时同步 WAV 原始录音？');
  await submit();
  await wait(()=>evaluate("!dialog.open&&!history.state?.modal&&document.querySelector('[data-act=record-sync-policy]')?.getAttribute('aria-checked')==='false'&&!document.querySelector('[data-act=record-sync-policy]').disabled"),'enable original WAV on server after confirmation');
  assert(await evaluate("(async()=>!dialog.open&&(await apiCall('/v1/admin/settings/providers')).backup_original===true)()"));
  await click('.mobile-nav [data-nav=library]');await click('.mobile-nav [data-nav=settings]');
  assert(await evaluate("document.querySelector('[data-act=record-sync-policy]').getAttribute('aria-checked')==='false'"));
  await click(syncPolicySwitch);
  assert(await evaluate('!dialog.open'));
  await wait(()=>evaluate("document.querySelector('[data-act=record-sync-policy]')?.getAttribute('aria-checked')==='true'&&!document.querySelector('[data-act=record-sync-policy]').disabled"),'restore MP3-only policy');
  assert(await evaluate("(async()=>!dialog.open&&(await apiCall('/v1/admin/settings/providers')).backup_original===false)()"));
  await click('[data-act=configure-providers]');await wait(()=>exists('dialog[open] #provider-panel'),'inline provider dialog');
  assert(await evaluate("location.pathname==='/'"));
  await click('[data-provider-tab=ai]');await wait(()=>exists('#provider-api-key'),'AI service in settings');
  await click('[data-provider-tab=storage]');await wait(()=>exists('#provider-test'),'storage settings');
  await click('#provider-test');await waitText('存储检测通过。尚未保存配置。');
  await click('#provider-save');await waitText('存储配置已保存。');
  assert(await evaluate('document.querySelector("input[name=provider-storage-mode][value=cloud]").disabled'));
  await click('dialog .dialog-actions [type=submit]');await wait(()=>evaluate('!document.querySelector("dialog").open&&!history.state?.modal'),'provider dialog close');
  assert(await evaluate("location.pathname==='/'&&state.page==='settings'"));
  await click('[data-act=configure-providers]');await wait(()=>exists('dialog[open] #provider-panel'),'reopen local storage settings');
  assert(await evaluate('document.querySelector("input[name=provider-storage-mode][value=local]").checked'));
  assert(await contains('已连接'));
  assert(await exists('#local-asr-notice'));
  // Mock only the provider-model endpoint for this UI regression. Go tests
  // exercise the real authenticated handler with a synthetic provider catalogue.
  await evaluate(`(()=>{
   const original=window.fetch.bind(window);
   window.syntheticModelSaves=[];
   window.fetch=async(path,opts)=>{
    if(path==='/v1/admin/settings/providers'&&opts?.method==='POST'){
     const body=JSON.parse(opts.body);
     if(body.action==='ai_models')return new Response(JSON.stringify({chat:['test/proofread','test/summary','test/other'],asr:['XingChenAGI/XingChenASR-Diarize-V3.0']}),{status:200,headers:{'Content-Type':'application/json'}});
     if(body.action==='ai_save'){
      syntheticModelSaves.push({asr:body.asr,text_model:body.text_model,consent:body.consent});
      return new Response(JSON.stringify({...providerSettings,ai_configured:true,asr:body.asr,text_model:body.text_model,proofread:body.text_model,summary:body.text_model}),{status:200,headers:{'Content-Type':'application/json'}});
     }
    }
    return original(path,opts);
   };
   return true;
  })()`);
  await click('[data-provider-tab=ai]');await wait(()=>exists('#provider-api-key'),'AI settings');
  await input('#provider-api-key','synthetic-browser-key');await click('#provider-load');
  await wait(()=>exists('#provider-text-group'),'AI model catalogue');
  assert.equal(await evaluate("document.querySelectorAll('#provider-model-fields fieldset').length"),2);
  await click('#provider-consent');
  await click('#provider-save');await waitText('请选择文本处理模型');
  assert(await evaluate("document.querySelector('#provider-text-group').classList.contains('provider-missing')"));
  assert.equal(await evaluate('syntheticModelSaves.length'),0);
  await click('input[name=provider-text][value="test/proofread"]');
  await input('#provider-text-group .provider-search','other');
  assert(await evaluate("document.querySelector('#provider-text-group .provider-choice').textContent.includes('test/proofread')"));
  await click('#provider-save');await waitText('AI 服务配置已保存。');
  assert.deepEqual(await evaluate('syntheticModelSaves'),[{asr:'tencent/16k_zh',text_model:'test/proofread',consent:true}]);
  assert(await contains('当前已保存的模型'));
  assert.deepEqual(exceptions,[]);
  console.log('PASS: fresh web installation favicon, local/cloud selection, skip, settings dialog, local preflight and persistence (no real cloud credentials)');
 }

}catch(e){try{console.error('Synthetic browser diagnostic:',await evaluate('JSON.stringify({text:document.body.innerText.slice(0,2500),page:typeof state!=="undefined"?state.page:null,tab:typeof state!=="undefined"?state.detailTab:null,detailError:typeof selected==="function"?selected()?.detailError:null,processing:typeof selected==="function"?selected()?.processing?.transcript_revision:null,transcript:typeof selected==="function"?selected()?.transcript?.source:null})'));console.error('Browser exceptions:',exceptions)}catch{}throw e}finally{
 // Let Chromium flush and release its private test profile before the shell removes it.
 if(ws?.readyState===WebSocket.OPEN){
  try{ws.send(JSON.stringify({id:++serial,method:'Browser.close'}))}catch{}
 }
 async function exitedWithin(ms){
  if(proc.exitCode!==null||proc.signalCode!==null)return true;
  return new Promise(resolve=>{
   const done=()=>{clearTimeout(timer);resolve(true)};
   const timer=setTimeout(()=>{proc.removeListener('exit',done);resolve(false)},ms);
   proc.once('exit',done);
  });
 }
 if(!(await exitedWithin(3000))){
  proc.kill('SIGTERM');
  if(!(await exitedWithin(3000))){
   proc.kill('SIGKILL');
   if(!(await exitedWithin(3000)))throw Error('Chromium failed to exit');
  }
 }
 if(ws)ws.close();
}

