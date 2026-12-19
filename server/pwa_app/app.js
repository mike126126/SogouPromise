'use strict';
const icons = {
sparkles:'<path d="m12 3 2.5 6.5L21 12l-6.5 2.5L12 21l-2.5-6.5L3 12l6.5-2.5Z M19 2v4m-2-2h4"/>',
layout:'<rect x="3" y="3" width="18" height="18" rx="3"/><path d="M3 10h18M10 10v11M6 6h4"/>',
people:'<circle cx="9" cy="8" r="3"/><path d="M3 20v-2a6 6 0 0 1 12 0v2M16 5a3 3 0 0 1 0 6m1 3a5 5 0 0 1 4 5v1"/>',
handshake:'<path d="m3 7 5-3 4 3 4-3 5 3-2 9-5 4-8-4zM8 4l5 6-3 3-3-2m5 2 4 4m-7-2 4 4"/>',
guide:'<path d="M3 4h18v12H3zM8 21l4-5 4 5M7 8h10m-10 4h6"/>',
lightbulb:'<path d="M8 17v-2a6 6 0 1 1 8 0v2zM9 20h6M12 2v1M3 6l2 1m16-1-2 1"/>',
board:'<path d="M3 4h18v14H3zM12 18v4M7 9h10m-10 4h6"/>',
heart:'<path d="M12 21 4 13a5 5 0 0 1 8-6 5 5 0 0 1 8 6z"/>',
history:'<path d="M4 8a9 9 0 1 1 0 8M4 3v5h5m3-2v6l4 2"/>',
medical:'<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M12 8v8m-4-4h8"/>',
meeting:'<rect x="4" y="5" width="16" height="14" rx="3"/><path d="M8 9h8m-8 4h8m-8 3h4"/>',
book:'<path d="M3 5h6a3 3 0 0 1 3 3v13a5 5 0 0 0-4-2H3zM21 5h-6a3 3 0 0 0-3 3v13a5 5 0 0 1 4-2h5z"/>',

transcript:'<path d="M6 4h12a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-5l-4 4v-4H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2Z M8 8h8 M8 12h6"/>',
copy:'<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>',
install:'<path d="M12 3v12m-5-5 5 5 5-5M4 17v3h16v-3"/>',
share:'<path d="M12 15V3m-4 4 4-4 4 4M5 12v9h14v-9"/>',
phone:'<rect x="6" y="2" width="12" height="20" rx="3"/><path d="M10 18h4"/>',
cloud:'<path d="M6 18h12a4 4 0 0 0 .4-8A6 6 0 0 0 7 9a4.5 4.5 0 0 0-1 9Z"/>',
wave:'<path d="M3 10v4M7.5 6v12M12 3v18M16.5 6v12M21 10v4"/>',
library:'<rect x="4" y="3" width="16" height="18" rx="3"/><path d="M8 8h8M8 12h5M8 16h8"/>',
star:'<path d="m12 3 2.8 5.7 6.2.9-4.5 4.4 1 6.2-5.5-2.9-5.5 2.9 1-6.2L3 9.6l6.2-.9L12 3Z"/>',
device:'<rect x="7" y="2.5" width="10" height="19" rx="2.7"/><rect x="9.5" y="5" width="5" height="6" rx=".7"/><circle cx="12" cy="16.5" r="1.5"/>',
settings:'<path d="M12 2.7 14 5.5l3.2.2 1.3 2.8-.9 2.5.9 2.5-1.3 2.8-3.2.2-2 2.8-2-2.8-3.2-.2-1.3-2.8.9-2.5-.9-2.5 1.3-2.8 3.2-.2z" transform="translate(0 1)"/><circle cx="12" cy="12" r="3"/>',
search:'<circle cx="10.5" cy="10.5" r="6.5"/><path d="m16 16 4 4"/>',
plus:'<path d="M12 5v14M5 12h14"/>',
upload:'<path d="M12 16V4M7 9l5-5 5 5M4 16v3a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-3"/>',
download:'<path d="M12 4v12M7 11l5 5 5-5M4 16v3a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-3"/>',
chevron:'<path d="m9 6 6 6-6 6"/>',
down:'<path d="m7 10 5 5 5-5"/>',
back:'<path d="m14 5-7 7 7 7"/>',
clock:'<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
calendar:'<rect x="3" y="5" width="18" height="16" rx="3"/><path d="M7 3v4m10-4v4M3 10h18"/>',
more:'<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>',
check:'<path d="m5 12 4 4L19 6"/>',
checkcircle:'<circle cx="12" cy="12" r="9"/><path d="m8 12 3 3 5-6"/>',
play:'<path d="M8 4.8v14.4a.8.8 0 0 0 1.2.7l11-7.2a.8.8 0 0 0 0-1.4L9.2 4.1a.8.8 0 0 0-1.2.7Z"/>',
pause:'<rect x="7" y="5" width="4" height="14" rx="1"/><rect x="14" y="5" width="4" height="14" rx="1"/>',
skipback:'<path d="M4 9a8.5 8.5 0 1 1-.2 5M4 3v6h6"/><path d="M10 11v5m-1-4 1-1m4 0h2v2h-2v3h2"/>',
skipforward:'<path d="M20 9a8.5 8.5 0 1 0 .2 5M20 3v6h-6"/><path d="M9 11v5m-1-4 1-1m4 0h2v2h-2v3h2"/>',
edit:'<path d="m13 6 5 5M4 20l4.5-1 11-11a2 2 0 0 0-4-4l-11 11L4 20Z"/>',
trash:'<path d="M3 6h18M9 6V3h6v3m4 0-1 15H6L5 6m5 4v7m4-7v7"/>',
refresh:'<path d="M20 7v5h-5M4 17v-5h5M6 7a8 8 0 0 1 12-1l2 3M4 15l2 3a8 8 0 0 0 12-1"/>',
link:'<path d="m10 14 4-4M8 16l-2 2a4 4 0 0 1-6-6l5-5a4 4 0 0 1 6 0m2 1 2-2a4 4 0 0 1 6 6l-5 5a4 4 0 0 1-6 0" transform="translate(1 0) scale(.92)"/>',
info:'<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-9v.2"/>',
server:'<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.1M7 16.5h.1m4-9h6m-6 9h6"/>',
shield:'<path d="m12 3 8 3v5c0 5-3 8-8 10-5-2-8-5-8-10V6z"/><path d="m8.5 12 2.5 2.5 4.5-5"/>',
folder:'<path d="M3 7a2 2 0 0 1 2-2h5l2 3h7a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/>',
sort:'<path d="M4 7h16M7 12h10M10 17h4"/>',
close:'<path d="M6 6l12 12M18 6 6 18"/>',
file:'<path d="M6 3h8l4 4v14H6zM14 3v5h4M9 12h6m-6 4h6"/>'
};
function icon(name, cls=''){return '<svg class="icon '+cls+'" viewBox="0 0 24 24" aria-hidden="true">'+(icons[name]||icons.wave)+'</svg>'}
const esc=s=>String(s).replace(/[&<>"']/g,x=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[x]));
let records=[];
const PWA=window.PromisePWA; const VERSION='0.15.8';
let state={page:'library',filter:'all',search:'',sort:'new',selection:null,mobileDetail:false,playing:false,seconds:0,speed:1,menu:false,bound:false,autoSync:true,activePlayback:false,detailTab:'summary',speakerFilter:''};
let audio=new Audio(), currentAudioId=null, toastTimer=null, sortMenu=null, mobileListScroll=0;
const app=document.querySelector('#app'), dialog=document.querySelector('#dialog');
const isMobile=()=>window.matchMedia('(max-width: 800px)').matches;
const listScrollPane=()=>document.querySelector(isMobile()?'.list-body':'#recordList');
const selected=()=>records.find(r=>r.id===state.selection);
const fmt=n=>{n=Math.max(0,Math.floor(n||0));let h=Math.floor(n/3600),m=Math.floor(n/60)%60,s=n%60;return (h?h+':':'')+String(m).padStart(2,'0')+':'+String(s).padStart(2,'0')};
const dt=d=>d.replaceAll('-','.');
function toast(msg){const t=document.querySelector('#toast');t.textContent=msg;t.classList.add('show');clearTimeout(toastTimer);toastTimer=setTimeout(()=>t.classList.remove('show'),2700)}
function brand(){return '<div class="brand"><div class="brand-mark"><img src="logo.webp" alt=""></div><div class="brand-text"><strong>搜狗之约</strong><small>SOGOU PROMISE</small></div></div>'}
const navigation=[['library','library','录音库'],['images','file','图片文档'],['devices','device','设备管理'],['settings','settings','设置']];
const recordingFilters=[['all','全部'],['device','设备录音'],['local','云端导入'],['fav','收藏']];
const recordingDetailTabs=[['summary','智能总结'],['transcript','逐字稿校对'],['file','文件信息']];
function navButton(p,ic,label){return '<button class="nav-button '+(state.page===p?'active':'')+'" data-nav="'+p+'" title="'+label+'">'+icon(ic)+'<span class="nav-label">'+label+'</span>'+(p==='library'?'<span class="nav-count">'+records.length+'</span>':p==='favorites'?'<span class="nav-count">'+records.filter(r=>r.fav).length+'</span>':'')+'</button>'}
// Model is per-device server metadata. Legacy servers lack a model field.
function recorderModel(d){const m=d?.model;return m===undefined||m===null||m===''?'E1':['E1','E2','S1'].includes(m)?m:''}
function recorderLabel(d){const m=recorderModel(d);return m?'搜狗 '+m:'搜狗录音笔'}
function recorderImage(d,cls,w,h){
 const model=recorderModel(d),photo=model==='E1'?'device-e1.webp':model==='E2'?'device-e2.webp':'';
 if(photo)return '<img class="'+cls+'" src="'+photo+'" alt="'+esc(recorderLabel(d))+'" width="'+w+'" height="'+h+'">';
 // Models without an available product image use a neutral device icon.
 return '<span class="'+cls+' recorder-generic" role="img" aria-label="'+esc(recorderLabel(d))+'">'+icon('device')+'</span>';
}
function boundRecorderDevices(){return remoteDevices.filter(d=>!d.revoked).slice(0,3)}
function sidebarDevices(){
 const devices=boundRecorderDevices();
 return '<div class="device-mini" aria-label="绑定设备">'+(devices.length?devices.map(d=>'<div class="device-preview">'+recorderImage(d,'device-preview-photo',166,437)+'<div class="device-preview-info"><strong>'+esc(recorderLabel(d))+'</strong><span class="device-sub"><span class="status-dot"></span>已绑定</span></div></div>').join(''):'<div class="device-preview-empty"><strong>未绑定设备</strong><span class="device-sub">绑定后可同步录音</span></div>')+'</div>'
}
function sidebar(){return '<aside class="sidebar">'+brand()+'<div class="section-caption">资料库</div>'+navButton(...navigation[0])+navButton(...navigation[1])+'<div class="section-caption">工作台</div>'+navButton(...navigation[2])+navButton(...navigation[3])+'<div class="sidebar-bottom">'+sidebarDevices()+'<div class="sidebar-foot">个人开源项目<br>版本 '+VERSION+'<br><button data-act="install" '+(PWA.installed?'disabled aria-disabled="true"':'')+'>'+icon('install')+(PWA.installed?'已安装':'安装应用')+'</button></div></div></aside>'}
function connectionLabel(){return !session?'未登录':remoteFailure?'连接异常':PWA.online?'在线':'离线模式'}
function statusMarkup(){if(session&&PWA.online&&PWA.installed&&!remoteFailure)return '';return '<span class="pill '+(!PWA.online?'off':'')+'"><i class="status-dot"></i>'+connectionLabel()+'</span>'}
function topbar(){let name=navigation.find(n=>n[0]===state.page)?.[2]||'录音库',library=['library','favorites'].includes(state.page);return '<header class="topbar '+(library?'library-topbar':'')+'">'+(library?'<div class="compact-title"><h1>'+name+'</h1><span>'+records.filter(r=>state.page!=='favorites'||r.fav).length+' 条录音</span></div>':'<div class="breadcrumbs"><span>工作台</span>'+icon('chevron','tiny')+'<span class="current">'+name+'</span></div>')+'<div class="topbar-right"><div class="server-status">'+statusMarkup()+'</div>'+(library?'<button class="primary" data-act="import">'+icon('upload')+'导入录音</button>':'')+'</div></header>'}
function mobileHeader(){const r=state.mobileDetail&&isMobile()?selected():null;return '<header class="mobile-header'+(r?' detail-header':'')+'">'+brand()+(r?'<div class="mobile-detail-actions"><button class="icon-button plain" data-act="back" aria-label="返回录音库" title="返回录音库">'+icon('back')+'</button>'+detailActionButtons(r)+'</div>'+detailActionMenu(r):'')+'</header>'}
function mobileNav(){return '<nav class="mobile-nav" aria-label="主要导航" style="--nav-index:'+navIndex(state.page)+'"><span class="mobile-nav-indicator" aria-hidden="true"></span>'+navigation.map(([p,ic,label])=>'<button class="'+(state.page===p?'active':'')+'"'+(state.page===p?' aria-current="page"':'')+' data-nav="'+p+'"><span class="mobile-icon">'+icon(ic)+'</span><span>'+label.replace('我的','').replace('管理','')+'</span></button>').join('')+'</nav><button class="mobile-import" data-act="import" aria-label="导入录音">'+icon('upload')+'</button>'}
function intro(title,subtitle,action=''){return '<div class="intro"><div><div class="eyebrow">SOGOU PROMISE</div><h1>'+title+'</h1><p>'+subtitle+'</p></div>'+action+'</div>'}
function filtered(filter=state.filter,search=state.search){const q=search.trim().toLowerCase();let a=records.filter(r=>(filter!=='fav'||r.fav)&&(filter!=='device'||r.remote?.source!=='import')&&(filter!=='local'||r.remote?.source==='import')&&(!q||(remoteSearchQuery===q&&remoteSearchIDs.has(r.id))));return a.sort((x,y)=>{if(['long','short'].includes(state.sort)){const dx=x.duration>0,dy=y.duration>0;if(dx!==dy)return dy?1:-1;if(dx&&x.duration!==y.duration)return state.sort==='long'?y.duration-x.duration:x.duration-y.duration}return state.sort==='old'?(x.date+x.time).localeCompare(y.date+y.time):(y.date+y.time).localeCompare(x.date+x.time)})}
function stageBadge(stage,status,complete=false){
 const active=['queued','running','retry'].includes(status);
 const text=active?stage+'中':complete||status==='done'?'已'+stage:status==='blocked'?stage+'受阻':'未'+stage;
 const hint=({queued:'已排队，等待'+stage,running:'正在'+stage,retry:'等待自动重试'+stage})[status];
 return '<span class="record-transcript-status'+(active?' is-active':complete||status==='done'?' is-complete':'')+'"'+(hint?' title="'+hint+'" aria-label="'+hint+'"':'')+'>'+text+'</span>';
}
function transcriptBadges(r){
 if(r.asrState==='no_speech')return '<span class="record-transcript-status">无说话内容</span>';
 return stageBadge('转写',r.asrState,r.asrState==='done'||!r.asrState&&!!r.transcript?.segments?.length)
  +stageBadge('校对',r.proofState,r.proofState==='done'||r.transcript?.status==='reviewed')
  +stageBadge('总结',r.summaryState,!!r.summaryDoneState);
}
function dateLabel(date){return /^\d{4}-\d{2}-\d{2}$/.test(date)?date.slice(5).replace('-','月')+'日':'未知日期'}
function recordList(filter=state.filter,search=state.search,preview=false){let a=filtered(filter,search);if(!a.length)return '<div class="empty-state"><div class="empty-symbol">'+icon('search')+'</div><strong>没有找到录音</strong><span>'+esc(remoteFailure|| (remoteLoading?'正在加载服务器录音…':'试试其他关键词或筛选条件。'))+'</span></div>';
let last='', out='';for(const r of (preview?a.slice(0,40):a)){if(['long','short'].includes(state.sort)){if(!last){out+='<div class="date-heading">按录音时长排序</div>';last='long'}}else if(r.date!==last){last=r.date;out+='<div class="date-heading"><span>'+dateLabel(r.date)+'</span><span>'+a.filter(x=>x.date===r.date).length+' 条</span></div>'}
out+='<button class="record '+(state.selection===r.id?'selected':'')+'" data-record="'+r.id+'" aria-label="'+esc(r.title)+'"><span class="record-icon">'+icon('wave')+'</span><span class="record-main"><span class="record-heading"><span class="record-title">'+esc(r.title)+'</span><span class="record-end">'+(r.fav?icon('star','star on'):icon('checkcircle'))+'<span>'+(r.remote&&!r.durationKnown?'--:--':fmt(r.duration))+'</span></span></span><span class="record-meta"><span class="record-meta-info"><span>'+esc(r.time)+'</span><i class="mini-dot"></i><span>'+esc(r.device)+'</span><i class="mini-dot"></i><span>'+esc(r.format)+'</span></span>'+transcriptBadges(r)+'</span></span></button>'}
return out}
function listPanel(filter=state.filter,search=state.search,preview=false){return '<section class="panel list-panel"><div class="list-head"><div class="list-toolbar"><label class="search">'+icon('search')+'<input id="searchBox" type="search" placeholder="搜索录音" aria-label="搜索录音" value="'+esc(search)+'"></label></div><div class="list-filter">'+recordingFilters.map(([id,l])=>'<button class="filter '+(filter===id?'active':'')+'" data-filter="'+id+'">'+l+'</button>').join('')+'<button class="sort" data-act="sort">'+({'new':'最新','old':'最早','long':'最长','short':'最短'}[state.sort])+icon('down','tiny')+'</button></div></div><div class="list-body">'+listBodyMarkup(filter,search,preview)+'</div></section>'}
function listBodyMarkup(filter=state.filter,search=state.search,preview=false){return '<div class="list-scroll" id="recordList">'+recordList(filter,search,preview)+'</div><div class="list-foot"><span id="listCount">共 '+filtered(filter,search).length+' 条录音</span><span>云端录音</span></div>'}
function waveBars(r){let a='';for(let i=0;i<82;i++){let h=13+Math.abs(Math.sin(i*.84+String(r.id).split('').reduce((n,c)=>n+c.charCodeAt(0),0)*.3)*Math.cos(i*.19))*40+Math.abs(Math.sin(i*1.92))*28;h=Math.min(90,h*(.75+.25*Math.sin(i*.11+1)));a+='<span class="bar '+(i/82<state.seconds/Math.max(r.duration,1)?'played':'')+'" style="--h:'+h.toFixed(1)+'%"></span>'}return a}
function detailActionMenu(r){return state.menu?'<div class="action-menu" role="menu"><button data-act="rename">'+icon('edit')+'重命名</button>'+(r.remote?'<button data-act="category">'+icon('folder')+'分类</button>'+(r.remote.source==='import'?'':'<button data-act="restore">'+icon('download')+'恢复至录音笔</button>'):'')+'<button data-act="download">'+icon('download')+'下载原音</button><button data-act="share">'+icon('share')+'分享音频</button><button class="danger" data-act="delete">'+icon('trash')+'删除录音</button></div>':''}
function detailActionButtons(r){return '<button class="icon-button plain" data-act="favorite" title="'+(r.fav?'取消收藏':'收藏')+'" aria-label="'+(r.fav?'取消收藏':'收藏')+'">'+icon('star',r.fav?'star on':'')+'</button><button class="icon-button plain" data-act="download" title="下载原音" aria-label="下载原音">'+icon('download')+'</button><button class="icon-button plain" data-act="menu" title="更多操作" aria-label="更多操作">'+icon('more')+'</button>'}
function detail(r){if(!r)return '<section class="panel detail-panel"><div class="empty-state" style="height:100%"><div class="empty-symbol">'+icon('wave')+'</div><strong>选择一条录音</strong><span>在这里播放录音并查看文件详情。</span></div></section>';
const mobile=state.mobileDetail&&isMobile();
return '<section class="panel detail-panel">'+(mobile?'':'<div class="detail-top"><span class="label-caps">录音详情</span><div class="detail-actions">'+detailActionButtons(r)+'</div></div>'+detailActionMenu(r))+'<h2 class="detail-heading">'+esc(r.title)+'</h2>'+(r.originalTitle&&r.originalTitle!==r.title?'<p class="record-original">'+esc(r.originalTitle)+'</p>':'')+'<div class="detail-meta"><span>'+icon('calendar') +esc(dt(r.date))+' '+esc(r.time)+'</span><span>'+icon('device')+esc(r.device)+'</span><span>'+icon('clock')+(r.remote&&!r.durationKnown?'--:--':fmt(r.duration))+'</span></div><div class="player"><div class="audio-label"><span>音频播放</span><span class="tag">'+(r.url?'服务器音频 · 示意波形':'音频尚未验证')+'</span></div><div class="waveform" id="waveform" role="slider" tabindex="0" aria-label="播放进度" aria-valuemin="0" aria-valuemax="'+r.duration+'" aria-valuenow="'+Math.floor(state.seconds)+'">'+waveBars(r)+'<span class="playhead" id="playhead" style="left:'+Math.min(99.8,100*state.seconds/Math.max(1,r.duration))+'%"></span></div><div class="time-line"><strong id="currentTime">'+fmt(state.seconds)+'</strong><span>'+(r.remote&&!r.durationKnown?'--:--':fmt(r.duration))+'</span></div><div class="controls"><button class="speed-button" data-act="speed" title="播放速度">'+String(state.speed)+'×</button><button class="control" data-act="rewind" title="后退 15 秒" aria-label="后退 15 秒">'+icon('skipback')+'</button><button class="play-button" data-act="play" id="playBtn" title="'+(state.playing?'暂停':'播放')+'" aria-label="'+(state.playing?'暂停':'播放')+'">'+icon(state.playing?'pause':'play')+'</button><button class="control" data-act="forward" title="前进 15 秒" aria-label="前进 15 秒">'+icon('skipforward')+'</button><button class="control" data-act="download" title="下载原音" aria-label="下载原音">'+icon('download')+'</button></div></div>'+detailTabs(r)+'<div class="detail-tab-content">'+detailTabPanel(r,state.detailTab)+'</div></section>'}

function validateRecordingImages(value,r){
 if(!Array.isArray(value?.items)||value.items.length>1)return null;
 if(!value.items.length)return [];
 const group=value.items[0],id=identity(r);
 if(!group||group.record_id!==id.record_id||!/^[a-f0-9]{64}$/.test(group.document_id)||!Array.isArray(group.pages)||group.pages.length<1||group.pages.length>100||
   !Array.isArray(group.native_marks)||group.native_marks.length!==group.pages.length||
   group.pages.some((p,i)=>p.ordinal!==i||typeof p.relative_path!=='string'||!p.relative_path.endsWith('_rec.jpg'))||
   !['stored','pending'].includes(group.state))return null;
 return value.items;
}
function recordingImageGroup(r){
 const groups=r?.recordImages;
 if(!Array.isArray(groups)||groups.length!==1||!r.remote)return null;
 const group=groups[0],dev=identity(r).device_id;
 return /^[a-f0-9]{32}$/.test(dev)&&/^[a-f0-9]{64}$/.test(group.document_id)?group:null;
}
function recordingImageSeconds(r,g,i){
 if(!g||g.timing_source!=='native_mark_filename_crosscheck'||!Array.isArray(g.offset_ms)||g.offset_ms.length!==g.pages.length)return null;
 const ms=g.offset_ms[i];
 return Number.isSafeInteger(ms)&&ms>=0&&Number.isFinite(r.duration)&&r.duration>0&&ms<=r.duration*1000?ms/1000:null;
}
function recordingImageCard(r,g,i,preview=false,showRaw=true){
 const dev=identity(r).device_id,p=g.pages[i],sec=recordingImageSeconds(r,g,i);
 const url='/v1/admin/images/original?device_id='+encodeURIComponent(dev)+'&amp;document_id='+encodeURIComponent(g.document_id)+'&amp;ordinal='+i;
 const picture=g.state==='stored'&&!preview?'<a href="'+url+'" target="_blank" rel="noopener noreferrer"><img src="'+url+'" alt="录音插图 '+(i+1)+'" loading="lazy" decoding="async"></a>':'<span class="muted">原图'+(preview?'':'待同步')+'</span>';
 const time=sec===null?'时间待核实':'<button class="summary-time" data-act="seek-summary" data-seconds="'+sec+'" title="播放此处音频">约 '+timecode(sec)+'</button>';
 const raw=Array.isArray(g.raw_pages)?g.raw_pages:[];
 return '<figure class="recording-image">'+picture+'<figcaption>插图 '+(i+1)+' · '+time+'</figcaption>'+(showRaw&&typeof raw[i]==='string'?'<pre>'+esc(raw[i])+'</pre>':'')+'</figure>';
}
// Only fully ordered, timed transcript blocks may accept an inline photo.
// Keep unknown, filtered, edited or unplaced photos in the attachment list.
function recordingImagePlacements(r,starts){
 const g=recordingImageGroup(r),out=new Map();
 if(!g||!Array.isArray(starts)||!starts.length||starts.some((x,i)=>!Number.isFinite(x)||x<0||x>r.duration||(i>0&&x<starts[i-1])))return out;
 for(let i=0;i<g.pages.length;i++){
  const sec=recordingImageSeconds(r,g,i);
  if(sec===null||sec<starts[0])continue;
  let k=0;
  for(let j=1;j<starts.length&&starts[j]<=sec;j++)k=j;
  const arr=out.get(k)||[];arr.push(i);out.set(k,arr);
 }
 return out;
}
function recordingTranscriptPlacements(r,preview=false){
 const t=r.transcript;
 if(preview||!t?.segments?.length||Array.isArray(t.draft)||state.speakerFilter)return new Map();
 return recordingImagePlacements(r,t.segments.map(x=>x.start));
}
function recordingChapterParts(raw){
 const blocks=String(raw||'').split(/(?=^##\s)/m).filter(x=>x.trim());
 const times=blocks.map(x=>{
  const m=x.match(/^##\s+\[音频 (\d{2,3}):(\d{2}):(\d{2})\]/);
  return m&&Number(m[2])<60&&Number(m[3])<60?Number(m[1])*3600+Number(m[2])*60+Number(m[3]):null;
 });
 return {blocks,times};
}
function recordingSummaryPlacements(r,preview=false){
 const j=cloudJob(r,'summary',cloudTemplateFor(r).serverID);
 if(preview||r.summaryMarkdown||j?.state!=='done'||![2,3,4,5].includes(j.summary_engine))return new Map();
 const parts=recordingChapterParts(splitSummary(j.result,j.summary_engine).chapters);
 return recordingImagePlacements(r,parts.times);
}
function recordingInlinePictures(r,indices,preview=false,showRaw=true){
 const g=recordingImageGroup(r);
 if(!g||!indices?.length)return '';
 return '<div class="recording-image-grid recording-image-inline">'+indices.map(i=>recordingImageCard(r,g,i,preview,showRaw)).join('')+'</div>';
}
function recordingChapterMarkup(r,raw){
 const j=cloudJob(r,'summary',cloudTemplateFor(r).serverID);
 const duration=[2,3,4,5].includes(j?.summary_engine)?r.duration:null;
 const parts=recordingChapterParts(raw),places=recordingSummaryPlacements(r);
 if(!places.size)return safeMarkdown(raw,duration);
 return parts.blocks.map((block,i)=>safeMarkdown(block,duration)+recordingInlinePictures(r,places.get(i),false,false)).join('');
}
function recordingFusionPanel(r){
 const g=recordingImageGroup(r),f=g?.fusion;
 if(!g)return '';
 if(!f||typeof f.summary!=='string'||!f.summary)return '<section class="recording-images"><h3>图文融合总结</h3><p class="muted">'+esc(g.processing==='blocked'?'图文融合暂未完成，请检查图片识别模型。':'等待录音文字与图片识别完成。')+'</p></section>';
 const source=f.source_mode==='recording_summary'?'录音概要、图片 OCR 与视觉描述':f.source_mode==='no_speech'?'无语音内容、图片 OCR 与视觉描述':'逐字稿、图片 OCR 与视觉描述';
 return '<section class="recording-images recording-fusion"><h3>图文融合总结</h3><p class="muted">来源：'+esc(source)+' · 逐字稿版本 '+esc(f.transcript_revision)+(f.stale?' · 逐字稿已有更新，当前为历史融合结果':'')+'。原模板总结仍保留。</p><div class="recording-image-summary">'+safeMarkdown(f.summary)+'</div></section>';
}
function recordingImagesPanel(r,summary=false,preview=false){
 const g=recordingImageGroup(r);if(!g)return '';
 const placed=new Set([...(summary?recordingSummaryPlacements(r,preview):recordingTranscriptPlacements(r,preview)).values()].flat());
 const cards=g.pages.map((p,i)=>placed.has(i)?'':recordingImageCard(r,g,i,preview,!summary)).join('');
 if(!cards)return '';
 const calibrated=g.timing_source==='native_mark_filename_crosscheck';
 return '<section class="recording-images"><h3>录音插图'+(placed.size?' · 其余图片':'')+'</h3><p class="muted">'+(calibrated?'已交叉核验的原厂时间标记可用于定位；未定位的图片保持原始页序。':'原厂时间标记已保留，暂无法确认位置，按原始页序展示。')+'</p><div class="recording-image-grid">'+cards+'</div></section>';
}
function detailTabPanel(r,tab,preview=false){return tab==='summary'?recordingFusionPanel(r)+summaryPanel(r)+recordingImagesPanel(r,true,preview):tab==='transcript'?transcriptPanel(r,preview)+recordingImagesPanel(r,false,preview):fileInfo(r)}

function fileInfo(r){return cloudFileInfo(r)}
function detailTabs(r){return '<div class="detail-tabs" role="tablist" aria-label="录音详情">'+recordingDetailTabs.map(([id,label])=>{const active=state.detailTab===id;const button='<button class="detail-tab '+(active?'active':'')+'" role="tab" aria-selected="'+active+'" aria-controls="'+id+'-panel" data-detail-tab="'+id+'">'+label+'</button>';return id==='summary'?'<div class="summary-tab-group '+(active?'active':'')+'" role="presentation">'+button+'<button class="summary-dropdown" data-act="choose-template" aria-label="选择总结模板" title="选择总结模板" aria-haspopup="dialog">'+icon('down','tiny')+'</button></div>':button}).join('')+'</div>'}
function transcriptPanel(r,preview=false){
 const t=r.transcript;
 if(!t||(!t.segments?.length&&!t.draft?.length))return cloudTranscriptEmpty(r);
 const editing=Array.isArray(t.draft),items=editing?t.draft:t.segments;
 const photoPlaces=recordingTranscriptPlacements(r,preview);
 const speakers=[...new Set(items.map(speakerName))];const filter=editing?'':state.speakerFilter;if(!preview&&filter&&!speakers.includes(filter))state.speakerFilter='';
 const status=editing?'校对中':t.status==='reviewed'||cloudJob(r,'proofread')?.state==='done'?'校对已完成':'已转写 · '+proofreadStatus(cloudJob(r,'proofread'));
 const source={asr:'原始语音转写',proofread:'AI 校对稿',manual:'人工修订'}[t.source]||'服务器逐字稿';
 return '<section class="transcript" id="transcript-panel" role="tabpanel" aria-label="逐字稿校对"><div class="transcript-toolbar"><div class="transcript-status"><strong>'+status+'</strong><span>'+source+' · '+items.length+' 段</span></div><div class="transcript-actions">'+(!editing?'<label class="speaker-select"><span class="sr-only">筛选说话人</span><select id="speakerFilter"><option value="">全部说话人</option>'+speakers.map(n=>'<option value="'+esc(n)+'" '+(state.speakerFilter===n?'selected':'')+'>'+esc(n)+'</option>').join('')+'</select></label>':'')+(editing?'<button class="secondary" data-act="copy-transcript">复制草稿</button><button class="secondary" data-act="discard-review">取消</button><button class="primary" data-act="save-review">'+icon('check')+'保存校对</button>':'<button class="secondary" data-act="copy-transcript">'+icon('copy')+'复制全文</button><button class="primary" data-act="review">'+icon('edit')+'开始校对</button>')+'</div></div>'+(editing?'<div class="draft-note">编辑内容先保存在当前草稿，保存校对后成为正式文字。</div>':'')+cloudTranscriptExtras(r)+'<div class="segments">'+(preview?items.slice(0,40):items).map((seg,i)=>!editing&&state.speakerFilter&&speakerName(seg)!==state.speakerFilter?'':segmentMarkup(seg,i,editing,items,r)+recordingInlinePictures(r,photoPlaces.get(i),preview,true)).join('')+'</div>'+(editing?'<button class="text-button" data-act="add-segment">'+icon('plus','tiny')+'新增段落</button>':'')+'<div class="transcript-footer">服务器逐字稿不在本机缓存；时间来自可用的转写时间标记或人工标注。</div></section>'
}
function speakerName(seg){return seg.speaker?.trim()||'未指定说话人'}
function timecode(n){return String(Math.floor(n/3600)).padStart(2,'0')+':'+String(Math.floor(n/60)%60).padStart(2,'0')+':'+String(Math.floor(n)%60).padStart(2,'0')}
function segmentMarkup(seg,i,editing,items,r){
 const timed=Number.isFinite(seg.start),next=items.slice(i+1).find(x=>Number.isFinite(x.start))?.start??(timed?seg.start+60:0),current=timed&&state.seconds>=seg.start&&state.seconds<next;
 const name=speakerName(seg),names=[...new Set(items.map(speakerName))],n=names.indexOf(name);
 return '<article class="segment '+(current?'current':'')+'" data-segment-index="'+i+'" data-start="'+(timed?seg.start:'')+'"><div class="speaker-avatar speaker-'+(n%4)+'" aria-hidden="true">'+(name==='未指定说话人'?'—':n+1)+'</div><div class="segment-content"><div class="segment-meta">'+(editing?'<input class="speaker-edit" data-speaker-edit="'+i+'" maxlength="80" aria-label="第 '+(i+1)+' 段说话人" placeholder="说话人名称" value="'+esc(seg.speaker||'')+'">':'<strong class="speaker-name">'+esc(name)+'</strong>')+'<button class="segment-time" data-act="seek-segment" data-index="'+i+'" '+(timed?'':'disabled')+' aria-label="'+(timed?'定位到 '+timecode(seg.start):'尚未标记时间')+'">'+(timed?icon('play')+timecode(seg.start):'未定位')+'</button>'+(editing?'<button class="text-button segment-mark" data-act="mark-segment" data-index="'+i+'" title="用当前播放位置标记此段">标记时间</button><button class="remove-segment" data-act="remove-segment" data-index="'+i+'" aria-label="删除第 '+(i+1)+' 段">删除</button>':'')+'</div>'+(editing?'<textarea data-segment-edit="'+i+'" aria-label="第 '+(i+1)+' 段转写文字" maxlength="8000" rows="3" placeholder="输入或修正这一段文字">'+esc(seg.text)+'</textarea>':'<p class="segment-text">'+esc(seg.text)+'</p>')+'</div></article>'
}
function libraryPage(){let isFav=state.page==='favorites';let a=filtered();let r=selected();if(!r||(!state.activePlayback&&!a.some(x=>x.id===r.id))){stopPlayback();state.selection=a[0]?.id??null;state.detailTab='summary';state.speakerFilter='';state.seconds=0;r=selected();if(!r)state.mobileDetail=false}
return libraryMarkup(state.filter,state.search,r,state.mobileDetail)}
function libraryMarkup(filter,search,r,mobileDetail=false,preview=false){return '<div class="main-inner library-layout '+(mobileDetail?'mobile-detail':'')+'">'+intro('录音库','你的声音，始终由你掌握。','<div class="bound-mini">'+boundRecorderDevices().map(d=>'<button data-nav="devices" aria-label="已绑定'+esc(recorderLabel(d))+'，打开设备管理">'+recorderImage(d,'bound-recorder-photo',166,437)+'<small>已绑定</small></button>').join('')+'</div>')+'<div class="workspace-grid">'+listPanel(filter,search,preview)+(preview?'':detail(r))+'</div></div>'}
function row(label,value,desc=''){return '<div class="info-row"><div><div class="row-label">'+label+'</div>'+(desc?'<div class="row-detail">'+desc+'</div>':'')+'</div><span class="value">'+value+'</span></div>'}
function toggleRow(label,desc,key){return '<div class="info-row"><div><div class="row-label">'+label+'</div><div class="row-detail">'+desc+'</div></div><button class="toggle '+(state[key]?'on':'')+'" role="switch" aria-checked="'+state[key]+'" aria-label="'+label+'" data-toggle="'+key+'"></button></div>'}
function devicePage(){return cloudDevicesPage()}
// Settings disclosures are presentation state, not user preferences.
const settingsExpanded=new Set();
function settingsDisclosure(key,label,caption,symbol,body){
 return '<details class="settings-disclosure" data-settings-detail="'+key+'"'+(settingsExpanded.has(key)?' open':'')+'><summary><span class="settings-row-icon">'+icon(symbol)+'</span><span class="settings-row-copy"><strong>'+label+'</strong>'+(caption?'<small>'+caption+'</small>':'')+'</span>'+icon('down','settings-chevron')+'</summary><div class="settings-disclosure-body">'+body+'</div></details>'
}
function settingsPage(){
 const installState=PWA.installed?'独立应用模式':!PWA.secureContext?'需要 HTTPS 安全访问':PWA.installEvent?'可以安装':'浏览器尚未提供安装入口';
 const manifestState=PWA.manifestStatus==='ready'?'读取正常':PWA.manifestStatus==='auth'?'登录凭据无效，请重新登录':PWA.manifestStatus==='checking'?'检查中…':PWA.manifestStatus==='invalid'?'清单格式不正确':'清单暂无法读取';
 const offlineState=PWA.ready?'已缓存 · 可离线打开':PWA.error?'缓存未就绪':PWA.supported?'准备中…':'当前环境不支持';
 return '<div class="main-inner settings-page"><div class="settings-heading"><h1>设置</h1><p>管理应用、连接与云端服务。</p></div><div class="page-scroll settings-scroll"><div class="settings-content">'+
 '<section class="settings-section" aria-labelledby="settings-app"><h2 id="settings-app">应用</h2><div class="settings-group">'+
 '<div class="settings-app-header"><div class="settings-app-brand"><img src="logo.webp" width="48" height="48" alt=""><div><h3>搜狗之约 <span class="settings-version">v'+VERSION+'</span></h3><p>'+installState+'</p></div></div><div class="settings-app-actions"><button class="primary" data-act="install" '+(PWA.installed?'disabled aria-disabled="true"':'')+'>'+icon('install')+(PWA.installed?'已安装':'安装应用')+'</button><button class="secondary" data-act="check-update">'+icon('refresh')+(PWA.checking?'检查中…':PWA.waiting?'新版本可用':'检查更新')+'</button></div></div>'+
 (!PWA.secureContext?'<div class="info-row"><div><div class="row-label">当前访问环境不支持完整 PWA 安装</div><div class="row-detail">请配置可信 HTTPS 访问地址后重新打开。搜狗之约不管理域名、证书或反向代理；可使用服务器管理面板或第三方反向代理工具。HTTP 不加密账号、录音及其他数据，请勿直接暴露到公网。</div></div></div>':'')+
 settingsDisclosure('diagnostics','应用状态与诊断',PWA.ready&&PWA.manifestStatus==='ready'?'离线启动已就绪':'查看安装与缓存状态','info',
 row('安装状态',installState)+row('安装清单',manifestState)+row('应用版本',VERSION)+row('离线应用壳',offlineState)+row('当前网络',PWA.online?'在线':'离线'))+
 '</div></section>'+
 '<section class="settings-section" aria-labelledby="settings-connect"><div class="settings-section-title"><h2 id="settings-connect">连接与同步</h2><span class="settings-context">自托管模式</span></div><div class="settings-group">'+
 '<div class="settings-server-row"><span class="settings-row-icon">'+icon('server')+'</span><div class="settings-row-copy"><strong>服务器地址</strong><small class="settings-server-address">'+esc(window.location.origin)+'</small></div></div>'+
 toggleRow('自动同步','联网后自动刷新录音列表，录音笔上传由设备端独立管理。','autoSync')+
 recordingSyncPolicyRow()+
 '</div></section>'+
 '<section class="settings-section settings-about" aria-label="关于搜狗之约"><div class="settings-group">'+
 settingsDisclosure('about','关于搜狗之约','个人公益开源项目','info','<div class="settings-about-copy"><p class="settings-explainer">搜狗之约（SogouPromise）是一个民间组织的非官方非盈利的个人开源项目。</p><p class="settings-explainer">项目以不改动、不破坏原厂系统及原有录音能力为原则，通过在录音笔上安装轻量级辅助程序，配合自托管云端服务，重新连接录音设备，恢复录音同步与管理能力，并逐步完善语音转写、智能总结等功能，力求带来媲美乃至超越原版系统的使用体验。</p><p class="settings-about-motto">让设备重新发声，让声音与数据始终由你掌握。</p></div><a class="settings-repo-link" href="https://github.com/mike126126/SogouPromise" target="_blank" rel="noopener noreferrer"><span class="settings-row-icon">'+icon('link')+'</span><span class="settings-row-copy"><strong>GitHub 项目仓库</strong><small>github.com/mike126126/SogouPromise</small></span><span class="settings-repo-action">访问仓库</span></a>'+row('项目类型','个人公益项目 · 计划免费开源')+row('版本',VERSION)+'<p class="settings-footnote settings-about-note">非官方个人公益项目。</p>')+
 '</div></section>'+serverSettings()+'</div></div></div>'
}

// Images are a separate library, not audio records. Only metadata is held
// in RAM; originals are requested on demand from authenticated no-store URLs.
const imageLimit=30;
let imageLibrary={items:[],total:0,offset:0,detail:null,tab:'summary',preview:-1,busy:false,error:'',loaded:false};
let imageSequence=0;
function resetImageLibrary(){
 imageSequence++;
 imageLibrary={items:[],total:0,offset:0,detail:null,tab:'summary',preview:-1,busy:false,error:'',loaded:false};
}
function imageIdentity(v){return /^[a-f0-9]{32}$/.test(v?.device_id)&&/^[a-f0-9]{64}$/.test(v?.document_id)}
function imageQuery(v){return '?device_id='+encodeURIComponent(v.device_id)+'&document_id='+encodeURIComponent(v.document_id)}
function imageStatusLabel(v){
 return ({deleting:'云端删除未完成',waiting_upload:'等待图片上传',queued:'等待识别',retry:'等待重试',blocked:'处理受阻',not_configured:'尚未配置图片识别模型',done:'已完成'})[v?.processing]||'等待处理';
}
function imageLibraryPage(preview=false){
 const m=imageLibrary,d=preview?null:m.detail;
 let content='';
 if(d){
  const e=d.entry,s=d.status,p=d.pages;
  const title=esc(e.title||'图片文档');
  const selectedPage=p.find(v=>v.ordinal===m.preview),ready=new Set(s.stored_pages||[]);
  const pictures=p.map((v,i)=>'<button class="secondary image-page-button" data-image-act="preview" data-ordinal="'+i+'" '+(s.state!=='stored'||!ready.has(i)?'disabled':'')+' aria-pressed="'+(m.preview===i)+'">'+icon('file')+'第 '+(i+1)+' 页</button>').join('');
  const original=selectedPage&&s.state==='stored'&&ready.has(m.preview)
    ?'<figure class="image-original"><img src="/v1/admin/images/original'+esc(imageQuery(e))+'&amp;ordinal='+m.preview+'" alt="文档第 '+(m.preview+1)+' 页" decoding="async"><figcaption>'+esc(selectedPage.relative_path.split('/').pop())+'</figcaption></figure>':'<p class="muted">选择页码查看原始图片。</p>';
  const text=m.tab==='summary'?(s.summary?safeMarkdown(s.summary):'<p class="muted">'+esc(imageStatusLabel(s))+'</p>'):
   Array.isArray(s.raw_pages)?s.raw_pages.map((v,i)=>'<section class="image-raw-page"><h3>第 '+(i+1)+' 页</h3><pre>'+esc(v)+'</pre></section>').join(''):'<p class="muted">尚未完成全部页面的文字提取。</p>';
  content='<section class="panel section-card image-detail"><div class="image-detail-head"><button class="secondary" data-image-act="back">'+icon('back')+'返回列表</button><button class="secondary" data-image-act="reload-detail" '+(m.busy?'disabled':'')+'>'+icon('refresh')+'刷新</button><button class="secondary" data-image-act="delete-cloud" '+(m.busy?'disabled':'')+'>'+ (s.state==='deleting'?'重试云端删除':'删除云端')+'</button>'+(s.processing==='blocked'?'<button class="secondary" data-image-act="retry-ocr" '+(m.busy?'disabled':'')+'>重试提取</button>':'')+'</div><h2>'+title+'</h2><p class="muted">'+esc(e.date)+' · '+p.length+' 页 · '+esc(imageStatusLabel(s))+'</p><div class="image-page-picker">'+pictures+'</div>'+original+'<div class="image-content-tabs" role="group" aria-label="文档内容"><button data-image-act="summary" aria-pressed="'+(m.tab==='summary')+'">智能总结</button><button data-image-act="raw" aria-pressed="'+(m.tab==='raw')+'">原文本</button></div><div class="image-content">'+text+'</div></section>';
 }else{
  const rows=m.items.map((v,i)=>'<button class="panel image-card" data-image-act="open" data-index="'+i+'"><span class="image-card-icon">'+icon('file')+'</span><span class="image-card-info"><strong>'+esc(v.title)+'</strong><small>'+esc(v.date)+' · '+v.page_count+' 页</small><small>'+esc(imageStatusLabel(v))+'</small></span>'+icon('chevron')+'</button>').join('');
  content='<div class="image-toolbar"><button class="secondary" data-image-act="reload" '+(m.busy?'disabled':'')+'>'+icon('refresh')+'刷新</button><span class="muted">共 '+m.total+' 份文档</span></div><div class="image-grid">'+(rows||'<p class="muted">'+(m.busy?'正在读取图片文档…':!m.loaded?'点击刷新读取文档。':'暂无云端图片文档。请在 E2 上点击提取文本。')+'</p>')+'</div>'+(m.total>imageLimit?'<div class="image-toolbar"><button class="secondary" data-image-act="previous" '+(m.busy||m.offset===0?'disabled':'')+'>上一页</button><span>第 '+(Math.floor(m.offset/imageLimit)+1)+' 页</span><button class="secondary" data-image-act="next" '+(m.busy||m.offset+imageLimit>=m.total?'disabled':'')+'>下一页</button></div>':'');
 }
 return '<div class="main-inner image-library">'+intro('图片文档','独立拍照识字文档及其原文本、智能总结。')+(m.error?'<p class="image-error" role="alert">'+esc(m.error)+'</p>':'')+content+'</div>';
}
function imageRender(){if(!session||state.page!=='images'||dialog.open)return;if(tabSwipe){setTimeout(imageRender,300);return}render(true)}
async function loadImageLibrary(offset=0){
 if(!session||state.page!=='images')return;
 const seq=++imageSequence,epoch=remoteEpoch;
 imageLibrary.busy=true;imageLibrary.detail=null;imageLibrary.preview=-1;imageLibrary.error='';
 imageRender();
 try{
  const result=await apiCall('/v1/admin/images/list?limit='+imageLimit+'&offset='+offset);
  if(seq!==imageSequence||epoch!==remoteEpoch||!session||state.page!=='images')return;
  if(!Array.isArray(result.items)||!Number.isInteger(result.total)||result.total<0||result.items.length>imageLimit||
    result.items.some(v=>!imageIdentity(v)||!Number.isInteger(v.page_count)||v.page_count<1||v.page_count>100))throw Error('图片文档列表响应无效');
  imageLibrary.items=result.items;imageLibrary.total=result.total;imageLibrary.offset=offset;imageLibrary.loaded=true;
 }catch(e){if(seq===imageSequence&&epoch===remoteEpoch&&session)imageLibrary.error=errorText(e)}
 finally{if(seq===imageSequence&&epoch===remoteEpoch){imageLibrary.busy=false;imageRender()}}
}
async function loadImageDetail(entry,keep=false){
 if(!session||state.page!=='images'||!imageIdentity(entry))return;
 const seq=++imageSequence,epoch=remoteEpoch;
 imageLibrary.busy=true;imageLibrary.error='';
 if(!keep){imageLibrary.preview=-1;imageLibrary.tab='summary'}
 imageRender();
 try{
  const result=await apiCall('/v1/admin/images/detail'+imageQuery(entry));
  if(seq!==imageSequence||epoch!==remoteEpoch||!session||state.page!=='images')return;
  if(!imageIdentity(result.entry)||result.entry.device_id!==entry.device_id||result.entry.document_id!==entry.document_id||
    result.status?.document_id!==entry.document_id||!Array.isArray(result.pages)||result.pages.length!==result.entry.page_count||
    result.pages.length>100||result.pages.some((v,i)=>v.ordinal!==i||typeof v.relative_path!=='string'))throw Error('图片文档详情响应无效');
  imageLibrary.detail=result;
 }catch(e){if(seq===imageSequence&&epoch===remoteEpoch&&session){imageLibrary.detail=null;imageLibrary.preview=-1;imageLibrary.error=errorText(e)}}
 finally{if(seq===imageSequence&&epoch===remoteEpoch){imageLibrary.busy=false;imageRender()}}
}
function imageAction(btn){
 if(state.page!=='images'||!session)return;
 const m=imageLibrary,a=btn.dataset.imageAct;
 switch(a){
 case 'reload':case 'back':loadImageLibrary(m.offset);break;
 case 'previous':loadImageLibrary(Math.max(0,m.offset-imageLimit));break;
 case 'next':if(m.offset+imageLimit<m.total)loadImageLibrary(m.offset+imageLimit);break;
 case 'open':{const v=m.items[Number(btn.dataset.index)];if(v)loadImageDetail(v);break}
 case 'reload-detail':if(m.detail)loadImageDetail(m.detail.entry,true);break;
 case 'delete-cloud':if(m.detail){
  const e=m.detail.entry;
  openDialog('删除云端图片文档？','将删除云端原图、原文本及智能总结，保留录音笔上的本地图片。此操作不可撤销。','','删除云端',async()=>{
   await apiCall('/v1/admin/images/delete'+imageQuery(e)+'&confirm=cloud',{});
   await loadImageLibrary(m.offset);toast('云端图片文档已删除');return true;
  });
 }break;
 case 'retry-ocr':if(m.detail){
  const e=m.detail.entry;
  openDialog('重新处理图片文档？','将从未完成的识别步骤继续，已成功提取的页面不会重复识别。可能产生 AI 服务费用。','','继续处理',async()=>{
   await apiCall('/v1/admin/images/retry'+imageQuery(e),{});
   await loadImageDetail(e,true);toast('已提交图片处理任务');return true;
  });
 }break;
 case 'preview':{const i=Number(btn.dataset.ordinal);if(m.detail?.pages.some(v=>v.ordinal===i)&&m.detail.status.state==='stored'&&m.detail.status.stored_pages.includes(i)){m.preview=i;imageRender()}break}
 case 'summary':case 'raw':if(m.detail){m.tab=a;imageRender()}break;
 }
}

function miniPlayer(){const r=selected();if(!state.activePlayback||!r||(isMobile()&&state.mobileDetail)||(!isMobile()&&['library','favorites'].includes(state.page)))return '';return '<div class="mini-player"><div class="mini-progress"><span id="miniProgress" style="width:'+Math.min(100,state.seconds/Math.max(1,r.duration)*100)+'%"></span></div>'+icon('wave')+'<button class="mini-title" data-act="open-mini">'+esc(r.title)+'<small><span id="miniTime">'+fmt(state.seconds)+'</span> / '+(r.remote&&!r.durationKnown?'--:--':fmt(r.duration))+'</small></button><button class="play-button" id="miniPlayBtn" data-act="play" aria-label="'+(state.playing?'暂停':'播放')+'">'+icon(state.playing?'pause':'play')+'</button></div>'}
function render(preserve=false){if(tabSwipe)abortTabSwipe();const oldNav=document.querySelector('.mobile-nav'),oldNavIndex=currentNavPosition(oldNav);if(!session){showLogin();return}app.classList.remove("login-viewport");const settingsScroll=document.querySelector('.settings-scroll')?.scrollTop??0;const devicesScroll=document.querySelector('.device-scroll')?.scrollTop??0;document.querySelectorAll('[data-settings-detail]').forEach(d=>{if(d.open)settingsExpanded.add(d.dataset.settingsDetail);else settingsExpanded.delete(d.dataset.settingsDetail)});let oldScroll=listScrollPane()?.scrollTop??0;let mainScroll=document.querySelector('.main')?.scrollTop??0;let detailScroll=document.querySelector('.detail-panel')?.scrollTop??0;app.innerHTML='<div class="app-frame '+(state.mobileDetail?'is-detail':'')+'">'+sidebar()+mobileHeader()+'<div class="workspace">'+topbar()+'<main class="main">'+(state.page==='devices'?devicePage():state.page==='settings'?settingsPage():state.page==='images'?imageLibraryPage():libraryPage())+'</main>'+miniPlayer()+'</div>'+mobileNav()+'</div>';document.title='搜狗之约 · '+(navigation.find(n=>n[0]===state.page)?.[2]||'录音库');if(preserve){const list=listScrollPane();if(list)list.scrollTop=oldScroll;let main=document.querySelector('.main');if(main)main.scrollTop=mainScroll;const d=document.querySelector('.detail-panel');if(d)d.scrollTop=detailScroll;const settingsPane=document.querySelector('.settings-scroll');if(settingsPane)settingsPane.scrollTop=settingsScroll;const devicesPane=document.querySelector('.device-scroll');if(devicesPane)devicesPane.scrollTop=devicesScroll}const newNav=document.querySelector('.mobile-nav');if(isMobile()&&newNav&&Number.isFinite(oldNavIndex)&&Math.abs(oldNavIndex-navIndex(state.page))>.01&&!reducedSwipeMotion()){newNav.classList.add('nav-following');newNav.style.setProperty('--nav-index',String(oldNavIndex));void newNav.offsetWidth;newNav.classList.remove('nav-following');newNav.style.setProperty('--nav-index',String(navIndex(state.page)))}paintTasks(selected()).catch(()=>{})}
function updateProgress(){const r=selected();if(!r)return;updateActiveSegment(r);let n=Math.min(99.8,state.seconds/Math.max(1,r.duration)*100),head=document.querySelector('#playhead'),t=document.querySelector('#currentTime'),wave=document.querySelector('#waveform');if(head)head.style.left=n+'%';if(t)t.textContent=fmt(state.seconds);const mp=document.querySelector('#miniProgress'),mt=document.querySelector('#miniTime');if(mp)mp.style.width=n+'%';if(mt)mt.textContent=fmt(state.seconds);if(wave){wave.setAttribute('aria-valuenow',Math.floor(state.seconds));wave.querySelectorAll('.bar').forEach((el,i)=>el.classList.toggle('played',i/82*100<n))}}
function updatePlay(){for(const b of document.querySelectorAll('#playBtn,#miniPlayBtn')){b.innerHTML=icon(state.playing?'pause':'play');b.title=state.playing?'暂停':'播放';b.setAttribute('aria-label',b.title)}syncMediaSession();savePrefs()}
function stopPlayback(){state.playing=false;state.activePlayback=false;audio.pause();currentAudioId=null;syncMediaSession()}
function seek(n){const r=selected();if(!r)return;state.seconds=Math.min(r.duration,Math.max(0,n));if(r.url&&currentAudioId===r.id&&Number.isFinite(audio.duration))audio.currentTime=Math.min(state.seconds,audio.duration);updateProgress();savePrefs()}
function play(){const r=selected();if(!r)return;if(!r.url){toast('音频尚未验证或当前不可用');return}if(state.playing){state.playing=false;audio.pause();updatePlay();return}if(state.seconds>=r.duration)state.seconds=0;state.playing=true;state.activePlayback=true;if(r.url){if(currentAudioId!==r.id){audio.src=r.url;currentAudioId=r.id}audio.playbackRate=state.speed;try{audio.currentTime=state.seconds}catch{}audio.play().catch(()=>{state.playing=false;updatePlay();toast('无法播放该音频格式。')})}render(true);updatePlay()}
audio.addEventListener('timeupdate',()=>{if(currentAudioId===state.selection){state.seconds=audio.currentTime;updateProgress()}});audio.addEventListener('ended',()=>{state.playing=false;updatePlay()});audio.addEventListener('loadedmetadata',()=>{const r=selected();if(r&&currentAudioId===r.id&&Number.isFinite(audio.duration)&&audio.duration>0){r.duration=audio.duration;r.durationKnown=true;safeRender()}});audio.addEventListener('error',()=>{if(currentAudioId){state.playing=false;updatePlay();toast('音频读取失败，请检查会话、网络和存储状态')}});

let dialogHistory=false,closingFromPop=false;
function openDialog(title,description,body,button,onConfirm){
 if(dialog.open)dialog.close();
 dialog.innerHTML='<form method="dialog"><h2>'+title+'</h2><p>'+description+'</p>'+body+'<div class="dialog-actions"><button type="button" class="secondary" data-cancel>取消</button><button type="submit" class="primary">'+button+'</button></div></form>';
 dialog.querySelector('[data-cancel]').onclick=()=>dialog.close();
 dialog.querySelector('form').onsubmit=async e=>{e.preventDefault();const b=dialog.querySelector('[type=submit]');b.disabled=true;try{if(await onConfirm(dialog)!==false)dialog.close()}catch(err){toast('操作未完成：'+(err?.message||'请重试'))}finally{if(b.isConnected)b.disabled=false}};
 history.pushState({...history.state,modal:true},'',location.href);dialogHistory=true;dialog.showModal()
}
dialog.addEventListener('close',()=>{if(dialogHistory&&!closingFromPop&&history.state?.modal){dialogHistory=false;history.back()}else dialogHistory=false;closingFromPop=false;setTimeout(()=>{updateNotice();safeRender()},0)});
function go(page,push=true,libraryFilter='all'){const legacyFav=page==='favorites';if(legacyFav)page='library';if(page===state.page&&!state.mobileDetail&&!legacyFav)return;state.page=page;state.filter=legacyFav?'fav':page==='library'&&recordingFilters.some(([id])=>id===libraryFilter)?libraryFilter:'all';state.search='';state.mobileDetail=false;state.menu=false;if(push)history.pushState({page},'',location.pathname+location.search+'#'+page);render();savePrefs();if(session&&page==='devices')refreshAll();if(session&&page==='images')loadImageLibrary(0)}
function openRecording(id){if(state.selection!==id){state.detailTab='summary';state.speakerFilter='';stopPlayback();state.selection=id;state.seconds=0;state.speed=1}state.menu=false;if(isMobile()){mobileListScroll=listScrollPane()?.scrollTop||0;state.mobileDetail=true;history.pushState({page:state.page,record:id,returnToList:true},'',location.pathname+location.search+'#'+state.page+'/record/'+id)}render(true);const dp=document.querySelector('.detail-panel');if(dp)dp.scrollTop=0;if(isMobile())document.querySelector('.main').scrollTop=0;savePrefs();refreshDetail(selected())}
function goBack(){if(state.mobileDetail){state.mobileDetail=false;state.menu=false;if(history.state?.returnToList)history.back();else {history.replaceState({page:state.page},'',location.pathname+location.search+'#'+state.page);render();if(listScrollPane())listScrollPane().scrollTop=mobileListScroll}}}
window.addEventListener('popstate',e=>{if(!session){showLogin();return}if(dialog.open){closingFromPop=true;dialogHistory=false;dialog.close();return}if(sortMenu){sortMenu.remove();sortMenu=null;}const p=e.state?.page||'library';state.page=p==='favorites'?'library':p;if(p==='favorites')state.filter='fav';state.mobileDetail=Boolean(e.state?.record);if(e.state?.record&&selected()?.id!==e.state.record){stopPlayback();state.selection=e.state.record;state.detailTab='summary';state.speakerFilter='';state.seconds=0}state.menu=false;render();if(state.page==='images')loadImageLibrary(0);if(isMobile()&&!state.mobileDetail)if(listScrollPane())listScrollPane().scrollTop=mobileListScroll});
function selectRecordingFilter(filter){
 if(!recordingFilters.some(([id])=>id===filter))return;
 const changed=state.filter!==filter;state.filter=filter;state.mobileDetail=false;render(true);
 if(changed){const pane=listScrollPane();if(pane)pane.scrollTop=0}
}
function selectRecordingDetailTab(tab,fromSwipe=false){
 if(!recordingDetailTabs.some(([id])=>id===tab))return;
 const changed=state.detailTab!==tab;
 const oldMain=document.querySelector('.main'),oldTop=oldMain?.scrollTop??0;
 state.detailTab=tab;render(true);
 if(tab==='summary'||tab==='transcript')refreshDetail(selected());
 if(changed){
  const pane=isMobile()?document.querySelector('.main'):document.querySelector('.detail-panel');
  if(pane){
   if(fromSwipe&&isMobile()){
    // If reading a long tab, land at the start of the new tab without jumping back to the player.
    const strip=document.querySelector('.detail-tabs');
    if(strip){
     // Temporarily release sticky positioning to locate its normal-flow top.
     const previous=strip.style.position;strip.style.position='static';
     const tabTop=pane.scrollTop+strip.getBoundingClientRect().top-pane.getBoundingClientRect().top;
     strip.style.position=previous;pane.scrollTop=Math.max(0,Math.min(oldTop,tabTop));
    }
   }else pane.scrollTop=0;
  }
 }
}
// A swipe is a visual preview until release. Reuse existing navigation handlers
// only on commit; generating adjacent previews never changes recording state.
let tabSwipe=null,tabSwipeClickBlockUntil=0;
const mainSwipePages=[...recordingFilters.map(([filter])=>({page:'library',filter})),{page:'images'},{page:'devices'},{page:'settings'}];
const navIndex=page=>Math.max(0,navigation.findIndex(([id])=>id===page));
const reducedSwipeMotion=()=>window.matchMedia('(prefers-reduced-motion: reduce)').matches;
function currentNavPosition(nav){
 if(!nav)return navIndex(state.page);
 const pill=nav.querySelector('.mobile-nav-indicator'),w=pill?.getBoundingClientRect().width;
 if(w&&typeof DOMMatrixReadOnly==='function'){
  const transform=getComputedStyle(pill).transform;
  if(transform!=='none')return Math.max(0,Math.min(navigation.length-1,new DOMMatrixReadOnly(transform).m41/(w+2)));
 }
 return Number(nav.style.getPropertyValue('--nav-index'))||0;
}
function swipeDestination(g,dx){
 const step=dx<0?1:-1;
 if(g.region==='detail'){
  const i=recordingDetailTabs.findIndex(([id])=>id===g.detail),item=recordingDetailTabs[i+step];
  return item?{detail:item[0]}:null;
 }
 const i=mainSwipePages.findIndex(p=>p.page===g.page&&(p.page!=='library'||p.filter===g.filter));
 return i<0?null:mainSwipePages[(i+step+mainSwipePages.length)%mainSwipePages.length];
}
function tabSwipeRegion(target){
 if(!isMobile()||!session||dialog.open||sortMenu||state.menu||target.closest('input,textarea,select,label,a,[contenteditable="true"],[role="slider"],.summary-format,.app-select,.action-menu'))return '';
 if(state.page==='library'&&!state.mobileDetail&&target.closest('.list-body'))return 'library';
 if(target.closest('button,summary,[role="button"],[role="checkbox"]'))return '';
 if(state.page==='library'&&state.mobileDetail&&target.closest('.detail-tab-content'))return 'detail';
 if(!state.mobileDetail&&['images','devices','settings'].includes(state.page)&&target.closest('.main-inner'))return 'main';
 return '';
}
function setSwipeNav(position,animate=false){
 const nav=document.querySelector('.mobile-nav');if(!nav)return;
 nav.classList.toggle('nav-following',!animate);
 nav.style.setProperty('--nav-index',String(position));
}
function resetSwipeVisual(g){
 if(g.surface){
  g.surface.style.transform=g.oldTransform;
  g.surface.style.transition=g.oldTransition;
  g.surface.style.willChange=g.oldWillChange;
  if(g.clipParent)g.clipParent.style.clipPath=g.oldClipPath;
 }
 g.host?.remove();g.host=null;g.surface=null;g.preview=null;g.clipParent=null;
}
function abortTabSwipe(){
 const g=tabSwipe;if(!g)return;
 clearTimeout(g.timer);resetSwipeVisual(g);tabSwipe=null;
 setSwipeNav(navIndex(state.page));document.querySelector('.mobile-nav')?.classList.remove('nav-following');
}
function previewSwipeMarkup(g,next,cross){
 if(g.region==='detail'){
  const r=selected();if(!r)return '';
  return '<div class="mobile-detail swipe-preview-detail"><div class="detail-tab-content">'+detailTabPanel(r,next.detail,true)+'</div></div>';
 }
 if(cross){
  const markup=next.page==='library'?libraryMarkup(next.filter,'',null,false,true):next.page==='images'?imageLibraryPage(true):next.page==='devices'?devicePage():settingsPage();
  return '<div class="workspace"><main class="main">'+markup+'</main></div>';
 }
 return '<div class="library-layout swipe-preview-list"><section class="panel list-panel"><div class="list-body">'+listBodyMarkup(next.filter,state.search,true)+'</div></section></div>';
}
function prepareSwipeVisual(g,dx){
 const direction=Math.sign(dx);if(!direction)return;
 if(g.direction===direction&&g.surface?.isConnected)return;
 resetSwipeVisual(g);g.direction=direction;g.next=swipeDestination(g,dx);
 const cross=!!g.next?.page&&g.next.page!==g.page;
 const hostMain=document.querySelector('.main');
 const surface=g.region==='detail'?document.querySelector('.detail-tab-content'):cross||g.region==='main'?hostMain:document.querySelector('.list-body');
 if(!surface||!hostMain)return;
 const s=surface.getBoundingClientRect(),m=hostMain.getBoundingClientRect();
 const left=Math.max(0,s.left,m.left),right=Math.min(innerWidth,s.right,m.right),top=Math.max(s.top,m.top,0),bottom=Math.min(s.bottom,m.bottom,innerHeight);
 if(right<=left||bottom<=top)return;
 g.surface=surface;g.oldTransform=surface.style.transform;g.oldTransition=surface.style.transition;g.oldWillChange=surface.style.willChange;
 g.width=right-left;g.surface.style.transition='none';g.surface.style.willChange='transform';
 if(g.region==='detail'){g.clipParent=surface.parentElement;g.oldClipPath=g.clipParent.style.clipPath;g.clipParent.style.clipPath='inset(0)'}
 if(g.next){
  const host=document.createElement('div');host.className='swipe-preview-host';host.setAttribute('aria-hidden','true');host.inert=true;
  Object.assign(host.style,{left:left+'px',top:top+'px',width:g.width+'px',height:bottom-top+'px'});
  const preview=document.createElement('div');preview.className='app-frame swipe-preview-frame';preview.innerHTML=previewSwipeMarkup(g,g.next,cross);
  // Isolate temporary markup from the live DOM and its event/API selectors.
  for(const node of preview.querySelectorAll('[id]'))node.removeAttribute('id');
  host.append(preview);document.querySelector('.app-frame').append(host);
  g.host=host;g.preview=preview;
 }
}
function moveSwipeVisual(g,dx){
 if(!g.surface)return;
 const offset=g.next?Math.max(-g.width,Math.min(g.width,dx)):Math.max(-32,Math.min(32,dx*.22));
 g.offset=offset;
 g.surface.style.transform='translate3d('+offset+'px,0,0)';
 if(g.preview)g.preview.style.transform='translate3d('+(offset-g.direction*g.width)+'px,0,0)';
 const a=navIndex(g.page),b=g.next?.page?navIndex(g.next.page):a;
 setSwipeNav(a+(b-a)*Math.min(1,Math.abs(offset)/g.width));
}
function finishTabSwipe(g,commit){
 if(tabSwipe!==g)return;
 if(!session||state.page!==g.page||!g.surface?.isConnected){abortTabSwipe();return}
 clearTimeout(g.timer);resetSwipeVisual(g);tabSwipe=null;
 // Restore the true state or commit through the established filter/tab/page handlers.
 setSwipeNav(commit&&g.next?.page?navIndex(g.next.page):navIndex(state.page));
 document.querySelector('.mobile-nav')?.classList.remove('nav-following');
 if(commit&&g.next){
  if(g.next.detail)selectRecordingDetailTab(g.next.detail,true);
  else if(g.next.page===state.page)selectRecordingFilter(g.next.filter);
  else go(g.next.page,true,g.next.filter);
 }else safeRender();
}
function settleTabSwipe(g,commit){
 if(!g.surface){tabSwipe=null;return}
 g.settling=true;g.commit=commit;
 if(reducedSwipeMotion()){finishTabSwipe(g,commit);return}
 const time=220,ease='transform '+time+'ms cubic-bezier(.2,.75,.25,1)';
 // Force the current drag position to be laid out before animating the snap.
 void g.surface.offsetWidth;
 g.surface.style.transition=ease;if(g.preview)g.preview.style.transition=ease;
 const end=commit?g.direction*g.width:0;
 g.surface.style.transform='translate3d('+end+'px,0,0)';
 if(g.preview)g.preview.style.transform='translate3d('+(end-g.direction*g.width)+'px,0,0)';
 setSwipeNav(commit&&g.next?.page?navIndex(g.next.page):navIndex(g.page),true);
 g.timer=setTimeout(()=>finishTabSwipe(g,commit),time+25);
}
document.addEventListener('pointerdown',e=>{
 if(!e.isPrimary){if(tabSwipe)abortTabSwipe();return}
 if(tabSwipe?.settling)finishTabSwipe(tabSwipe,tabSwipe.commit);
 else if(tabSwipe)abortTabSwipe();
 tabSwipeClickBlockUntil=0;
 if(e.pointerType!=='touch')return;
 const region=tabSwipeRegion(e.target);
 if(!region||(region==='detail'&&window.getSelection()?.isCollapsed===false))return;
 tabSwipe={id:e.pointerId,x:e.clientX,y:e.clientY,axis:'',region,page:state.page,filter:state.filter,detail:state.detailTab,lastX:e.clientX,lastTime:performance.now(),velocity:0};
});
document.addEventListener('pointermove',e=>{
 const g=tabSwipe;if(!g||g.id!==e.pointerId||g.settling||g.axis==='y')return;
 const dx=e.clientX-g.x,dy=e.clientY-g.y,ax=Math.abs(dx),ay=Math.abs(dy);
 if(!g.axis){if(Math.max(ax,ay)<12)return;if(ax>ay*1.4)g.axis='x';else if(ay>ax*1.4||Math.max(ax,ay)>30)g.axis='y';else return}
 if(g.axis!=='x')return;
 if(g.region==='detail'&&window.getSelection()?.isCollapsed===false){abortTabSwipe();return}
 const now=performance.now(),elapsed=now-g.lastTime;
 if(elapsed>0)g.velocity=(e.clientX-g.lastX)/elapsed;
 g.lastX=e.clientX;g.lastTime=now;
 if(dx!==0)prepareSwipeVisual(g,dx);moveSwipeVisual(g,dx);
 if(e.cancelable)e.preventDefault();
},{passive:false});
document.addEventListener('pointerup',e=>{
 const g=tabSwipe;if(!g||g.id!==e.pointerId||g.settling)return;
 const dx=e.clientX-g.x,dy=e.clientY-g.y;
 if(g.axis==='y'||!isMobile()||dialog.open||state.page!==g.page||state.mobileDetail!==(g.region==='detail')){abortTabSwipe();return}
 if(g.axis!=='x'){abortTabSwipe();return}
 if(g.region==='detail'&&window.getSelection()?.isCollapsed===false){abortTabSwipe();return}
 if(dx!==0)prepareSwipeVisual(g,dx);moveSwipeVisual(g,dx);
 const distance=Math.abs(dx),fast=performance.now()-g.lastTime<100&&Math.sign(g.velocity)===Math.sign(dx)&&Math.abs(g.velocity)>.45;
 const commit=!!g.next&&distance>Math.abs(dy)*1.2&&(distance>=Math.min(88,g.width*.28)||(distance>=32&&fast));
 tabSwipeClickBlockUntil=performance.now()+500;if(e.cancelable)e.preventDefault();settleTabSwipe(g,commit);
});
document.addEventListener('pointercancel',e=>{if(tabSwipe?.id===e.pointerId){tabSwipeClickBlockUntil=performance.now()+500;abortTabSwipe()}});
window.addEventListener('blur',abortTabSwipe);
window.addEventListener('resize',()=>{if(tabSwipe&&!isMobile())abortTabSwipe()});
document.addEventListener('click',e=>{
 if(e.detail!==0&&performance.now()<tabSwipeClickBlockUntil&&e.target.closest('.main')){
  e.preventDefault();e.stopImmediatePropagation();tabSwipeClickBlockUntil=0;
 }
},true);
function openSort(btn){if(sortMenu){sortMenu.remove();sortMenu=null;return}const b=btn.getBoundingClientRect();sortMenu=document.createElement('div');sortMenu.className='sort-menu';sortMenu.style.top=Math.min(b.bottom+6,innerHeight-150)+'px';sortMenu.style.left=Math.max(8,Math.min(b.right-144,innerWidth-152))+'px';sortMenu.innerHTML=[['new','最新录音优先'],['old','最早录音优先'],['long','录音时长最长'],['short','录音时长最短']].map(([k,n])=>'<button data-sort="'+k+'">'+(state.sort===k?'✓　':'　 ')+n+'</button>').join('');document.body.append(sortMenu)}
function download(r){if(r?.remote)cloudDownload(r)}
document.addEventListener('click',e=>{const btn=e.target.closest('button');if(sortMenu&&!e.target.closest('.sort-menu')&&btn?.dataset.act!=='sort'){sortMenu.remove();sortMenu=null}if(!btn)return;
if(btn.dataset.detailTab){selectRecordingDetailTab(btn.dataset.detailTab);return}
if(btn.dataset.nav){go(btn.dataset.nav);return}
if(btn.dataset.imageAct){imageAction(btn);return}
if(btn.dataset.record){const id=records.find(r=>String(r.id)===btn.dataset.record)?.id;if(id!==undefined)openRecording(id);return}
if(btn.dataset.filter){selectRecordingFilter(btn.dataset.filter);return}
if(btn.dataset.sort){state.sort=btn.dataset.sort;sortMenu?.remove();sortMenu=null;render(true);return}
if(btn.dataset.toggle){let k=btn.dataset.toggle;state[k]=!state[k];savePrefs();render(true);document.querySelector('[data-toggle='+k+']')?.focus({preventScroll:true});toast('刷新偏好已更新');return}
const r=selected();let a=btn.dataset.act;if(!a)return;switch(a){
case 'choose-template':if(r?.remote)cloudPicker(r);break;
case 'summary-transcript':state.detailTab='transcript';state.speakerFilter='';render(true);break;
case 'jump-summary':document.querySelector('#summary-'+btn.dataset.section)?.scrollIntoView({behavior:matchMedia('(prefers-reduced-motion: reduce)').matches?'auto':'smooth',block:'start'});break;
case 'summary-seek':{const n=Number(btn.dataset.seconds);if(Number.isFinite(n)){seek(n);if(!state.playing)play()}break}
case 'summary-mode':if(r){r.summaryMarkdown=btn.dataset.mode?btn.dataset.mode==='markdown':!r.summaryMarkdown;render(true)}break;
case 'summary-copy':if(r?.remote)copyCloudSummary(r);break;
case 'cloud-summary-generate':if(r?.remote){const t=cloudTemplateFor(r),j=cloudJob(r,'summary',t.serverID);if(j&&['retry','blocked'].includes(j.state))retryJob(r,'summary',t.serverID);else generateCloud(r)}break;
case 'cloud-summary-regenerate':if(r?.remote)openDialog('重新生成总结？','会替换此模板当前的总结与待办状态。','','重新生成',()=>generateCloud(r,true));break;
case 'cloud-todo':if(r?.remote)cloudTodo(r,btn);break;
case 'asr-model':openASRSettings();break;
case 'record-sync-policy':toggleRecordingSyncPolicy();break;
case 'configure-providers':openProviderSettings();break;
case 'manage-templates':manageTemplates();break;
case 'logout':logoutCloud();break;
case 'category':if(r?.remote)cloudCategory(r);break;
case 'restore':if(r?.remote)cloudRestore(r);break;
case 'cloud-raw':if(r?.remote)viewCloudText(r,'asr');break;
case 'cloud-proofread':if(r?.remote)viewCloudText(r,'proofread');break;
case 'cloud-retry-proofread':if(r?.remote)retryJob(r,'proofread');break;
case 'start-transcript':if(r?.remote)startCloudTranscript(r);break;
case 'review':startReview(r);break;
case 'save-review':if(r?.remote)saveCloudReview(r);break;
case 'discard-review':discardReview(r);break;
case 'copy-transcript':copyTranscript(r);break;
case 'seek-summary':{const sec=Number(btn.dataset.seconds);if(r&&Number.isFinite(sec)&&sec>=0&&sec<=r.duration){seek(sec);if(!state.playing)play()}break}
case 'seek-segment':{const seg=getSegments(r)[Number(btn.dataset.index)];if(seg&&Number.isFinite(seg.start)){seek(seg.start);if(!state.playing)play();}break}
case 'mark-segment':{const seg=r?.transcript?.draft?.[Number(btn.dataset.index)];if(seg){seg.start=Math.floor(state.seconds);render(true);toast('已标记 '+fmt(seg.start))}break}
case 'remove-segment':removeSegment(r,Number(btn.dataset.index));break;
case 'add-segment':if(r?.transcript?.draft){r.transcript.draft.push({start:null,speaker:'',text:''});render(true);document.querySelector('.segments .segment:last-child textarea')?.focus()}break;
case 'install':installApp();break;
case 'check-update':checkUpdate();break;
case 'apply-update':applyUpdate();break;
case 'later-update':dismissUpdate=true;updateNotice();break;
case 'open-mini':if(!['library','favorites'].includes(state.page))go('library');openRecording(state.selection);break;
case 'share':shareRecording(r);state.menu=false;render(true);break;
case 'import':if(!session){showLogin('请登录后导入云端录音。');break}openDialog('导入录音','支持 MP3、WAV、M4A、AAC、FLAC；每个文件最长 3 小时、最大 1 GB。录音上传到已配置的主存储（如启用副存储会异步备份），已启用的 AI 处理可能消耗供应商额度。','','同意并选择文件',()=>{document.querySelector('#fileInput').click();return true});break;
case 'favorite':if(r?.remote)favoriteCloud(r);break;
case 'back':goBack();break;
case 'sort':openSort(btn);break;
case 'play':play();break;
case 'rewind':seek(state.seconds-15);break;
case 'forward':seek(state.seconds+15);break;
case 'speed':{const speeds=[1,1.25,1.5,1.75,2,.75];state.speed=speeds[(speeds.indexOf(state.speed)+1)%speeds.length];audio.playbackRate=state.speed;savePrefs();render(true);break}
case 'download':download(r);state.menu=false;if(btn.closest('.action-menu'))render(true);break;
case 'menu':state.menu=!state.menu;render(true);break;
case 'rename':if(r?.remote)cloudRename(r);break;
case 'delete':if(r?.remote)cloudDelete(r);break;
case 'bind':bindCloud();break;
case 'unbind':unbindCloud(btn.dataset.device);break;
case 'sync':if(session)syncCloud();else showLogin();break;
}});
document.addEventListener('input',e=>{if(e.target.matches('[data-speaker-edit]')){const r=selected(),seg=r?.transcript?.draft?.[Number(e.target.dataset.speakerEdit)];if(seg){seg.speaker=e.target.value;}return}if(e.target.matches('[data-segment-edit]')){const r=selected(),seg=r?.transcript?.draft?.[Number(e.target.dataset.segmentEdit)];if(seg){seg.text=e.target.value;}return}if(e.target.id==='searchBox'){state.search=e.target.value;scheduleRemoteSearch();let l=document.querySelector('#recordList');if(l)l.innerHTML=recordList();document.querySelector('#listCount').textContent='共 '+filtered().length+' 条录音';const a=filtered();if(!state.activePlayback&&!a.some(r=>r.id===state.selection)){stopPlayback();state.selection=a[0]?.id??null;state.detailTab='summary';state.speakerFilter='';state.seconds=0;state.menu=false;const dp=document.querySelector('.detail-panel');if(dp)dp.outerHTML=detail(selected());if(l)l.innerHTML=recordList();refreshDetail(selected());}}});
document.addEventListener('change',e=>{if(e.target.id==='speakerFilter'){state.speakerFilter=e.target.value;render(true);document.querySelector('#speakerFilter')?.focus()}});
let scrub=null;
function seekFromPointer(w,x){const b=w.getBoundingClientRect();seek((x-b.left)/b.width*(selected()?.duration||0))}
document.addEventListener('pointerdown',e=>{const w=e.target.closest('#waveform');if(!w||e.button!==0)return;scrub={id:e.pointerId,w,x:e.clientX,y:e.clientY,active:e.pointerType==='mouse'};if(scrub.active){w.setPointerCapture(e.pointerId);seekFromPointer(w,e.clientX)}});
document.addEventListener('pointermove',e=>{if(!scrub||e.pointerId!==scrub.id)return;const dx=Math.abs(e.clientX-scrub.x),dy=Math.abs(e.clientY-scrub.y);if(!scrub.active&&dx>7&&dx>dy){scrub.active=true;scrub.w.setPointerCapture(e.pointerId)}if(scrub.active)seekFromPointer(scrub.w,e.clientX)});
document.addEventListener('pointerup',e=>{if(scrub&&scrub.id===e.pointerId){if(scrub.active||Math.abs(e.clientY-scrub.y)<8)seekFromPointer(scrub.w,e.clientX);scrub=null}});
document.addEventListener('pointercancel',()=>scrub=null);
document.addEventListener('keydown',e=>{if(e.target.id==='waveform'&&['ArrowLeft','ArrowRight','Home','End'].includes(e.key)){e.preventDefault();seek(e.key==='Home'?0:e.key==='End'?selected()?.duration:state.seconds+(e.key==='ArrowLeft'?-5:5))}});

/* Only non-sensitive application preferences are persisted in the browser. */
const PREF_KEY='sogou-promise-prefs-v2';
let importing=false,dismissUpdate=false;
function savePrefs(){try{localStorage.setItem(PREF_KEY,JSON.stringify({autoSync:state.autoSync,speed:state.speed,sort:state.sort}))}catch{}}
function loadPrefs(){try{const raw=JSON.parse(localStorage.getItem(PREF_KEY)||'null');if(raw){for(const k of ['autoSync','speed','sort'])if(raw[k]!==undefined)state[k]=raw[k]}}catch{}}
function syncMediaSession(){
 if(!('mediaSession' in navigator))return;
 const r=selected();try{
  navigator.mediaSession.playbackState=state.playing?'playing':state.activePlayback?'paused':'none';
  if(r?.url&&state.activePlayback){navigator.mediaSession.metadata=new MediaMetadata({title:'录音播放',artist:'搜狗之约',artwork:[{src:new URL('icon-512.png',location.href).href,sizes:'512x512',type:'image/png'}]})}
  else navigator.mediaSession.metadata=null;
 }catch{}
}
if('mediaSession' in navigator){
 const actions={play:()=>{if(!state.playing)play()},pause:()=>{if(state.playing)play()},seekbackward:e=>seek(state.seconds-(e.seekOffset||15)),seekforward:e=>seek(state.seconds+(e.seekOffset||15)),seekto:e=>seek(e.seekTime),stop:()=>{if(state.playing)play();seek(0)}};
 for(const [action,handler] of Object.entries(actions)){try{navigator.mediaSession.setActionHandler(action,handler)}catch{}}
}
setInterval(()=>{if(state.activePlayback)savePrefs()},5000);
addEventListener('pagehide',()=>{savePrefs()});document.addEventListener('visibilitychange',()=>{if(document.visibilityState==='hidden'){savePrefs()}});
const importRetryIDs=new Map();
async function importFiles(files){
 if(importing||!files.length)return;requireCloud();importing=true;let count=0,failed=0;
 try{for(const file of files){
  const format=file.name.split('.').pop()?.toLowerCase();
  if(!['mp3','wav','m4a','aac','flac'].includes(format)||file.size<=0||file.size>1000000000){failed++;toast('不支持的格式或文件超过 1 GB：'+file.name);continue}
  const key=[file.name,file.size,file.lastModified].join('|'),id=importRetryIDs.get(key)||requestID()+requestID();importRetryIDs.set(key,id);
  try{await new Promise((resolve,reject)=>{
   const x=new XMLHttpRequest();x.open('POST','/v1/admin/import');x.timeout=45*60*1000;x.setRequestHeader('Content-Type','application/octet-stream');x.setRequestHeader('X-CSRF-Token',session.csrf_token);x.setRequestHeader('X-Import-ID',id);x.setRequestHeader('X-Import-Name',encodeURIComponent(file.name));
   x.upload.onprogress=e=>{if(e.lengthComputable)toast(file.name+' · 上传 '+Math.floor(e.loaded/e.total*100)+'%',1500)};
   x.upload.onload=()=>toast(file.name+' · 正在验证音频，请稍候',3000);
   x.onload=()=>x.status===200?resolve():reject(Error(x.responseText.trim()||'HTTP '+x.status));x.onerror=()=>reject(Error('网络中断'));x.ontimeout=()=>reject(Error('验证超时'));x.send(file)
  });count++;importRetryIDs.delete(key)}catch(e){failed++;toast(file.name+'：'+e.message+'；可重新选择文件重试',4000)}
 }}finally{importing=false}
 if(count){go('library');state.filter='local';state.search='';await refreshAll()}
 toast('已接收 '+count+' 条录音，等待主存储验证及 AI 处理'+(failed?'；'+failed+' 条失败，可重新选择重试':''))
}
document.querySelector('#fileInput').addEventListener('change',e=>{const files=[...e.target.files];e.target.value='';importFiles(files).catch(err=>{importing=false;toast('导入失败：'+(err.message||'请重试'))})});
async function shareRecording(r){
 if(!r?.remote)return;
 openDialog('分享音频','服务器录音为私有文件，不生成公开链接。请先下载原音，再使用系统分享。','','下载',()=>{setTimeout(()=>cloudDownload(r),150)});
}
/* Installation, offline status and non-disruptive application updates. */
function installationGuide(){
 if(!PWA.installed&&!PWA.secureContext){openDialog('需要 HTTPS 安全访问','当前访问环境不支持完整 PWA 安装及离线应用壳。请自行配置可信 HTTPS 地址，再通过浏览器打开该地址安装。HTTP 不加密账号、录音及其他数据，请勿直接暴露到公网。','<p><a href="https://github.com/mike126126/SogouPromise/blob/main/docs/app-install.md" target="_blank" rel="noopener noreferrer">查看 APP 安装及 HTTPS 配置指引</a></p>','知道了',()=>true);return}
 const ios=/iPhone|iPad|iPod/.test(navigator.userAgent)||(navigator.platform==='MacIntel'&&navigator.maxTouchPoints>1);
 const mobile=/Android|iPhone|iPad|iPod/.test(navigator.userAgent)||ios;
 const desc=PWA.installed?'你当前使用的是独立应用窗口。应用支持离线启动；录音、逐字稿和总结需联网访问。':ios?'在 Safari 打开本地址，点系统分享按钮，选择“添加到主屏幕”，确认后从主屏幕启动。':mobile?'请用 Chrome、Edge 等支持 PWA 的浏览器直接打开本地址，在浏览器菜单中选择“安装应用”或“添加到主屏幕”。':'请用 Chrome 或 Edge 直接打开本地址，点击地址栏的安装图标，或打开浏览器右上角菜单 → 投射、保存和分享 → 安装此网页（浏览器版本不同，名称可能略有不同）。如果未出现安装入口，请先更新应用，并确认当前为直接打开的普通浏览器窗口。macOS Safari 可使用“添加到程序坞”。';
 openDialog('安装搜狗之约',desc,'<div class="installation-logo" style="display:flex;align-items:center;gap:12px;margin-top:20px"><img src="icon-192.png" width="58" height="58" alt="搜狗之约图标" style="border-radius:13px"><div><strong>搜狗之约</strong><div class="muted">独立窗口 · 本机启动</div></div></div>','知道了',()=>true)
}
async function installApp(){const result=await PWA.install();if(result==='manual'||result==='installed'||result==='insecure')installationGuide();else if(result==='accepted')toast('已接受应用安装请求');else if(result==='dismissed')toast('已取消安装')}
async function checkUpdate(){if(PWA.waiting){applyUpdate();return}const result=await PWA.check();toast(result==='checked'?(PWA.waiting?'发现新版本':'检查完成，当前暂无可用更新'):result==='offline'?'离线状态，联网后可检查更新':result==='unavailable'?'当前环境未能注册离线服务':'更新检查失败，请稍后重试')}
function applyUpdate(){
 if(records.some(r=>r.remote&&r.transcript?.draft)){toast('请先保存或放弃云端草稿再更新。');return}
 if(importing||dialog.open){toast('请先完成当前编辑或文件操作，再更新应用。');return}
 if(!PWA.waiting){toast('当前没有待安装的更新');return}
 openDialog('更新搜狗之约','应用将重新启动。已保存到服务器的录音、逐字稿、总结、待办状态和收藏不会受影响。请先完成正在进行的编辑、上传及保存操作。','','立即更新',async()=>{
  if(importing||records.some(r=>r.transcript?.draft)){toast('请先完成上传或保存校对草稿');return false}
  savePrefs();if(state.playing){state.playing=false;audio.pause()};dialogHistory=false;history.replaceState({...history.state,modal:false},'',location.href);PWA.apply()
 })
}
function updateNotice(){const box=document.querySelector('#pwa-notice');if(!box)return;if(PWA.waiting&&!dismissUpdate&&!dialog.open){box.innerHTML='<div class="update-notice"><strong>发现新版本</strong><p>完成当前操作后再更新，不会影响已保存到服务器的录音。</p><div class="device-action" style="margin:0"><button class="secondary" data-act="later-update">稍后</button><button class="primary" data-act="apply-update">更新</button></div></div>'}else box.innerHTML=''}
window.addEventListener('pwa-status',()=>{if(document.querySelector('.app-frame')){
 if(tabSwipe){updateNotice();return}
 // Keep focus and any open form. Updating status does not destroy an active search field.
 if(document.activeElement?.id==='searchBox'||document.activeElement?.matches?.('[data-segment-edit],[data-speaker-edit]')){document.querySelectorAll('.server-status').forEach(e=>e.innerHTML=statusMarkup())}
 else render(true);
 updateNotice();
}});
let lastOnline=PWA.online;window.addEventListener('pwa-status',()=>{if(PWA.online!==lastOnline){lastOnline=PWA.online;toast(PWA.online?'网络已恢复':'网络已断开，联网后可继续访问云端录音')}});

/* Cloud transcript review: drafts live in memory until an explicit authenticated save. */
function getSegments(r){return r?.transcript?.draft||r?.transcript?.segments||[]}
function updateActiveSegment(r){
 if(state.detailTab!=='transcript')return;
 const items=getSegments(r);
 document.querySelectorAll('[data-segment-index]').forEach(el=>{const i=Number(el.dataset.segmentIndex),seg=items[i],timed=Number.isFinite(seg?.start),next=items.slice(i+1).find(x=>Number.isFinite(x.start))?.start??(timed?seg.start+60:0);el.classList.toggle('current',timed&&state.seconds>=seg.start&&state.seconds<next)})
}
function startReview(r){
 if(!r?.transcript)return;state.speakerFilter='';r.transcript.draft=r.transcript.segments.map(x=>({...x}));render(true)
}
function discardReview(r){
 if(!r?.transcript?.draft)return;
 openDialog('放弃本次校对？','将恢复到上一次保存的转写文字，本次编辑的草稿不会保留。','','放弃修改',async()=>{
  delete r.transcript.draft;await refreshDetail(r);render(true);toast('已恢复上次保存的文字')
 })
}
function removeSegment(r,i){
 if(!r?.transcript?.draft||!r.transcript.draft[i])return;
 if(r.transcript.draft.length===1){toast('至少保留一段文字。');return}
 r.transcript.draft.splice(i,1);render(true)
}
async function copyTranscript(r){
 if(!r?.transcript?.segments?.length)return;
 const text=(r.transcript.draft||r.transcript.segments).map(x=>(Number.isFinite(x.start)?'['+fmt(x.start)+'] ':'')+(x.speaker?x.speaker+'：':'')+x.text).join('\n\n');
 try{await navigator.clipboard.writeText(text);toast('已复制全文')}catch{openDialog('复制全文','当前浏览器未允许自动访问剪贴板，请手动复制下面的文字。','<textarea readonly aria-label="全文">'+esc(text)+'</textarea>','关闭',()=>true)}
}
// The template system is a front-end prototype. No server-side AI is called.
const summaryTemplates=[
 {id:'smart',name:'智能总结',group:'工作与沟通',mark:'01',desc:'通用录音整理，提炼内容主旨与关键细节',focus:'核心内容',fields:['录音概述','关键讨论','后续安排']},
 {id:'visual',name:'图文纪要',group:'工作与沟通',mark:'02',desc:'以信息卡片和结构化要点呈现会议',focus:'信息总览',fields:['会议主题','关键结论','行动计划']},
 {id:'interview',name:'人物访谈',group:'工作与沟通',mark:'03',desc:'按主题梳理人物观点、经历与故事',focus:'访谈脉络',fields:['访谈主题','人物观点','经历与故事']},
 {id:'client',name:'客户沟通',group:'工作与沟通',mark:'04',desc:'梳理需求、反馈、共识与后续跟进',focus:'沟通要点',fields:['客户需求','交流反馈','跟进安排']},
 {id:'mentor',name:'带教复盘',group:'工作与沟通',mark:'05',desc:'归纳带教过程、经验及改进方向',focus:'带教要点',fields:['实践主题','经验方法','改进计划']},
 {id:'training',name:'培训分享',group:'学习与生活',mark:'06',desc:'提炼观点、实用方法与行动建议',focus:'学习收获',fields:['分享主题','核心观点','实践方法']},
 {id:'class',name:'课堂笔记',group:'学习与生活',mark:'07',desc:'整理知识脉络，标出重点和疑问',focus:'知识整理',fields:['课程主题','知识要点','复习提示']},
 {id:'child',name:'孩子成长',group:'学习与生活',mark:'08',desc:'保留亲子对话、日常观察与成长瞬间',focus:'成长记录',fields:['日常场景','对话与观察','值得记住的瞬间']},
 {id:'elder',name:'长辈回忆',group:'学习与生活',mark:'09',desc:'按时间与主题记录长辈讲述的往事',focus:'记忆整理',fields:['回忆主题','时间与事件','重要人物']},
 {id:'medical',name:'看诊记录',group:'学习与生活',mark:'10',desc:'整理就诊交流、明确医嘱与复诊安排',focus:'就诊整理',fields:['就诊缘由','医嘱与用药','复诊安排']}
];
function summaryPanel(r){return cloudSummary(r)}

async function boot(){
 loadPrefs();state.bound=false;
 await resumeSession();updateNotice();
}
boot().catch(e=>{lockCloud();showLogin('初始化失败，请重试连接服务器。')});
let pollRunning=false;
setInterval(async()=>{
 if(!session||!navigator.onLine||document.hidden||pollRunning||dialog.open||records.some(r=>r.remote&&r.transcript?.draft))return;
 pollRunning=true;
 try{await apiCall('/v1/admin/session');if(state.autoSync){await refreshAll();await refreshDetail(selected())}else{const r=selected(),jobs=r?.processing?.jobs||[];if(r&&['library','favorites'].includes(state.page)&&(!isMobile()||state.mobileDetail)&&(!r.processing||!jobs.some(j=>j.kind==='asr')||jobs.some(j=>['queued','running','retry'].includes(j.state))||jobs.some(j=>j.kind==='proofread'&&j.state==='done')&&!jobs.some(j=>j.kind==='summary'&&j.template==='general')))await refreshDetail(r)}}catch(e){if(session)remoteFailure=errorText(e)}finally{pollRunning=false}
},5000);
window.addEventListener('online',()=>{if(session)syncCloud();else if(resumeOnReconnect)resumeSession()});
window.addEventListener('beforeunload',e=>{if(records.some(r=>r.remote&&r.transcript?.draft)){e.preventDefault();e.returnValue=''}});

