'use strict';
const icons = {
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
const demoRecords=[
{id:1,title:'周一项目会议',date:'2026-12-07',time:'09:30',duration:2258,size:'35.2 MB',fav:true,device:'搜狗 E1',format:'WAV',filename:'20261207_093000.wav'},
{id:2,title:'产品体验与灵感记录',date:'2026-12-07',time:'08:15',duration:872,size:'13.6 MB',fav:false,device:'搜狗 E1',format:'WAV',filename:'20261207_081500.wav'},
{id:3,title:'周末随想',date:'2026-12-06',time:'21:42',duration:1265,size:'19.7 MB',fav:false,device:'搜狗 E1',format:'WAV',filename:'20261206_214200.wav'},
{id:4,title:'与朋友的咖啡馆谈话',date:'2026-12-06',time:'15:08',duration:3436,size:'53.7 MB',fav:true,device:'搜狗 E1',format:'WAV',filename:'20261206_150800.wav'},
{id:5,title:'阅读笔记 · 关于专注',date:'2026-12-05',time:'20:36',duration:681,size:'10.6 MB',fav:false,device:'搜狗 E1',format:'WAV',filename:'20261205_203600.wav'},
{id:6,title:'现场访谈录音',date:'2026-12-05',time:'14:23',duration:1928,size:'30.1 MB',fav:false,device:'搜狗 E1',format:'WAV',filename:'20261205_142300.wav'},
{id:7,title:'通勤时的思考',date:'2026-12-04',time:'07:57',duration:442,size:'6.9 MB',fav:false,device:'搜狗 E1',format:'WAV',filename:'20261204_075700.wav'},
{id:8,title:'工作复盘',date:'2026-12-03',time:'19:18',duration:1052,size:'16.4 MB',fav:false,device:'搜狗 E1',format:'WAV',filename:'20261203_191800.wav'}
];
const meetingSample=[
 {start:0,speaker:'说话人 1',text:'今天我们先同步一下项目的整体进度，再确认这一周需要优先推进的事项。'},
 {start:32,speaker:'说话人 2',text:'目前主要功能已经完成，接下来需要再做一次体验测试，把几个关键流程梳理清楚。'},
 {start:76,speaker:'说话人 1',text:'好的，我们先聚焦录音同步和文件管理。用户打开应用之后，应该能够快速找到自己的录音。'},
 {start:118,speaker:'说话人 2',text:'转写之后也要保留原始音频，方便回听和校对。尤其是人名、专业术语，这些地方需要仔细核对。'},
 {start:192,speaker:'说话人 1',text:'那我们把本周的任务记录下来，逐项验证。下次会议再确认验收情况。'}
];
function sampleFor(r){return {source:'demo',status:'ready',segments:(r.id===1?meetingSample:[{start:0,speaker:'说话人 1',text:'这是「'+r.title+'」的转写界面示例。'},{start:Math.min(22,r.duration/4),speaker:'说话人 1',text:'可以点击时间点回到对应播放位置，并逐段修正识别文字。'},{start:Math.min(65,r.duration/2),speaker:'说话人 1',text:'校对完成后，保存修改即可在本机继续查看。'}]).map(x=>({...x}))}}
function withInitialTranscript(r){return r.id===1&&!r.blob&&r.transcript===undefined?{...r,transcript:sampleFor(r)}:r}
let records=demoRecords.map(x=>withInitialTranscript({...x}));
const PWA=window.PromisePWA; const VERSION='4.0.8';
let state={page:'library',filter:'all',search:'',sort:'new',selection:1,mobileDetail:false,playing:false,seconds:0,speed:1,menu:false,bound:true,autoSync:true,wifiOnly:true,activePlayback:false,detailTab:'summary',speakerFilter:''};
let audio=new Audio(), currentAudioId=null, toastTimer=null, sortMenu=null, mobileListScroll=0;
const app=document.querySelector('#app'), dialog=document.querySelector('#dialog');
const isMobile=()=>window.matchMedia('(max-width: 800px)').matches;
const selected=()=>records.find(r=>r.id===state.selection);
const fmt=n=>{n=Math.max(0,Math.floor(n||0));let h=Math.floor(n/3600),m=Math.floor(n/60)%60,s=n%60;return (h?h+':':'')+String(m).padStart(2,'0')+':'+String(s).padStart(2,'0')};
const dt=d=>d.replaceAll('-','.');
function toast(msg){const t=document.querySelector('#toast');t.textContent=msg;t.classList.add('show');clearTimeout(toastTimer);toastTimer=setTimeout(()=>t.classList.remove('show'),2700)}
function brand(){return '<div class="brand"><div class="brand-mark"><img src="logo.webp" alt=""></div><div class="brand-text"><strong>搜狗之约</strong><small>SOGOU PROMISE</small></div></div>'}
const navigation=[['library','library','录音库'],['favorites','star','我的收藏'],['devices','device','设备管理'],['settings','settings','设置']];
function navButton(p,ic,label){return '<button class="nav-button '+(state.page===p?'active':'')+'" data-nav="'+p+'" title="'+label+'">'+icon(ic)+'<span class="nav-label">'+label+'</span>'+(p==='library'?'<span class="nav-count">'+records.length+'</span>':p==='favorites'?'<span class="nav-count">'+records.filter(r=>r.fav).length+'</span>':'')+'</button>'}
function sidebar(){return '<aside class="sidebar">'+brand()+'<div class="section-caption">资料库</div>'+navButton(...navigation[0])+navButton(...navigation[1])+'<div class="section-caption">工作台</div>'+navButton(...navigation[2])+navButton(...navigation[3])+'<div class="sidebar-bottom"><div class="device-mini"><div class="device-row"><span class="device-symbol">'+icon('device')+'</span><span>'+(state.bound?'搜狗 E1':'未绑定设备')+'</span></div><div class="device-sub"><span class="status-dot" style="'+(state.bound?'':'background:#B6ADA4')+'"></span>'+(state.bound?'已连接 · 演示':'绑定后可同步录音')+'</div></div><div class="sidebar-foot">个人开源项目<br>版本 '+VERSION+'<br><button data-act="install">'+icon('install')+(PWA.installed?'已安装':'安装应用')+'</button></div></div></aside>'}
function connectionLabel(){return PWA.online?(PWA.installed?'独立应用':'在线 · 演示'):'离线模式'}
function statusMarkup(){return '<span class="pill '+(!PWA.online?'off':'')+'"><i class="status-dot"></i>'+connectionLabel()+'</span>'}
function topbar(){let name=navigation.find(n=>n[0]===state.page)?.[2]||'录音库',library=['library','favorites'].includes(state.page);return '<header class="topbar '+(library?'library-topbar':'')+'">'+(library?'<div class="compact-title"><h1>'+name+'</h1><span>'+records.filter(r=>state.page!=='favorites'||r.fav).length+' 条录音</span></div>':'<div class="breadcrumbs"><span>工作台</span>'+icon('chevron','tiny')+'<span class="current">'+name+'</span></div>')+'<div class="topbar-right"><div class="server-status">'+statusMarkup()+'</div>'+(library?'<button class="primary" data-act="import">'+icon('upload')+'导入录音</button>':'')+'</div></header>'}
function mobileHeader(){return '<header class="mobile-header">'+brand()+'<div class="server-status">'+statusMarkup()+'</div></header>'}
function mobileNav(){return '<nav class="mobile-nav" aria-label="主要导航">'+navigation.map(([p,ic,label])=>'<button class="'+(state.page===p?'active':'')+'" data-nav="'+p+'"><span class="mobile-icon">'+icon(ic)+'</span><span>'+label.replace('我的','').replace('管理','')+'</span></button>').join('')+'</nav>'}
function intro(title,subtitle,action=''){return '<div class="intro"><div><div class="eyebrow">SOGOU PROMISE</div><h1>'+title+'</h1><p>'+subtitle+'</p></div>'+action+'</div>'}
function filtered(){let a=records.filter(r=>{const q=state.search.trim().toLowerCase();return (state.page!=='favorites'||r.fav)&&(state.filter!=='device'||r.device==='搜狗 E1')&&(state.filter!=='local'||r.device!=='搜狗 E1')&&(!q||(r.title+' '+r.filename+' '+r.date+' '+r.device).toLowerCase().includes(q))});return a.sort((x,y)=>state.sort==='long'?y.duration-x.duration:state.sort==='old'?(x.date+x.time).localeCompare(y.date+y.time):(y.date+y.time).localeCompare(x.date+x.time))}
function dateLabel(date){let desc=date==='2026-12-07'?'12月7日 · 周一':date==='2026-12-06'?'12月6日 · 周日':date==='2026-12-05'?'12月5日 · 周六':date.replace(/^\d{4}-/,'').replace('-','月')+'日';return desc}
function recordList(){let a=filtered();if(!a.length)return '<div class="empty-state"><div class="empty-symbol">'+icon('search')+'</div><strong>没有找到录音</strong><span>试试其他关键词或筛选条件。</span></div>';
let last='', out='';for(const r of a){if(state.sort==='long'){if(!last){out+='<div class="date-heading">按录音时长排序</div>';last='long'}}else if(r.date!==last){last=r.date;out+='<div class="date-heading"><span>'+dateLabel(r.date)+'</span><span>'+a.filter(x=>x.date===r.date).length+' 条</span></div>'}
out+='<button class="record '+(state.selection===r.id?'selected':'')+'" data-record="'+r.id+'" aria-label="'+esc(r.title)+'"><span class="record-icon">'+icon('wave')+'</span><span class="record-main"><span class="record-title">'+esc(r.title)+'</span><span class="record-meta"><span>'+r.time+'</span><i class="mini-dot"></i><span>'+esc(r.device)+'</span><i class="mini-dot"></i><span>'+esc(r.format)+'</span>'+(r.transcript?.segments?.length?'<i class="mini-dot"></i><span class="record-transcript-status">'+(r.transcript.status==='reviewed'?'已校对':'已转写')+'</span>':'')+'</span></span><span class="record-end"><span>'+fmt(r.duration)+'</span>'+(r.fav?icon('star','star on'):icon('checkcircle'))+'</span></button>'}
return out}
function listPanel(){let filters=[['all','全部'],['device','设备录音'],['local','本地导入']];return '<section class="panel list-panel"><div class="list-head"><div class="list-toolbar"><label class="search">'+icon('search')+'<input id="searchBox" type="search" placeholder="搜索录音名称…" aria-label="搜索录音" value="'+esc(state.search)+'"></label><button class="icon-button" data-act="sort" title="排序" aria-label="排序">'+icon('sort')+'</button></div><div class="list-filter">'+filters.map(([id,l])=>'<button class="filter '+(state.filter===id?'active':'')+'" data-filter="'+id+'">'+l+'</button>').join('')+'<button class="sort" data-act="sort">'+({'new':'最新','old':'最早','long':'时长'}[state.sort])+icon('down','tiny')+'</button></div></div><div class="list-scroll" id="recordList">'+recordList()+'</div><div class="list-foot"><span id="listCount">共 '+filtered().length+' 条录音</span><span>本地资料 · 演示</span></div></section>'}
function waveBars(r){let a='';for(let i=0;i<82;i++){let h=13+Math.abs(Math.sin(i*.84+Number(r.id)*.3)*Math.cos(i*.19))*40+Math.abs(Math.sin(i*1.92))*28;h=Math.min(90,h*(.75+.25*Math.sin(i*.11+1)));a+='<span class="bar '+(i/82<state.seconds/Math.max(r.duration,1)?'played':'')+'" style="--h:'+h.toFixed(1)+'%"></span>'}return a}
function detail(r){if(!r)return '<section class="panel detail-panel"><div class="empty-state" style="height:100%"><div class="empty-symbol">'+icon('wave')+'</div><strong>选择一条录音</strong><span>在这里播放录音并查看文件详情。</span></div></section>';
let menu=state.menu?'<div class="action-menu" role="menu"><button data-act="rename">'+icon('edit')+'重命名</button><button data-act="download">'+icon('download')+'下载原音</button><button data-act="share">'+icon('share')+'分享音频</button><button class="danger" data-act="delete">'+icon('trash')+'删除录音</button></div>':'';
return '<section class="panel detail-panel"><div class="detail-top"><button class="back-mobile" data-act="back">'+icon('back')+(state.page==='favorites'?'收藏':'录音库')+'</button><span class="label-caps">录音详情</span><div class="detail-actions"><button class="icon-button plain" data-act="favorite" title="'+(r.fav?'取消收藏':'收藏')+'" aria-label="'+(r.fav?'取消收藏':'收藏')+'">'+icon('star',r.fav?'star on':'')+'</button><button class="icon-button plain" data-act="download" title="下载原音" aria-label="下载原音">'+icon('download')+'</button><button class="icon-button plain" data-act="menu" title="更多操作" aria-label="更多操作">'+icon('more')+'</button></div></div>'+menu+'<h2 class="detail-heading">'+esc(r.title)+'</h2><div class="detail-meta"><span>'+icon('calendar')+dt(r.date)+' '+r.time+'</span><span>'+icon('device')+esc(r.device)+'</span><span>'+icon('clock')+fmt(r.duration)+'</span></div><div class="player"><div class="audio-label"><span>音频播放</span><span class="tag">'+(r.url?'本地音频 · 示意波形':'示例波形 · 无音频')+'</span></div><div class="waveform" id="waveform" role="slider" tabindex="0" aria-label="播放进度" aria-valuemin="0" aria-valuemax="'+r.duration+'" aria-valuenow="'+Math.floor(state.seconds)+'">'+waveBars(r)+'<span class="playhead" id="playhead" style="left:'+Math.min(99.8,100*state.seconds/Math.max(1,r.duration))+'%"></span></div><div class="time-line"><strong id="currentTime">'+fmt(state.seconds)+'</strong><span>'+fmt(r.duration)+'</span></div><div class="controls"><button class="speed-button" data-act="speed" title="播放速度">'+String(state.speed)+'×</button><button class="control" data-act="rewind" title="后退 15 秒" aria-label="后退 15 秒">'+icon('skipback')+'</button><button class="play-button" data-act="play" id="playBtn" title="'+(state.playing?'暂停':'播放')+'" aria-label="'+(state.playing?'暂停':'播放')+'">'+icon(state.playing?'pause':'play')+'</button><button class="control" data-act="forward" title="前进 15 秒" aria-label="前进 15 秒">'+icon('skipforward')+'</button><button class="control" data-act="download" title="下载原音" aria-label="下载原音">'+icon('download')+'</button></div></div>'+detailTabs(r)+(state.detailTab==='summary'?summaryPanel(r):state.detailTab==='transcript'?transcriptPanel(r):fileInfo(r))+'</section>'}
function fileInfo(r){return '<div class="detail-section" id="file-panel" role="tabpanel" aria-label="文件信息"><h3>文件信息</h3><div class="details-grid"><div class="detail-field"><span>文件名称</span><strong>'+esc(r.filename)+'</strong></div><div class="detail-field"><span>文件大小</span><strong>'+esc(r.size)+'</strong></div><div class="detail-field"><span>音频格式</span><strong>'+esc(r.format)+'</strong></div><div class="detail-field"><span>来源</span><strong>'+esc(r.device)+'</strong></div></div></div><div class="detail-foot"><span class="synced">'+icon('checkcircle')+(r.url?(r.cached?'已保存在本机 · 可离线播放':'仅此会话 · 未缓存'):'设备同步记录（示例）')+'</span><span>原始文件</span></div>'}
function detailTabs(r){const tabs=[['summary','智能总结'],['transcript','逐字稿校对'],['file','文件信息']];return '<div class="detail-tabs" role="tablist" aria-label="录音详情">'+tabs.map(([id,label])=>{const active=state.detailTab===id;const button='<button class="detail-tab '+(active?'active':'')+'" role="tab" aria-selected="'+active+'" aria-controls="'+id+'-panel" data-detail-tab="'+id+'">'+label+'</button>';return id==='summary'?'<div class="summary-tab-group '+(active?'active':'')+'" role="presentation">'+button+'<button class="summary-dropdown" data-act="choose-template" aria-label="选择总结模板" title="选择总结模板" aria-haspopup="dialog">'+icon('down','tiny')+'</button></div>':button}).join('')+'</div>'}
function transcriptPanel(r){
 const t=r.transcript;
 if(!t||(!t.segments?.length&&!t.draft?.length))return '<section class="transcript" id="transcript-panel" role="tabpanel" aria-label="逐字稿校对"><div class="transcript-empty">'+icon('transcript')+'<strong>语音转文字</strong><p>将录音转换为文字，按段落回听、编辑并校对。'+(r.blob?'当前原型尚未接入真实语音识别服务，你可以添加已有文字。':'此录音为示例，可体验转写与校对流程。')+'</p><div class="device-action"><button class="primary" data-act="start-transcript">'+icon('transcript')+(r.blob?'开始转写':'体验转写')+'</button><button class="secondary" data-act="add-transcript">添加文字</button></div></div></section>';
 const editing=Array.isArray(t.draft),items=editing?t.draft:t.segments;
 const speakers=[...new Set(items.map(speakerName))];const filter=editing?'':state.speakerFilter;if(filter&&!speakers.includes(filter))state.speakerFilter='';
 const status=editing?'校对中':t.status==='reviewed'?'校对已完成':'已转写 · 待校对';
 const source=t.source==='demo'?'示例文字 · 非真实语音识别':'本机添加的转写文字';
 return '<section class="transcript" id="transcript-panel" role="tabpanel" aria-label="逐字稿校对"><div class="transcript-toolbar"><div class="transcript-status"><strong>'+status+'</strong><span>'+source+' · '+items.length+' 段</span></div><div class="transcript-actions">'+(!editing?'<label class="speaker-select"><span class="sr-only">筛选说话人</span><select id="speakerFilter"><option value="">全部说话人</option>'+speakers.map(n=>'<option value="'+esc(n)+'" '+(state.speakerFilter===n?'selected':'')+'>'+esc(n)+'</option>').join('')+'</select></label>':'')+(editing?'<button class="secondary" data-act="discard-review">取消</button><button class="primary" data-act="save-review">'+icon('check')+'保存校对</button>':'<button class="secondary" data-act="copy-transcript">'+icon('copy')+'复制全文</button><button class="primary" data-act="review">'+icon('edit')+'开始校对</button>')+'</div></div>'+(editing?'<div class="draft-note">编辑内容先保存在本机草稿，保存校对后成为正式文字。</div>':'')+'<div class="segments">'+items.map((seg,i)=>!editing&&state.speakerFilter&&speakerName(seg)!==state.speakerFilter?'':segmentMarkup(seg,i,editing,items,r)).join('')+'</div>'+(editing?'<button class="text-button" data-act="add-segment">'+icon('plus','tiny')+'新增段落</button>':'')+'<div class="transcript-footer">'+(t.source==='demo'?'示例转写用于演示校对交互。':'文字与录音一起保存在本机，可离线查看和校对。')+'</div></section>'
}
function speakerName(seg){return seg.speaker?.trim()||'未指定说话人'}
function timecode(n){return String(Math.floor(n/3600)).padStart(2,'0')+':'+String(Math.floor(n/60)%60).padStart(2,'0')+':'+String(Math.floor(n)%60).padStart(2,'0')}
function segmentMarkup(seg,i,editing,items,r){
 const timed=Number.isFinite(seg.start),next=items.slice(i+1).find(x=>Number.isFinite(x.start))?.start??(timed?seg.start+60:0),current=timed&&state.seconds>=seg.start&&state.seconds<next;
 const name=speakerName(seg),names=[...new Set(items.map(speakerName))],n=names.indexOf(name);
 return '<article class="segment '+(current?'current':'')+'" data-segment-index="'+i+'" data-start="'+(timed?seg.start:'')+'"><div class="speaker-avatar speaker-'+(n%4)+'" aria-hidden="true">'+(name==='未指定说话人'?'—':n+1)+'</div><div class="segment-content"><div class="segment-meta">'+(editing?'<input class="speaker-edit" data-speaker-edit="'+i+'" maxlength="80" aria-label="第 '+(i+1)+' 段说话人" placeholder="说话人名称" value="'+esc(seg.speaker||'')+'">':'<strong class="speaker-name">'+esc(name)+'</strong>')+'<button class="segment-time" data-act="seek-segment" data-index="'+i+'" '+(timed?'':'disabled')+' aria-label="'+(timed?'定位到 '+timecode(seg.start):'尚未标记时间')+'">'+(timed?icon('play')+timecode(seg.start):'未定位')+'</button>'+(editing?'<button class="text-button segment-mark" data-act="mark-segment" data-index="'+i+'" title="用当前播放位置标记此段">标记时间</button><button class="remove-segment" data-act="remove-segment" data-index="'+i+'" aria-label="删除第 '+(i+1)+' 段">删除</button>':'')+'</div>'+(editing?'<textarea data-segment-edit="'+i+'" aria-label="第 '+(i+1)+' 段转写文字" maxlength="8000" rows="3" placeholder="输入或修正这一段文字">'+esc(seg.text)+'</textarea>':'<p class="segment-text">'+esc(seg.text)+'</p>')+'</div></article>'
}
function libraryPage(){let isFav=state.page==='favorites';let a=filtered();let r=selected();if(!r||(!state.activePlayback&&!a.some(x=>x.id===r.id))){stopPlayback();state.selection=a[0]?.id??null;state.detailTab='summary';state.speakerFilter='';state.seconds=0;r=selected();if(!r)state.mobileDetail=false}
return '<div class="main-inner library-layout '+(state.mobileDetail?'mobile-detail':'')+'">'+intro(isFav?'我的收藏':'录音库',isFav?'收藏的重要录音，随时回听。':'你的声音，始终由你掌握。','<button class="primary" data-act="import">'+icon('upload')+'导入录音</button>')+'<button class="mobile-device-status" data-nav="devices"><span class="mobile-dev-left">'+icon('device')+'<span>'+(state.bound?'搜狗 E1':'未绑定设备')+'<br><small>'+(state.bound?'已连接 · 演示':'前往设备管理进行绑定')+'</small></span></span>'+icon('chevron')+'</button><div class="workspace-grid">'+listPanel()+detail(r)+'</div></div>'}
function row(label,value,desc=''){return '<div class="info-row"><div><div class="row-label">'+label+'</div>'+(desc?'<div class="row-detail">'+desc+'</div>':'')+'</div><span class="value">'+value+'</span></div>'}
function toggleRow(label,desc,key){return '<div class="info-row"><div><div class="row-label">'+label+'</div><div class="row-detail">'+desc+'</div></div><button class="toggle '+(state[key]?'on':'')+'" role="switch" aria-checked="'+state[key]+'" aria-label="'+label+'" data-toggle="'+key+'"></button></div>'}
function devicePage(){return '<div class="main-inner">'+intro('设备管理','管理连接到自托管服务的录音设备。','<button class="primary" data-act="bind">'+icon('plus')+'绑定设备</button>')+'<div class="page-scroll"><div class="settings-layout"><div><section class="panel section-card"><h2>我的设备</h2><p>连接状态与设备信息。</p>'+(state.bound?'<div class="big-device"><img class="device-photo" src="device-e1.webp" alt="搜狗录音笔 E1 黑色产品图" width="59" height="120"><div class="device-info"><h3>搜狗录音笔 E1</h3><div class="muted">设备编号：E1-••••-08F2</div><span class="pill"><i class="status-dot"></i>已连接 · 演示</span></div></div>'+row('最近同步','2026.12.07 09:31')+row('已同步录音',records.filter(r=>r.device==='搜狗 E1').length+' 条')+row('固件版本','Sogou Promise（示例）')+'<div class="device-action"><button class="secondary" data-act="sync">'+icon('refresh')+'同步状态</button><button class="secondary danger" data-act="unbind">解除绑定</button></div>':'<div class="empty-state"><span class="empty-symbol">'+icon('device')+'</span><strong>还没有绑定设备</strong><span>使用录音笔绑定页面提供的绑定信息。</span><button class="primary" data-act="bind">绑定设备</button></div>')+'</section></div><div><section class="panel section-card"><h2>关于连接</h2><p>自托管模式下，你的数据保存在自己的服务器。</p><div class="callout">'+icon('shield')+'<br>本页面是独立 UI 设计原型，设备状态为模拟数据，操作不会影响真实录音笔。</div></section></div></div></div></div>'}
// Settings disclosures are presentation state, not user preferences.
const settingsExpanded=new Set();
function settingsDisclosure(key,label,caption,symbol,body){
 return '<details class="settings-disclosure" data-settings-detail="'+key+'"'+(settingsExpanded.has(key)?' open':'')+'><summary><span class="settings-row-icon">'+icon(symbol)+'</span><span class="settings-row-copy"><strong>'+label+'</strong>'+(caption?'<small>'+caption+'</small>':'')+'</span>'+icon('down','settings-chevron')+'</summary><div class="settings-disclosure-body">'+body+'</div></details>'
}
function settingsPage(){
 const files=records.filter(r=>r.blob),bytes=files.reduce((a,r)=>a+(r.blob?.size||0),0),cached=files.filter(r=>r.cached).length;
 const installState=PWA.installed?'独立应用模式':PWA.installEvent?'可以安装':'浏览器尚未提供安装入口';
 const manifestState=PWA.manifestStatus==='ready'?'读取正常':PWA.manifestStatus==='auth'?'登录凭据无效，请重新登录':PWA.manifestStatus==='checking'?'检查中…':PWA.manifestStatus==='invalid'?'清单格式不正确':'清单暂无法读取';
 const offlineState=PWA.ready?'已缓存 · 可离线打开':PWA.error?'缓存未就绪':PWA.supported?'准备中…':'当前环境不支持';
 const storageState=localReady?'可用':localError?'存储不可用':'准备中…';
 return '<div class="main-inner settings-page"><div class="settings-heading"><h1>设置</h1><p>管理应用、连接和本机资料。</p></div><div class="page-scroll settings-scroll"><div class="settings-content">'+
 '<section class="settings-section" aria-labelledby="settings-app"><h2 id="settings-app">应用</h2><div class="settings-group">'+
 '<div class="settings-app-header"><div class="settings-app-brand"><img src="logo.webp" width="48" height="48" alt=""><div><h3>搜狗之约 <span class="settings-version">v'+VERSION+'</span></h3><p>'+installState+'</p></div></div><div class="settings-app-actions"><button class="primary" data-act="install">'+icon('install')+(PWA.installed?'安装说明':'安装应用')+'</button><button class="secondary" data-act="check-update">'+icon('refresh')+(PWA.checking?'检查中…':PWA.waiting?'新版本可用':'检查更新')+'</button></div></div>'+
 settingsDisclosure('diagnostics','应用状态与诊断',PWA.ready&&PWA.manifestStatus==='ready'?'离线启动已就绪':'查看安装与缓存状态','info',
 row('安装状态',installState)+row('安装清单',manifestState)+row('应用版本',VERSION)+row('离线应用壳',offlineState)+row('当前网络',PWA.online?'在线':'离线'))+
 '</div></section>'+
 '<section class="settings-section" aria-labelledby="settings-connect"><div class="settings-section-title"><h2 id="settings-connect">连接与同步</h2><span class="settings-context">演示模式</span></div><div class="settings-group">'+
 '<div class="settings-server-row"><span class="settings-row-icon">'+icon('server')+'</span><div class="settings-row-copy"><strong>服务器地址</strong><small class="settings-server-address">'+esc(window.location.origin)+'</small></div></div>'+
 toggleRow('自动同步','连接后自动更新录音列表。','autoSync')+
 toggleRow('仅 Wi-Fi 同步','仅在 Wi-Fi 网络下同步录音文件。','wifiOnly')+
 '</div><p class="settings-footnote">连接与同步偏好将在正式服务端接入后生效。</p></section>'+
 '<section class="settings-section" aria-labelledby="settings-local"><h2 id="settings-local">本机资料</h2><div class="settings-group">'+
 '<div class="settings-local-overview"><span class="settings-row-icon">'+icon('folder')+'</span><div class="settings-row-copy"><strong>已缓存的录音</strong><small>仅保存在此浏览器，不会上传至服务器</small></div><div class="settings-local-count"><strong>'+cached+' 条</strong><small>'+(bytes?(bytes/1048576).toFixed(2)+' MB':'尚未导入')+'</small></div></div>'+
 settingsDisclosure('backup','备份与迁移','导出、导入本地资料','download','<p class="settings-explainer">可以带着录音、转写、名称、收藏和设置迁移至另一浏览器。正式账号与服务端尚未接入，账号合并待联调。</p><div class="settings-detail-actions"><button class="secondary" data-act="export-backup">'+icon('download')+'导出本地备份</button><button class="secondary" data-act="import-backup">'+icon('upload')+'导入备份</button></div>')+
 settingsDisclosure('storage','存储与隐私','本地数据库 · 资料保护','shield',
 row('本地数据库',storageState)+row('私密资料','仅本浏览器','不会缓存服务器接口、登录信息或远端音频；本地文件受浏览器配置文件保护，不额外加密。')+'<div class="settings-detail-actions"><button class="secondary" data-act="protect-storage">'+icon('shield')+'保护本地资料</button></div><div class="settings-danger-row"><div><strong>清除本机录音</strong><small>仅清除本机导入的录音，请先备份。</small></div><button class="secondary danger" data-act="clear-local">清除录音</button></div>')+
 '</div></section>'+
 '<section class="settings-section settings-about" aria-label="关于搜狗之约"><div class="settings-group">'+
 settingsDisclosure('about','关于搜狗之约','个人公益开源项目','info','<div class="settings-about-copy"><p class="settings-explainer">搜狗之约（SogouPromise）是一个民间组织的非官方非盈利的个人开源项目。</p><p class="settings-explainer">项目以不改动、不破坏原厂系统及原有录音能力为原则，通过在录音笔上安装轻量级辅助程序，配合自托管云端服务，重新连接录音设备，恢复录音同步与管理能力，并逐步完善语音转写、智能总结等功能，力求带来媲美乃至超越原版系统的使用体验。</p><p class="settings-about-motto">让设备重新发声，让声音与数据始终由你掌握。</p></div><a class="settings-repo-link" href="https://github.com/mike126126/SogouPromise" target="_blank" rel="noopener noreferrer"><span class="settings-row-icon">'+icon('link')+'</span><span class="settings-row-copy"><strong>GitHub 项目仓库</strong><small>github.com/mike126126/SogouPromise</small></span><span class="settings-repo-action">访问仓库</span></a>'+row('项目类型','个人公益项目 · 计划免费开源')+row('版本',VERSION)+'<p class="settings-footnote settings-about-note">当前为 PWA 高保真原型；设备连接和远端同步为模拟，真实音频可通过本地导入体验。</p>')+
 '</div></section></div></div></div>'
}
function miniPlayer(){const r=selected();if(!state.activePlayback||!r||(isMobile()&&state.mobileDetail)||(!isMobile()&&['library','favorites'].includes(state.page)))return '';return '<div class="mini-player"><div class="mini-progress"><span id="miniProgress" style="width:'+Math.min(100,state.seconds/Math.max(1,r.duration)*100)+'%"></span></div>'+icon('wave')+'<button class="mini-title" data-act="open-mini">'+esc(r.title)+'<small><span id="miniTime">'+fmt(state.seconds)+'</span> / '+fmt(r.duration)+'</small></button><button class="play-button" id="miniPlayBtn" data-act="play" aria-label="'+(state.playing?'暂停':'播放')+'">'+icon(state.playing?'pause':'play')+'</button></div>'}
function render(preserve=false){const settingsScroll=document.querySelector('.settings-scroll')?.scrollTop??0;document.querySelectorAll('[data-settings-detail]').forEach(d=>{if(d.open)settingsExpanded.add(d.dataset.settingsDetail);else settingsExpanded.delete(d.dataset.settingsDetail)});let oldScroll=document.querySelector('#recordList')?.scrollTop??0;let mainScroll=document.querySelector('.main')?.scrollTop??0;let detailScroll=document.querySelector('.detail-panel')?.scrollTop??0;app.innerHTML='<div class="app-frame '+(state.mobileDetail?'is-detail':'')+'">'+sidebar()+mobileHeader()+'<div class="workspace">'+topbar()+'<main class="main">'+(state.page==='devices'?devicePage():state.page==='settings'?settingsPage():libraryPage())+'</main>'+miniPlayer()+'</div>'+mobileNav()+'</div>';document.title='搜狗之约 · '+(navigation.find(n=>n[0]===state.page)?.[2]||'录音库');if(preserve){let list=document.querySelector('#recordList');if(list)list.scrollTop=oldScroll;let main=document.querySelector('.main');if(main)main.scrollTop=mainScroll;const d=document.querySelector('.detail-panel');if(d)d.scrollTop=detailScroll;const settingsPane=document.querySelector('.settings-scroll');if(settingsPane)settingsPane.scrollTop=settingsScroll}}
function updateProgress(){const r=selected();if(!r)return;updateActiveSegment(r);let n=Math.min(99.8,state.seconds/Math.max(1,r.duration)*100),head=document.querySelector('#playhead'),t=document.querySelector('#currentTime'),wave=document.querySelector('#waveform');if(head)head.style.left=n+'%';if(t)t.textContent=fmt(state.seconds);const mp=document.querySelector('#miniProgress'),mt=document.querySelector('#miniTime');if(mp)mp.style.width=n+'%';if(mt)mt.textContent=fmt(state.seconds);if(wave){wave.setAttribute('aria-valuenow',Math.floor(state.seconds));wave.querySelectorAll('.bar').forEach((el,i)=>el.classList.toggle('played',i/82*100<n))}}
function updatePlay(){for(const b of document.querySelectorAll('#playBtn,#miniPlayBtn')){b.innerHTML=icon(state.playing?'pause':'play');b.title=state.playing?'暂停':'播放';b.setAttribute('aria-label',b.title)}syncMediaSession();savePrefs()}
function stopPlayback(){state.playing=false;state.activePlayback=false;audio.pause();currentAudioId=null;syncMediaSession()}
function seek(n){const r=selected();if(!r)return;state.seconds=Math.min(r.duration,Math.max(0,n));if(r.url&&currentAudioId===r.id&&Number.isFinite(audio.duration))audio.currentTime=Math.min(state.seconds,audio.duration);updateProgress();savePrefs()}
function play(){const r=selected();if(!r)return;if(state.playing){state.playing=false;audio.pause();updatePlay();return}if(state.seconds>=r.duration)state.seconds=0;state.playing=true;state.activePlayback=true;if(r.url){if(currentAudioId!==r.id){audio.src=r.url;currentAudioId=r.id}audio.playbackRate=state.speed;try{audio.currentTime=state.seconds}catch{}audio.play().catch(()=>{state.playing=false;updatePlay();toast('无法播放该音频格式。')})}else{toast('演示播放：仅模拟进度，无实际音频。')}render(true);updatePlay()}
audio.addEventListener('timeupdate',()=>{if(currentAudioId===state.selection){state.seconds=audio.currentTime;updateProgress()}});audio.addEventListener('ended',()=>{state.playing=false;updatePlay()});
setInterval(()=>{const r=selected();if(state.playing&&r&&!r.url){state.seconds=Math.min(r.duration,state.seconds+.25*state.speed);if(state.seconds>=r.duration){state.playing=false;updatePlay()}updateProgress()}},250);
let dialogHistory=false,closingFromPop=false;
function openDialog(title,description,body,button,onConfirm){
 if(dialog.open)dialog.close();
 dialog.innerHTML='<form method="dialog"><h2>'+title+'</h2><p>'+description+'</p>'+body+'<div class="dialog-actions"><button type="button" class="secondary" data-cancel>取消</button><button type="submit" class="primary">'+button+'</button></div></form>';
 dialog.querySelector('[data-cancel]').onclick=()=>dialog.close();
 dialog.querySelector('form').onsubmit=async e=>{e.preventDefault();const b=dialog.querySelector('[type=submit]');b.disabled=true;try{if(await onConfirm(dialog)!==false)dialog.close()}catch(err){toast('操作未完成：'+(err?.message||'请重试'))}finally{if(b.isConnected)b.disabled=false}};
 history.pushState({...history.state,modal:true},'',location.href);dialogHistory=true;dialog.showModal()
}
dialog.addEventListener('close',()=>{if(dialogHistory&&!closingFromPop&&history.state?.modal){dialogHistory=false;history.back()}else dialogHistory=false;closingFromPop=false;setTimeout(updateNotice,0)});
function go(page,push=true){flushTranscriptDrafts();if(page===state.page&&!state.mobileDetail)return;state.page=page;state.filter='all';state.search='';state.mobileDetail=false;state.menu=false;if(push)history.pushState({page},'',location.pathname+location.search+'#'+page);render();savePrefs()}
function openRecording(id){if(state.selection!==id){flushTranscriptDrafts();state.detailTab='summary';state.speakerFilter='';stopPlayback();state.selection=id;state.seconds=0;state.speed=1}state.menu=false;if(isMobile()){mobileListScroll=document.querySelector('.main')?.scrollTop||0;state.mobileDetail=true;history.pushState({page:state.page,record:id,returnToList:true},'',location.pathname+location.search+'#'+state.page+'/record/'+id)}render(true);const dp=document.querySelector('.detail-panel');if(dp)dp.scrollTop=0;if(isMobile())document.querySelector('.main').scrollTop=0;savePrefs()}
function goBack(){flushTranscriptDrafts();if(state.mobileDetail){state.mobileDetail=false;state.menu=false;if(history.state?.returnToList)history.back();else {history.replaceState({page:state.page},'',location.pathname+location.search+'#'+state.page);render();document.querySelector('.main').scrollTop=mobileListScroll}}}
window.addEventListener('popstate',e=>{flushTranscriptDrafts();if(dialog.open){closingFromPop=true;dialogHistory=false;dialog.close();return}if(sortMenu){sortMenu.remove();sortMenu=null;}const p=e.state?.page||'library';state.page=p;state.mobileDetail=Boolean(e.state?.record);if(e.state?.record&&selected()?.id!==e.state.record){stopPlayback();state.selection=e.state.record;state.detailTab='summary';state.speakerFilter='';state.seconds=0}state.menu=false;render();if(isMobile()&&!state.mobileDetail)document.querySelector('.main').scrollTop=mobileListScroll});
function openSort(btn){if(sortMenu){sortMenu.remove();sortMenu=null;return}const b=btn.getBoundingClientRect();sortMenu=document.createElement('div');sortMenu.className='sort-menu';sortMenu.style.top=Math.min(b.bottom+6,innerHeight-150)+'px';sortMenu.style.left=Math.max(8,Math.min(b.right-144,innerWidth-152))+'px';sortMenu.innerHTML=[['new','最新录音优先'],['old','最早录音优先'],['long','录音时长最长']].map(([k,n])=>'<button data-sort="'+k+'">'+(state.sort===k?'✓　':'　 ')+n+'</button>').join('');document.body.append(sortMenu)}
function download(r){if(!r)return;if(!r.url){toast('示例录音没有真实文件；可导入本地录音体验下载。');return}const a=document.createElement('a');a.href=r.url;a.download=r.filename;a.click();toast('已开始下载录音')}
document.addEventListener('click',e=>{const btn=e.target.closest('button');if(sortMenu&&!e.target.closest('.sort-menu')&&btn?.dataset.act!=='sort'){sortMenu.remove();sortMenu=null}if(!btn)return;
if(btn.dataset.detailTab){flushTranscriptDrafts();const changed=state.detailTab!==btn.dataset.detailTab;state.detailTab=btn.dataset.detailTab;render(true);if(changed){const pane=isMobile()?document.querySelector('.main'):document.querySelector('.detail-panel');if(pane)pane.scrollTop=0}return}
if(btn.dataset.nav){go(btn.dataset.nav);return}
if(btn.dataset.record){openRecording(Number(btn.dataset.record));return}
if(btn.dataset.filter){state.filter=btn.dataset.filter;state.mobileDetail=false;render(true);return}
if(btn.dataset.sort){state.sort=btn.dataset.sort;sortMenu?.remove();sortMenu=null;render(true);return}
if(btn.dataset.toggle){let k=btn.dataset.toggle;state[k]=!state[k];savePrefs();render(true);document.querySelector('[data-toggle='+k+']')?.focus({preventScroll:true});toast('演示偏好已更新');return}
const r=selected();let a=btn.dataset.act;if(!a)return;switch(a){
case 'choose-template':openTemplatePicker(r);break;
case 'summary-transcript':state.detailTab='transcript';state.speakerFilter='';render(true);break;
case 'jump-summary':document.querySelector('#summary-'+btn.dataset.section)?.scrollIntoView({behavior:matchMedia('(prefers-reduced-motion: reduce)').matches?'auto':'smooth',block:'start'});break;
case 'summary-seek':{const n=Number(btn.dataset.seconds);if(Number.isFinite(n)){seek(n);if(!state.playing)play()}break}
case 'summary-copy':copySummary(r);break;
case 'summary-todo':toggleSummaryTodo(r,btn.dataset.key);break;
case 'start-transcript':startTranscript(r);break;
case 'add-transcript':addTranscript(r);break;
case 'review':startReview(r);break;
case 'save-review':saveReview(r);break;
case 'discard-review':discardReview(r);break;
case 'copy-transcript':copyTranscript(r);break;
case 'seek-segment':{const seg=getSegments(r)[Number(btn.dataset.index)];if(seg&&Number.isFinite(seg.start)){seek(seg.start);if(!state.playing)play();}break}
case 'mark-segment':{const seg=r?.transcript?.draft?.[Number(btn.dataset.index)];if(seg){seg.start=Math.floor(state.seconds);scheduleTranscriptSave(r);render(true);toast('已标记 '+fmt(seg.start))}break}
case 'remove-segment':removeSegment(r,Number(btn.dataset.index));break;
case 'add-segment':if(r?.transcript?.draft){r.transcript.draft.push({start:null,speaker:'',text:''});scheduleTranscriptSave(r);render(true);document.querySelector('.segments .segment:last-child textarea')?.focus()}break;
case 'install':installApp();break;
case 'check-update':checkUpdate();break;
case 'apply-update':applyUpdate();break;
case 'later-update':dismissUpdate=true;updateNotice();break;
case 'protect-storage':protectStorage();break;
case 'clear-local':clearLocal();break;
case 'export-backup':exportBackup();break;
case 'import-backup':document.querySelector('#backupInput').click();break;
case 'open-mini':if(!['library','favorites'].includes(state.page))go('library');openRecording(state.selection);break;
case 'share':shareRecording(r);state.menu=false;render(true);break;
case 'import':document.querySelector('#fileInput').click();break;
case 'favorite':if(r){r.fav=!r.fav;persistRecord(r);state.menu=false;render(true);toast(r.fav?'已加入收藏':'已取消收藏')}break;
case 'back':goBack();break;
case 'sort':openSort(btn);break;
case 'play':play();break;
case 'rewind':seek(state.seconds-15);break;
case 'forward':seek(state.seconds+15);break;
case 'speed':{const speeds=[1,1.25,1.5,1.75,2,.75];state.speed=speeds[(speeds.indexOf(state.speed)+1)%speeds.length];audio.playbackRate=state.speed;savePrefs();render(true);break}
case 'download':download(r);state.menu=false;if(btn.closest('.action-menu'))render(true);break;
case 'menu':state.menu=!state.menu;render(true);break;
case 'rename':if(r)openDialog('重命名录音','修改录音在工作台中的显示名称。','<label for="nameInput">录音名称</label><input id="nameInput" required maxlength="80" value="'+esc(r.title)+'">','保存',d=>{const v=d.querySelector('input').value.trim();if(!v)return false;r.title=v;persistRecord(r);state.menu=false;render(true);toast('录音名称已更新')});break;
case 'delete':if(r)openDialog('删除录音？','此操作会删除本机的该录音记录及缓存文件（如果存在），不会影响真实录音笔或服务器。','', '删除',async()=>{await removeRecord(r.id);if(r.url)URL.revokeObjectURL(r.url);records=records.filter(x=>x.id!==r.id);stopPlayback();state.selection=null;state.seconds=0;state.menu=false;state.mobileDetail=false;render();savePrefs();toast('已删除本机记录')});break;
case 'bind':openDialog('绑定录音设备','在录音笔上的绑定 APP 页面获取绑定码。此处仅模拟绑定流程。','<label for="bindInput">设备绑定码</label><input id="bindInput" required placeholder="输入绑定码" maxlength="30" autocomplete="off">','绑定',d=>{if(!d.querySelector('input').value.trim())return false;state.bound=true;savePrefs();render(true);toast('设备已绑定（演示）')});break;
case 'unbind':openDialog('解除设备绑定？','此操作仅用于演示；真实设备和已有录音不会受到影响。','', '解除绑定',()=>{state.bound=false;savePrefs();render(true);toast('已解除绑定（演示）')});break;
case 'sync':toast('设备状态已刷新（演示）');break;
}});
document.addEventListener('input',e=>{if(e.target.matches('[data-speaker-edit]')){const r=selected(),seg=r?.transcript?.draft?.[Number(e.target.dataset.speakerEdit)];if(seg){seg.speaker=e.target.value;scheduleTranscriptSave(r)}return}if(e.target.matches('[data-segment-edit]')){const r=selected(),seg=r?.transcript?.draft?.[Number(e.target.dataset.segmentEdit)];if(seg){seg.text=e.target.value;scheduleTranscriptSave(r)}return}if(e.target.id==='searchBox'){state.search=e.target.value;let l=document.querySelector('#recordList');if(l)l.innerHTML=recordList();document.querySelector('#listCount').textContent='共 '+filtered().length+' 条录音';const a=filtered();if(!state.activePlayback&&!a.some(r=>r.id===state.selection)){stopPlayback();state.selection=a[0]?.id??null;state.detailTab='summary';state.speakerFilter='';state.seconds=0;state.menu=false;const dp=document.querySelector('.detail-panel');if(dp)dp.outerHTML=detail(selected());if(l)l.innerHTML=recordList();}}});
document.addEventListener('change',e=>{if(e.target.id==='speakerFilter'){state.speakerFilter=e.target.value;render(true);document.querySelector('#speakerFilter')?.focus()}});
let scrub=null;
function seekFromPointer(w,x){const b=w.getBoundingClientRect();seek((x-b.left)/b.width*(selected()?.duration||0))}
document.addEventListener('pointerdown',e=>{const w=e.target.closest('#waveform');if(!w||e.button!==0)return;scrub={id:e.pointerId,w,x:e.clientX,y:e.clientY,active:e.pointerType==='mouse'};if(scrub.active){w.setPointerCapture(e.pointerId);seekFromPointer(w,e.clientX)}});
document.addEventListener('pointermove',e=>{if(!scrub||e.pointerId!==scrub.id)return;const dx=Math.abs(e.clientX-scrub.x),dy=Math.abs(e.clientY-scrub.y);if(!scrub.active&&dx>7&&dx>dy){scrub.active=true;scrub.w.setPointerCapture(e.pointerId)}if(scrub.active)seekFromPointer(scrub.w,e.clientX)});
document.addEventListener('pointerup',e=>{if(scrub&&scrub.id===e.pointerId){if(scrub.active||Math.abs(e.clientY-scrub.y)<8)seekFromPointer(scrub.w,e.clientX);scrub=null}});
document.addEventListener('pointercancel',()=>scrub=null);
document.addEventListener('keydown',e=>{if(e.target.id==='waveform'&&['ArrowLeft','ArrowRight','Home','End'].includes(e.key)){e.preventDefault();seek(e.key==='Home'?0:e.key==='End'?selected()?.duration:state.seconds+(e.key==='ArrowLeft'?-5:5))}});

/* Local data model. Only user-selected files are cached. No recording leaves this browser. */
const PREF_KEY='sogou-promise-prefs-v2';
let db=null,localReady=false,localError=false,importing=false,backupBusy=false,dismissUpdate=false;
function reqPromise(request){return new Promise((res,rej)=>{request.onsuccess=()=>res(request.result);request.onerror=()=>rej(request.error)})}
function transaction(mode,fn){return new Promise((res,rej)=>{if(!db){rej(new Error('本地数据库不可用'));return}const tx=db.transaction('recordings',mode);let result;try{result=fn(tx.objectStore('recordings'))}catch(e){tx.abort();rej(e);return}tx.oncomplete=()=>res(result);tx.onerror=()=>rej(tx.error||new Error('本地存储失败'));tx.onabort=()=>rej(tx.error||new Error('存储操作已中止'))})}
function storable(r){const {url,cached,...data}=r;return data}
function hydrateRecord(data){return withInitialTranscript({...data,cached:true,...(data.blob?{url:URL.createObjectURL(data.blob)}:{})})}
async function initDB(){
 try{
  if(!window.indexedDB)throw new Error('IndexedDB unavailable');
  const request=indexedDB.open('sogou-promise-local-v2',1);
  request.onupgradeneeded=()=>{const store=request.result.createObjectStore('recordings',{keyPath:'id'});for(const r of demoRecords)store.put(r)};
  db=await reqPromise(request);
  const saved=await reqPromise(db.transaction('recordings','readonly').objectStore('recordings').getAll());
  records=saved.map(hydrateRecord);localReady=true;
 }catch(e){localError=true;console.warn('Local data unavailable:',e)}
}
async function persistRecord(r,quiet=false){if(!db){if(!quiet)toast('本机存储不可用，修改仅在本次会话有效');return false}try{await transaction('readwrite',store=>store.put(storable(r)));r.cached=true;return true}catch(e){r.cached=false;if(!quiet)toast('本机存储失败，可能是空间不足。请勿关闭应用。');return false}}
async function removeRecord(id){cancelTranscriptSave(id);if(db)await transaction('readwrite',s=>s.delete(id))}
function savePrefs(){try{localStorage.setItem(PREF_KEY,JSON.stringify({bound:state.bound,autoSync:state.autoSync,wifiOnly:state.wifiOnly,selection:state.selection,seconds:state.seconds,speed:state.speed,sort:state.sort}))}catch{}}
function loadPrefs(){try{const raw=JSON.parse(localStorage.getItem(PREF_KEY)||'null');if(raw){for(const k of ['bound','autoSync','wifiOnly','selection','seconds','speed','sort'])if(raw[k]!==undefined)state[k]=raw[k]}}catch{}}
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
addEventListener('pagehide',()=>{savePrefs();flushTranscriptDrafts()});document.addEventListener('visibilitychange',()=>{if(document.visibilityState==='hidden'){savePrefs();flushTranscriptDrafts()}});
async function importFiles(files){
 if(importing||!files.length)return;importing=true;let lastId=null,cachedCount=0,count=0;
 toast('正在读取录音…');
 for(const file of files){
  const url=URL.createObjectURL(file),probe=new Audio();probe.preload='metadata';
  const duration=await new Promise(resolve=>{let timer=setTimeout(()=>resolve(0),6500);probe.onloadedmetadata=()=>{clearTimeout(timer);resolve(Number.isFinite(probe.duration)?probe.duration:0)};probe.onerror=()=>{clearTimeout(timer);resolve(0)};probe.src=url});
  probe.removeAttribute('src');probe.load();
  if(!duration){URL.revokeObjectURL(url);toast('无法读取音频：'+file.name);continue}
  const n=new Date(),date=n.getFullYear()+'-'+String(n.getMonth()+1).padStart(2,'0')+'-'+String(n.getDate()).padStart(2,'0'),time=String(n.getHours()).padStart(2,'0')+':'+String(n.getMinutes()).padStart(2,'0');
  let id=Date.now()*1000+Math.floor(Math.random()*1000);while(records.some(r=>r.id===id))id++;
  const r={id,title:file.name.replace(/\.[^.]+$/,''),date,time,duration,size:(file.size/1048576).toFixed(1)+' MB',fav:false,device:'本地导入',format:(file.name.split('.').pop()||'音频').toUpperCase(),filename:file.name,url,blob:file,cached:false};
  records.unshift(r);lastId=id;count++;if(await persistRecord(r,true))cachedCount++;
 }
 importing=false;
 if(lastId!==null){go('library');state.filter='all';state.search='';openRecording(lastId);toast(cachedCount===count?'已导入 '+count+' 条录音，本机离线可用。':'已导入 '+count+' 条；'+(count-cachedCount)+' 条仅在当前会话有效。')}
 updateNotice();
}
document.querySelector('#fileInput').addEventListener('change',e=>{const files=[...e.target.files];e.target.value='';importFiles(files).catch(err=>{importing=false;toast('导入失败：'+(err.message||'请重试'))})});
function clearLocal(){openDialog('清除本机录音？','此操作永久清除本浏览器内导入的真实录音及其本地记录。示例录音和应用离线壳保留，录音笔和服务器数据不受影响。建议先导出备份。','', '清除本机录音',async()=>{
 const local=records.filter(r=>r.blob);
 for(const r of local)cancelTranscriptSave(r.id);if(db)await transaction('readwrite',store=>{for(const r of local)store.delete(r.id)});
 if(local.some(r=>r.id===state.selection)){stopPlayback();state.selection=null;state.seconds=0;state.mobileDetail=false}
 for(const r of local)if(r.url)URL.revokeObjectURL(r.url);
 records=records.filter(r=>!r.blob);savePrefs();render(true);toast('已清除本机录音');
})}
async function protectStorage(){if(!navigator.storage?.persist){toast('此浏览器不支持持久存储申请');return}try{const ok=await navigator.storage.persist();toast(ok?'浏览器已允许持久存储，仍建议定期备份。':'浏览器未授予持久存储，建议导出备份。')}catch{toast('无法申请存储保护')}}
const blobAsDataURL=blob=>new Promise((resolve,reject)=>{const r=new FileReader();r.onload=()=>resolve(r.result);r.onerror=()=>reject(r.error);r.readAsDataURL(blob)});
async function exportBackup(){
 if(backupBusy)return;
 openDialog('导出本地备份','备份包含本机录音原文件、录音名称、转写及校对文字、总结模板与待办状态、收藏和应用设置。备份不加密，请妥善保管，不要分享给不受信任的人。','','导出',async()=>{
  backupBusy=true;
  try{const items=[];for(const r of records){const {blob,...data}=storable(r);items.push({...data,audio:blob?await blobAsDataURL(blob):null})}
   const payload={format:'sogou-promise-local-backup',version:1,exportedAt:new Date().toISOString(),records:items,settings:{autoSync:state.autoSync,wifiOnly:state.wifiOnly,sort:state.sort}};
   const url=URL.createObjectURL(new Blob([JSON.stringify(payload)],{type:'application/json'}));const a=document.createElement('a');a.href=url;a.download='搜狗之约-本机备份-'+new Date().toISOString().slice(0,10)+'.json';a.click();setTimeout(()=>URL.revokeObjectURL(url),60000);toast('本地备份已生成')
  }finally{backupBusy=false}
 })
}
document.querySelector('#backupInput').addEventListener('change',async e=>{
 const file=e.target.files[0];e.target.value='';if(!file)return;
 let data;try{data=JSON.parse(await file.text());if(data.format!=='sogou-promise-local-backup'||data.version!==1||!Array.isArray(data.records))throw Error();}catch{toast('不是有效的搜狗之约本机备份。');return}
 openDialog('导入本地备份','将 '+data.records.length+' 条记录合并到本机；相同编号的现有记录会保留，不会覆盖原始文件。','','导入',async()=>{
  if(!db)throw Error('本地数据库不可用');backupBusy=true;let imported=0;let pending=[];
  try{
   for(const item of data.records){
    if(!Number.isSafeInteger(item.id)||typeof item.title!=='string'||typeof item.filename!=='string'||!Number.isFinite(item.duration)||item.duration<=0||item.title.length>500||item.filename.length>500||typeof item.date!=='string'||!/^\d{4}-\d{2}-\d{2}$/.test(item.date)||typeof item.time!=='string'||!/^\d{2}:\d{2}$/.test(item.time)||records.some(x=>x.id===item.id)||pending.some(x=>x.id===item.id))continue;
    let blob=null;if(item.audio){if(typeof item.audio!=='string'||!/^data:[^;,]*;base64,/.test(item.audio))continue;const b64=item.audio.slice(item.audio.indexOf(',')+1),bytes=Uint8Array.from(atob(b64),c=>c.charCodeAt(0));const mime=item.audio.slice(5,item.audio.indexOf(';'));blob=new Blob([bytes],{type:mime.startsWith('audio/')?mime:'application/octet-stream'})}
    const rec={id:item.id,title:item.title,filename:item.filename,date:item.date,time:item.time,duration:item.duration,size:String(item.size||'未知').slice(0,30),format:String(item.format||'音频').slice(0,12),device:blob?'本地导入':'搜狗 E1',fav:!!item.fav,...(blob?{blob}:{}),...(sanitizeTranscript(item.transcript,item.duration)?{transcript:sanitizeTranscript(item.transcript,item.duration)}:{}),...sanitizeSummaryPrefs(item)};pending.push(rec)
   }
   await transaction('readwrite',store=>{for(const r of pending)store.put(r)});
   for(const r of pending){records.push(hydrateRecord(r));imported++}
   if(typeof data.settings?.autoSync==='boolean')state.autoSync=data.settings.autoSync;if(typeof data.settings?.wifiOnly==='boolean')state.wifiOnly=data.settings.wifiOnly;if(['new','old','long'].includes(data.settings?.sort))state.sort=data.settings.sort;
   savePrefs();render(true);toast('已合并 '+imported+' 条本机记录。');
  }finally{backupBusy=false}
 })
});
async function shareRecording(r){
 if(!r?.blob){toast('示例记录没有真实音频文件');return}
 const f=new File([r.blob],r.filename,{type:r.blob.type||'audio/wav'});
 if(navigator.canShare?.({files:[f]})){try{await navigator.share({files:[f],title:r.title})}catch(e){if(e.name!=='AbortError')toast('系统分享不可用，请下载原音。')}}else{toast('此浏览器不支持文件分享，请使用下载原音。')}
}
/* Installation, offline status and non-disruptive application updates. */
function installationGuide(){
 const ios=/iPhone|iPad|iPod/.test(navigator.userAgent)||(navigator.platform==='MacIntel'&&navigator.maxTouchPoints>1);
 const mobile=/Android|iPhone|iPad|iPod/.test(navigator.userAgent)||ios;
 const desc=PWA.installed?'你当前使用的是独立应用窗口。应用支持本机离线启动与音频缓存。':ios?'在 Safari 打开本地址，点系统分享按钮，选择“添加到主屏幕”，确认后从主屏幕启动。':mobile?'请用 Chrome、Edge 等支持 PWA 的浏览器直接打开本地址，在浏览器菜单中选择“安装应用”或“添加到主屏幕”。':'请用 Chrome 或 Edge 直接打开本地址，点击地址栏的安装图标，或打开浏览器右上角菜单 → 投射、保存和分享 → 安装此网页（浏览器版本不同，名称可能略有不同）。如果未出现安装入口，请先更新应用，并确认当前为直接打开的普通浏览器窗口。macOS Safari 可使用“添加到程序坞”。';
 openDialog('安装搜狗之约',desc,'<div class="installation-logo" style="display:flex;align-items:center;gap:12px;margin-top:20px"><img src="icon-192.png" width="58" height="58" alt="搜狗之约图标" style="border-radius:13px"><div><strong>搜狗之约</strong><div class="muted">独立窗口 · 本机启动</div></div></div>','知道了',()=>true)
}
async function installApp(){const result=await PWA.install();if(result==='manual'||result==='installed')installationGuide();else if(result==='accepted')toast('已接受应用安装请求');else if(result==='dismissed')toast('已取消安装')}
async function checkUpdate(){if(PWA.waiting){applyUpdate();return}const result=await PWA.check();toast(result==='checked'?(PWA.waiting?'发现新版本':'检查完成，当前暂无可用更新'):result==='offline'?'离线状态，联网后可检查更新':result==='unavailable'?'当前环境未能注册离线服务':'更新检查失败，请稍后重试')}
function applyUpdate(){
 if(importing||backupBusy||dialog.open){toast('请先完成当前编辑或文件操作，再更新应用。');return}
 if(!PWA.waiting){toast('当前没有待安装的更新');return}
 openDialog('更新搜狗之约','应用将重新启动。当前录音的播放位置、转写草稿、总结模板、待办状态、收藏、偏好及本地缓存资料均会保留。','','立即更新',async()=>{
  if(importing||backupBusy)return false;if(!await flushTranscriptDrafts()){toast('转写草稿未保存，请先备份文字。');return false}const unsaved=records.filter(r=>r.blob&&!r.cached);for(const r of unsaved){if(!await persistRecord(r,true)){toast('有未缓存的录音，请先下载或导出备份。');return false}}
  savePrefs();if(state.playing){state.playing=false;audio.pause()};dialogHistory=false;history.replaceState({...history.state,modal:false},'',location.href);PWA.apply()
 })
}
function updateNotice(){const box=document.querySelector('#pwa-notice');if(!box)return;if(PWA.waiting&&!dismissUpdate&&!dialog.open){box.innerHTML='<div class="update-notice"><strong>发现新版本</strong><p>完成当前操作后再更新，不会清除本机录音。</p><div class="device-action" style="margin:0"><button class="secondary" data-act="later-update">稍后</button><button class="primary" data-act="apply-update">更新</button></div></div>'}else box.innerHTML=''}
window.addEventListener('pwa-status',()=>{if(document.querySelector('.app-frame')){
 // Keep focus and any open form. Updating status does not destroy an active search field.
 if(document.activeElement?.id==='searchBox'||document.activeElement?.matches?.('[data-segment-edit],[data-speaker-edit]')){document.querySelectorAll('.server-status').forEach(e=>e.innerHTML=statusMarkup())}
 else render(true);
 updateNotice();
}});
let lastOnline=PWA.online;window.addEventListener('pwa-status',()=>{if(PWA.online!==lastOnline){lastOnline=PWA.online;toast(PWA.online?'网络已恢复':'已进入离线模式，本机资料仍可使用')}});

/* Transcript review: local text editing only. No ASR service has been configured in this prototype. */
const transcriptPending=new Map(),transcriptWrites=new Set();
function getSegments(r){return r?.transcript?.draft||r?.transcript?.segments||[]}
function sanitizeTranscript(t,duration){
 if(!t||!['demo','manual'].includes(t.source)||!Array.isArray(t.segments))return null;
 const clean=arr=>arr.slice(0,1000).filter(a=>a&&typeof a.text==='string').map(a=>({start:Number.isFinite(a.start)?Math.min(duration,Math.max(0,a.start)):null,speaker:typeof a.speaker==='string'?a.speaker.slice(0,80):'',text:a.text.slice(0,8000)}));
 return {source:t.source,status:t.status==='reviewed'?'reviewed':'ready',segments:clean(t.segments),...(Array.isArray(t.draft)?{draft:clean(t.draft)}:{})}
}
function cancelTranscriptSave(id){const p=transcriptPending.get(id);if(p)clearTimeout(p.timer);transcriptPending.delete(id)}
function scheduleTranscriptSave(r){
 cancelTranscriptSave(r.id);
 const timer=setTimeout(()=>{transcriptPending.delete(r.id);const promise=persistRecord(r,true);transcriptWrites.add(promise);promise.finally(()=>transcriptWrites.delete(promise));},180);
 transcriptPending.set(r.id,{r,timer});
}
async function flushTranscriptDrafts(){
 for(const p of [...transcriptPending.values()]){cancelTranscriptSave(p.r.id);const promise=persistRecord(p.r,true);transcriptWrites.add(promise);promise.finally(()=>transcriptWrites.delete(promise))}
 const results=await Promise.all([...transcriptWrites]);return results.every(Boolean);
}
function updateActiveSegment(r){
 if(state.detailTab!=='transcript')return;
 const items=getSegments(r);
 document.querySelectorAll('[data-segment-index]').forEach(el=>{const i=Number(el.dataset.segmentIndex),seg=items[i],timed=Number.isFinite(seg?.start),next=items.slice(i+1).find(x=>Number.isFinite(x.start))?.start??(timed?seg.start+60:0);el.classList.toggle('current',timed&&state.seconds>=seg.start&&state.seconds<next)})
}
async function startTranscript(r){
 if(!r)return;
 if(r.blob){
  openDialog('语音转文字','当前高保真原型暂未接入真实语音识别接口。不会将你的录音上传或假装生成识别结果。你可以粘贴已有的转写文字，体验回听和校对。','','添加文字',()=>{setTimeout(()=>addTranscript(r),100)});
  return
 }
 r.transcript=sampleFor(r);state.detailTab='transcript';await persistRecord(r,true);render(true);toast('已加载示例转写，可开始校对。')
}
function addTranscript(r){
 if(!r)return;
 openDialog('添加转写文字','粘贴已有的转写结果，每一段可独立校对，未标记的时间点可以手动定位。','<label for="transcriptInput">转写内容</label><textarea id="transcriptInput" required maxlength="80000" placeholder="粘贴转写文字，每行可作为一段…"></textarea>','添加',async d=>{
  const text=d.querySelector('textarea').value.trim();if(!text)return false;
  const segs=text.split(/\n+/).map(x=>x.trim()).filter(Boolean).flatMap(x=>x.match(/[\s\S]{1,8000}/g)||[]).map(text=>({start:null,speaker:'',text}));
  r.transcript={source:'manual',status:'ready',segments:segs};
  state.detailTab='transcript';await persistRecord(r,true);render(true);toast('已添加文字，可以开始校对');
 })
}
function startReview(r){
 if(!r?.transcript)return;state.speakerFilter='';r.transcript.draft=r.transcript.segments.map(x=>({...x}));scheduleTranscriptSave(r);render(true)
}
async function saveReview(r){
 if(!r?.transcript?.draft)return;
 const draft=r.transcript.draft.map(x=>({...x,text:x.text.trim()})).filter(x=>x.text);
 if(!draft.length){toast('请至少保留一段文字后再保存。');return}
 const prev=r.transcript;await flushTranscriptDrafts();
 r.transcript={source:prev.source,status:'reviewed',segments:draft};
 if(!await persistRecord(r,true)){r.transcript=prev;toast('无法保存到本机，请保留页面并复制文字备份。');return}
 render(true);toast('校对已保存至本机')
}
function discardReview(r){
 if(!r?.transcript?.draft)return;
 openDialog('放弃本次校对？','将恢复到上一次保存的转写文字，本次编辑的草稿不会保留。','','放弃修改',async()=>{
  await flushTranscriptDrafts();delete r.transcript.draft;await persistRecord(r,true);render(true);toast('已恢复上次保存的文字')
 })
}
function removeSegment(r,i){
 if(!r?.transcript?.draft||!r.transcript.draft[i])return;
 if(r.transcript.draft.length===1){toast('至少保留一段文字。');return}
 r.transcript.draft.splice(i,1);scheduleTranscriptSave(r);render(true)
}
async function copyTranscript(r){
 if(!r?.transcript?.segments?.length)return;
 const text=r.transcript.segments.map(x=>(Number.isFinite(x.start)?'['+fmt(x.start)+'] ':'')+(x.speaker?x.speaker+'：':'')+x.text).join('\n\n');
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
function templateFor(r){return summaryTemplates.find(t=>t.id===r?.summaryTemplate)||summaryTemplates[0]}
function sanitizeSummaryPrefs(item){return {summaryTemplate:templateFor(item).id,summaryDone:Array.isArray(item.summaryDone)?item.summaryDone.filter(x=>typeof x==='string'&&x.length<=160).slice(0,100):[]}}
function openTemplatePicker(r){
 if(!r)return;const current=templateFor(r);
 const body='<div class="template-groups">'+['工作与沟通','学习与生活'].map(g=>'<section class="template-group"><h3>'+g+'</h3><div class="template-options">'+summaryTemplates.filter(t=>t.group===g).map(t=>'<label class="template-option"><input type="radio" name="summary-template" value="'+t.id+'" '+(t.id===current.id?'checked':'')+'><span class="template-no">'+t.mark+'</span><span class="template-label"><strong>'+t.name+(t.id===current.id?'<span class="template-current">当前</span>':'')+'</strong><small>'+t.desc+'</small></span><span class="template-check" aria-hidden="true">'+icon('check','tiny')+'</span></label>').join('')+'</div></section>').join('')+'</div>';
 openDialog('选择总结模板','根据录音场景选择适合的整理方式。当前原型展示模板效果，不调用 AI 服务。',body,'应用模板',async d=>{
  const id=d.querySelector('input[name="summary-template"]:checked')?.value;if(!summaryTemplates.some(t=>t.id===id))return false;
  const old=r.summaryTemplate;r.summaryTemplate=id;state.detailTab='summary';
  if(!await persistRecord(r,true)){r.summaryTemplate=old;toast('模板未能保存，请检查本机存储。');return false}
  render(true);toast('已应用「'+templateFor(r).name+'」模板');
 });
}
// Different templates show appropriate field structure; local extracts never invent facts.
function summaryData(r){
 const t=templateFor(r),segments=r.transcript?.segments?.filter(x=>x.text?.trim())||[];
 if(!segments.length)return null;
 const exact=r.id===1&&r.transcript.source==='demo'&&segments.length===meetingSample.length&&segments.every((s,i)=>s.text===meetingSample[i].text);
 const meetingLike=['smart','visual','client','mentor','training','class','interview'].includes(t.id);
 const excerpt=(x,n=200)=>x.length>n?x.slice(0,n)+'…':x;
 const data={t,segments,exact,overview:exact?'本次会议围绕项目进度与本周工作安排展开。团队明确优先完善录音同步、文件管理及转写校对流程，并计划逐项进行体验验证，在下次会议确认验收情况。':'以下为从已保存逐字稿提取的文字预览，尚未经过智能归纳。',points:[],chapters:[],quotes:[],todos:[]};
 if(exact&&meetingLike){
  const points={
   smart:[['项目进度与测试','主要功能已完成，接下来进行体验测试，梳理关键流程。'],['录音管理','优先优化录音同步及文件管理，让用户快速定位录音。'],['转写校对','保留原始音频，重点核对人名、专业术语。']],
   visual:[['当前进度','主要功能已完成；进入体验测试。'],['重点方向','录音同步、文件管理与逐字稿校对。'],['下一里程碑','逐项验证，在下次会议确认验收。']],
   interview:[['讨论主题','围绕项目进度、录音体验和质量核对展开。'],['说话人 1 的观点','优先录音同步与文件管理，下次会议确认验收。'],['说话人 2 的观点','进行体验测试，保留原音并核对人名及术语。']],
   client:[['讨论需求','快速定位录音，保留原音与转写校对能力。'],['交流反馈','主要功能已完成，关键流程还需体验测试。'],['跟进安排','逐项验证并于下次会议确认验收。']],
   mentor:[['实践主题','完善录音服务与文件管理。'],['经验方法','转写后对照原音，重点校对人名与专业术语。'],['改进计划','梳理关键流程并逐项验证。']],
   training:[['分享主题','录音管理与转写质量。'],['核心观点','用户应快速找到录音，并可回听原音核对。'],['实践方法','开展具体流程测试，记录每项任务。']],
   class:[['主题','录音文件管理与转写校对流程。'],['重点','音频同步、原音保留、术语核对。'],['复习提示','逐项验证录音链路，注意校对准确性。']]
  };
  data.points=points[t.id];
  data.chapters=[{title:'项目进度与本周安排',text:'同步主要功能进展，确认体验测试计划。',start:0},{title:'录音管理与校对',text:'聚焦同步、文件定位及原音回听。',start:76},{title:'下一步验收',text:'记录任务并逐项验证。',start:192}];
  data.quotes=[segments[3],segments[4]].map(x=>({text:x.text,speaker:x.speaker,start:x.start}));
  data.todos=[{key:'test',text:'组织一次关键流程体验测试',note:'时间：本周 · 负责人未明确'},{key:'sync',text:'逐项验证录音同步、文件管理和校对流程',note:'时间：本周 · 负责人未明确'},{key:'review',text:'确认项目验收情况',note:'时间：下次会议 · 负责人未明确'}];
 }else{
  data.points=t.fields.map((name,i)=>[name,exact?'示例会议未包含此场景的明确内容。':(i===0?'录音名称：'+r.title:'暂无经智能识别的结构化结果。')]);
  data.chapters=segments.slice(0,8).map((x,i)=>({title:speakerName(x)+' · 第 '+(i+1)+' 段',text:excerpt(x.text,140),start:x.start}));
  data.quotes=segments.slice(0,3).map(x=>({text:excerpt(x.text),speaker:speakerName(x),start:x.start}));
  if(exact)data.overview='当前录音为项目会议示例，与所选场景并不完全匹配。以下内容保留原始讨论，不推断未提及的事件或医嘱。';
 }
 return data;
}
function summaryTime(start){return Number.isFinite(start)?'<button class="summary-time" data-act="summary-seek" data-seconds="'+start+'" aria-label="回听 '+timecode(start)+'">'+icon('play','tiny')+timecode(start)+'</button>':'<span class="summary-time untimed">未定位</span>'}
function summaryPanel(r){
 const t=templateFor(r),d=summaryData(r);
 if(!d)return '<section class="summary-panel" id="summary-panel" role="tabpanel" aria-label="智能总结"><div class="summary-empty"><span class="summary-empty-symbol">'+icon('library')+'</span><h3>等待录音转写</h3><p>获得逐字稿后即可选择总结模板。真实识别和 AI 总结暂未连接；可先添加已有文字来体验。</p><button class="primary" data-act="summary-transcript">前往逐字稿校对 '+icon('chevron','tiny')+'</button><button class="text-button" data-act="choose-template">选择模板 · '+t.name+'</button></div></section>';
 const speakers=new Set(d.segments.map(x=>x.speaker?.trim()).filter(Boolean)).size,done=new Set(r.summaryDone||[]);
 const sections=[['overview','智能总结'],['chapters','章节概要'],['quotes','金句精选'],['todos','待办事项']];
 return '<section class="summary-panel" id="summary-panel" role="tabpanel" aria-label="智能总结"><div class="summary-head"><div><div class="summary-kicker"><span class="summary-dot"></span>'+(d.exact?'示例总结':'本地文字预览 · 非 AI 生成')+'</div><h3>'+t.name+'</h3><button class="summary-template-link" data-act="choose-template">当前模板 · '+t.name+' '+icon('down','tiny')+'</button></div><button class="secondary" data-act="summary-copy">'+icon('copy','tiny')+'复制总结</button></div><div class="summary-index" aria-label="总结章节">'+sections.map(([k,n],i)=>'<button data-act="jump-summary" data-section="'+k+'"><span>0'+(i+1)+'</span>'+n+'</button>').join('')+'</div><section class="summary-section" id="summary-overview"><div class="summary-section-title"><span>01</span><h4>智能总结</h4></div><div class="summary-facts"><div><span>录音时长</span><strong>'+fmt(r.duration)+'</strong></div><div><span>已标注说话人</span><strong>'+speakers+' 人</strong></div><div><span>文字段落</span><strong>'+d.segments.length+' 段</strong></div></div><p class="summary-overview">'+esc(d.overview)+'</p><div class="summary-points '+(t.id==='visual'?'visual-points':'')+'">'+d.points.map(([h,x])=>'<div><strong>'+esc(h)+'</strong><p>'+esc(x)+'</p></div>').join('')+'</div></section><section class="summary-section" id="summary-chapters"><div class="summary-section-title"><span>02</span><h4>章节概要</h4></div><div class="chapter-list">'+d.chapters.map(c=>'<article class="chapter">'+summaryTime(c.start)+'<div><strong>'+esc(c.title)+'</strong><p>'+esc(c.text)+'</p></div></article>').join('')+'</div></section><section class="summary-section" id="summary-quotes"><div class="summary-section-title"><span>03</span><h4>金句精选</h4></div><div class="quote-list">'+d.quotes.map(q=>'<blockquote><p>“'+esc(q.text)+'”</p><footer>'+esc(q.speaker||'未指定说话人')+' '+summaryTime(q.start)+'</footer></blockquote>').join('')+'</div></section><section class="summary-section" id="summary-todos"><div class="summary-section-title"><span>04</span><h4>待办事项</h4><small>'+d.todos.filter(x=>done.has(x.key)).length+' / '+d.todos.length+' 已完成</small></div>'+(d.todos.length?'<div class="todo-list">'+d.todos.map(x=>'<button class="todo-item '+(done.has(x.key)?'checked':'')+'" data-act="summary-todo" data-key="'+x.key+'" role="checkbox" aria-checked="'+done.has(x.key)+'"><span class="todo-box">'+(done.has(x.key)?icon('check','tiny'):'')+'</span><span><strong>'+esc(x.text)+'</strong><small>'+esc(x.note)+'</small></span></button>').join('')+'</div>':'<p class="summary-muted">暂无明确待办事项。真实 AI 服务接入后将按录音内容提取，不自动虚构事项。</p>')+'</section><p class="summary-end">'+(d.exact?'本页为原型示例内容。':'本页仅使用已保存的逐字稿，真实总结需连接 AI 服务。')+'</p></section>'
}
async function toggleSummaryTodo(r,key){
 const d=summaryData(r);if(!d?.todos.some(x=>x.key===key))return;
 const prev=r.summaryDone,done=new Set(prev||[]);done.has(key)?done.delete(key):done.add(key);r.summaryDone=[...done];if(!await persistRecord(r,true)){r.summaryDone=prev;toast('待办状态未保存，请检查本机存储。');return}render(true)
}
async function copySummary(r){
 const d=summaryData(r);if(!d)return;
 const done=new Set(r.summaryDone||[]),text=[r.title+' / '+d.t.name,d.exact?'（示例总结）':'（本地文字预览，非 AI 生成）','智能总结\n'+d.overview+'\n'+d.points.map(([h,t])=>h+'：'+t).join('\n'),'章节概要\n'+d.chapters.map(c=>(Number.isFinite(c.start)?'['+timecode(c.start)+'] ':'')+c.title+'：'+c.text).join('\n'),'金句精选\n'+d.quotes.map(q=>'“'+q.text+'” — '+(q.speaker||'未指定说话人')).join('\n'),'待办事项\n'+(d.todos.map(x=>(done.has(x.key)?'[已完成] ':'[待完成] ')+x.text+'（'+x.note+'）').join('\n')||'暂无明确待办')].join('\n\n');
 try{await navigator.clipboard.writeText(text);toast('已复制总结')}catch{openDialog('复制总结','请手动复制下面的文字。','<textarea readonly aria-label="总结全文">'+esc(text)+'</textarea>','关闭',()=>true)}
}

async function boot(){
 await initDB();loadPrefs();
 const hash=location.hash.slice(1).split('/');
 if(navigation.some(n=>n[0]===hash[0]))state.page=hash[0];
 if(hash[1]==='record'&&records.some(r=>r.id===Number(hash[2]))){if(state.selection!==Number(hash[2]))state.seconds=0;state.selection=Number(hash[2]);state.mobileDetail=true}
 if(!selected()){state.selection=records[0]?.id??null;state.seconds=0}
 if(selected())state.seconds=Math.max(0,Math.min(Number(state.seconds)||0,selected().duration));
 history.replaceState({page:state.page,...(state.mobileDetail?{record:state.selection}:{})},'',location.pathname+location.search+'#'+state.page+(state.mobileDetail?'/record/'+state.selection:''));
 render();updateNotice();
}
boot().catch(e=>{console.error(e);render();toast('本地资料初始化失败，已打开示例录音库。')});
