'use strict';
const content=document.querySelector('#content'),status=document.querySelector('#status'),nav=document.querySelector('#steps');
let csrf='',settings=null,wizard=true,step=0,busy=false,nasSetup=false;
const names=['环境检测','创建管理员','存储方式','AI 服务','安装完成'];
const esc=x=>String(x??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
function message(v){status.textContent=v||''}
async function api(path,body){
 const headers={'Accept':'application/json'};if(body!==undefined){headers['Content-Type']='application/json';if(csrf)headers['X-CSRF-Token']=csrf}
 const r=await fetch(path,{method:body===undefined?'GET':'POST',headers,body:body===undefined?undefined:JSON.stringify(body),credentials:'same-origin',cache:'no-store',redirect:'error'});
 if(!r.ok){let s=(await r.text()).trim();throw Object.assign(new Error(s||'请求未完成'),{status:r.status})}
 return r.json();
}
function progress(n){step=n;nav.innerHTML=names.map((name,i)=>'<span '+(i===n?'aria-current="step"':i<n?'class="done"':'')+'><b>'+(i<n?'✓':i+1)+'</b>'+name+'</span>').join('');message('')}
function action(id,fn){const b=document.getElementById(id);if(b)b.onclick=e=>{e.preventDefault();run(fn)}}
async function run(fn){if(busy)return;busy=true;const buttons=[...content.querySelectorAll('button')];buttons.forEach(b=>b.disabled=true);message('');try{await fn()}catch(e){message(e.message||'操作失败，请重试')}finally{busy=false;buttons.forEach(b=>b.disabled=false)}}
function field(id,label,type='text',value='',placeholder=''){return '<label for="'+id+'">'+label+'</label><input id="'+id+'" type="'+type+'" autocomplete="'+(type==='password'?'new-password':'off')+'" value="'+esc(value)+'" placeholder="'+esc(placeholder)+'">'}
function val(id){return document.getElementById(id)?.value||''}
function environment(v){nasSetup=v.fnos===true;progress(0);content.innerHTML='<h2>检查服务器环境</h2><p>程序已自动建立私有数据目录和 SQLite 数据库。</p><div class="check">SQLite 数据库 <b>WAL 已启用</b></div><div class="check">访问环境 <b>'+(window.isSecureContext?'HTTPS 安全环境':'HTTP 局域网（未加密）')+'</b></div><div class="check">数据目录读写 <b>通过</b></div><div class="check">剩余磁盘 <b>'+esc((v.free_bytes/1073741824).toFixed(2))+' GiB</b></div>'+(!v.ready?'<p class="note">数据库存储环境未就绪：'+(v.database_inodes_ok===false?'文件系统可用 inode 不足。':'剩余空间不足，需保留 '+esc(Math.ceil((v.reserve_bytes||0)/1048576))+' MiB。')+' 请检查应用所在存储空间，再刷新页面。</p>':'')+'<div class="check">服务器地址 <b>'+esc(v.origin)+'</b></div><p class="note">'+(nasSetup?'支持局域网 IP 访问，也支持通过自行配置的 HTTPS 域名直接完成安装。请及时创建管理员，避免在初始化前将服务公开给其他人。HTTP 不加密数据，勿直接暴露公网。':'请确认这是你绑定的域名。首次安装无需授权码，建议立即完成管理员创建。')+'</p><div class="actions"><button id="next" '+(v.ready?'':'disabled')+'>下一步</button></div>';if(v.ready)action('next',async()=>admin())}
function admin(){progress(1);content.innerHTML='<h2>创建管理员</h2><p>安装成功后不再允许公开创建管理员。</p><form id="admin-form">'+field('username','管理员账号','text','admin')+field('password','管理员密码','password')+field('confirm','确认密码','password')+'<p class="note">12–128 字节，包含大小写字母、数字与特殊字符。</p><div class="actions"><button type="submit">创建管理员并继续</button></div></form>';document.querySelector('#admin-form').onsubmit=e=>{e.preventDefault();run(async()=>{const username=val('username'),password=val('password');if(password!==val('confirm'))throw Error('两次密码不一致');await api('/v1/setup/admin',{username,password});try{csrf=(await api('/v1/admin/login',{username,password})).csrf_token;settings=await api('/v1/admin/settings/providers');storage()}catch(e){location.replace('/')}})}}
function providerStep(which){
 progress(which==='storage'?2:3);
 ProviderPanel.mount(content,{api,initial:settings,notify:message,wizard:true,start:which,
  onSaved:v=>{settings=v},
  onNext:v=>{settings=v;which==='storage'?ai():complete()},
  onSkip:v=>{settings=v;which==='storage'?ai():complete()},
  onBack:()=>storage()});
}
function storage(){providerStep('storage')}
function ai(){providerStep('ai')}
function complete(){progress(4);content.innerHTML='<div class="success"><strong>✓</strong><h2>'+(wizard?'安装完成':'配置完成')+'</h2><p>管理员及服务器数据库已就绪。</p><div class="check">录音存储 <b>'+(settings.storage_configured?(settings.storage_mode==='local'?'本地存储':'云存储'):'待配置')+'</b></div><div class="check">AI 服务 <b>'+(settings.ai_configured?'已配置':'待配置')+'</b></div>'+(!settings.storage_configured?'<p class="note">未配置录音存储，录音笔同步暂未启用。可在 PWA 设置中直接配置。</p>':'')+'<div class="actions"><a href="/" class="button">进入搜狗之约</a></div></div>'}
async function boot(){try{environment(await api('/v1/setup/status'))}catch(e){if(e.status!==409){message(e.message);return}try{csrf=(await api('/v1/admin/session')).csrf_token;settings=await api('/v1/admin/settings/providers');wizard=false;storage()}catch(e){location.replace('/')}}}
boot();

