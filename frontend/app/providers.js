'use strict';
// Same provider controls in the installation wizard and in the settings dialog.
// Credentials are sent only to the authenticated same-origin API and never saved
// in browser storage or returned by the status API.
const ProviderPanel=(()=>{
 const escape=x=>String(x??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
 const field=(id,label,type='text',value='',placeholder='')=>'<label class="provider-label" for="'+id+'">'+label+'</label><input id="'+id+'" type="'+type+'" autocomplete="'+(type==='password'?'new-password':'off')+'" value="'+escape(value)+'" placeholder="'+escape(placeholder)+'">';
 const modelDesc=id=>/reasoner|thinking/i.test(id)?'模型名称标注推理 · 适用场景以官方说明为准':'通用文本处理 · 校对与总结（以模型官方说明为准）';
 // Official China-site pricing snapshot, 2026-12-07. The live list API
 // does not return prices; never assume an unlisted model is free.
 const asrRecommended='tencent/16k_zh',textRecommended='Qwen/Qwen3.5-4B';
 const freeModels=new Set(['FunAudioLLM/SenseVoiceSmall',textRecommended,'deepseek-ai/DeepSeek-R1-0528-Qwen3-8B','THUDM/GLM-4-9B-0414']);
 const recommended=id=>id===asrRecommended||id===textRecommended;
 const price=id=>id===asrRecommended?'每月 10 小时免费额度':freeModels.has(id)?'免费（以官方为准）':id.startsWith('Pro/')?'付费':'价格未核实';
 const rank=id=>recommended(id)?0:freeModels.has(id)?1:id.startsWith('Pro/')?3:2;
 function models(title,name,options,selected,filter=false){
  options=[...options].sort((a,b)=>rank(a.id)-rank(b.id)||(a.name||a.id).localeCompare(b.name||b.id));
  const chosen=options.find(m=>m.id===selected);
  return '<fieldset class="provider-models" id="'+name+'-group"><legend>'+title+' <small class="provider-required">必选</small></legend><div class="provider-choice" aria-live="polite">'+(chosen?'已选择：'+escape(chosen.name||chosen.id):'<strong>尚未选择</strong> · 请从下方列表选择')+'</div>'+(filter?'<input type="search" class="provider-search" placeholder="搜索模型名称" aria-label="搜索'+title+'">':'')+
   (options.length?'<div class="provider-model-list">':'<div class="provider-note">当前没有可选择的模型，请检查硅基流动模型权限。</div><div class="provider-model-list">')+options.map(m=>'<label class="provider-option"><input type="radio" name="'+name+'" value="'+escape(m.id)+'" '+(selected===m.id?'checked':'')+'><span><strong>'+escape(m.name||m.id)+(recommended(m.id)?' <small class="provider-recommended">推荐</small>':'')+' <small class="provider-price '+(freeModels.has(m.id)?'is-free':'')+'">'+price(m.id)+'</small>'+'</strong><small>'+escape(m.description||modelDesc(m.id))+'</small></span></label>').join('')+'</div></fieldset>';
 }
 const localASRNotice='<div id="local-asr-notice" class="provider-note"><strong>腾讯云语音识别 · 网络兼容性提醒</strong><span>如果主存储为本地存储，且部署服务的 NAS 或服务器只有公网 IPv6（没有公网 IPv4），腾讯云录音文件识别可能因无法下载音频而失败。建议使用支持公网下载的 S3 云存储作为主存储、本地存储作为副存储，并确认云端文件已同步且可供识别服务读取。</span><span>此提醒不代表已检测到 IPv6-only 网络，也不影响本地存储的正常使用。</span></div>';
 function mount(root,{api,initial,notify,onSaved,onNext,onSkip,onBack,wizard=false,onBusy=()=>{},start='storage'}){
  let settings=initial,available=null,busy=false,active=true,tab=start;
  const visible=()=>active&&root.isConnected;
  const find=id=>root.querySelector('#'+id);
  const val=id=>find(id)?.value||'';
  const selected=name=>root.querySelector('input[name="'+name+'"]:checked')?.value||'';
  const button=(id,label,primary=false)=>'<button type="button" id="'+id+'" class="'+(primary?'primary':'secondary')+'">'+label+'</button>';
  function run(fn){
   if(busy||!visible())return;
   busy=true;onBusy(true);notify('');
   const elements=[...root.querySelectorAll('button,input,select')],prior=elements.map(e=>e.disabled);
   elements.forEach(e=>e.disabled=true);
   Promise.resolve().then(fn).catch(e=>{if(visible())notify(e.message||'操作失败，请重试')}).finally(()=>{
    busy=false;onBusy(false);elements.forEach((e,i)=>{if(root.contains(e))e.disabled=prior[i]});
   });
  }
  function action(id,fn){const b=find(id);if(b)b.onclick=()=>run(fn)}
  function tabs(){
   return wizard?'':'<div class="provider-tabs" role="group" aria-label="配置类别">'+['storage','ai'].map(id=>'<button type="button" class="secondary" data-provider-tab="'+id+'" aria-pressed="'+(tab===id)+'">'+(id==='storage'?'存储方式':'AI 服务')+'</button>').join('')+'</div>';
  }
  function bindTabs(){root.querySelectorAll('[data-provider-tab]').forEach(b=>b.onclick=()=>{if(!busy)render(b.dataset.providerTab)})}
  function render(next){
   tab=next;available=null;notify('');
   if(tab==='storage')storage();else ai();
   bindTabs();
  }
  function save(v){
   settings=v;onSaved(v);
  }
  const presets=[
   ['doge','多吉云','', '',false,'标准型存储空间按官方价格计费；基础型不可用于本应用。','https://www.dogecloud.com/'],
   ['bitiful','缤纷云 S4','https://s3.<区域>.bitiful.net','',true,'免费权益及区域以账户控制台为准。','https://www.bitiful.com/'],
   ['qiniu','七牛云 Kodo','https://s3-<区域>.qiniucs.com','',false,'标准存储 10 GB/月免费；流量与请求另计，具体以官方为准。','https://developer.qiniu.com/af/12968/freequota'],
   ['cos','腾讯云 COS','https://cos.<区域>.myqcloud.com','',false,'首次开通用户有条件的存储体验金；非永久免费。','https://cloud.tencent.com/document/product/436/6240'],
   ['oss','阿里云 OSS','https://oss-<区域>.aliyuncs.com','',false,'免费试用及费用以账户资格、地域和当前活动为准。','https://www.aliyun.com/product/oss'],
   ['r2','Cloudflare R2','https://<账户ID>.r2.cloudflarestorage.com','auto',true,'标准存储每月 10 GB-month；直接出站流量免费，操作超额计费。','https://developers.cloudflare.com/r2/pricing/'],
   ['custom','其他 S3 兼容存储','https://s3.example.com','us-east-1',true,'自行核对服务商存储、请求、流量与免费额度。','']
  ];
  function storage(){
   const locked=!!settings.storage_configured,dual=!!settings.dual_storage;
   const label=v=>v?.mode==='local'?'本地存储'+(v.local_folder?' · '+escape(v.local_folder):''):v?.provider==='s3'?'S3 · '+escape(v.bucket||''):'多吉云 · '+escape(v?.bucket||'');
   const warn={active_unavailable:'主存储暂不可用，正在检测是否可切换。',primary_failed:'主存储故障，已启用原副存储。请修复当前副存储；未备份文件可能暂不可访问。',repairing:'原主存储已恢复，正在补齐缺失文件。',ready_to_switch_back:'原主存储已恢复并补齐，可以手动切回。'};
   const top=locked&&!wizard?'<div class="provider-note"><strong>主存储：'+label(settings.primary||{mode:settings.storage_mode,provider:settings.provider,bucket:settings.bucket,local_folder:settings.local_folder})+'</strong>'+(settings.storage_mode==='local'?'<span>'+(settings.local_storage_available?'已连接':'本地存储暂不可用')+'</span>':'')+(dual?'<strong>副存储：'+label(settings.secondary)+'</strong><span>待备份 '+escape(settings.replica_pending??0)+' 份文件 · 当前主存储缺失 '+escape(settings.primary_missing??0)+' 份</span>':'<span>副存储尚未启用。</span>')+(warn[settings.storage_warning]?'<strong role="alert">'+escape(warn[settings.storage_warning])+'</strong>':'')+'</div>':'';
   const original=locked&&!wizard&&Number.isInteger(settings.original_names_known)?'<div class="provider-note"><strong>原始文件名与归档</strong><span>已获取原名 '+escape(settings.original_names_known)+' 份 · 待获取 '+escape(settings.original_names_unknown)+' 份</span><span>待迁移存储副本 '+escape(settings.original_name_copies_pending)+' 份（主副存储分别统计）</span><span>历史录音可使用 USB 原始文件清单直接匹配，不必重新上传音频。</span><div class="provider-actions">'+button('original-refresh','刷新进度')+button('original-recover','恢复历史原名')+'</div><div id="original-recovery-form"></div></div>':'';
   root.innerHTML=tabs()+(wizard?'<h2>存储方式</h2>':'')+top+(locked&&(settings.primary?.mode||settings.storage_mode)==='local'?localASRNotice:'')+original+
    (dual&&!wizard?'<div class="provider-actions">'+button('storage-refresh','刷新状态')+button('storage-switch','主副切换')+button('storage-disable','停用副存储')+'</div><p class="provider-note">切换仅在目标完整且可用时生效；停用保留原文件，不会清理。</p>':'')+
    (locked&&!wizard?'<label class="provider-label" for="storage-edit">配置</label><select id="storage-edit"><option value="primary">'+(dual?'修复主存储配置':'修改现有存储凭据')+'</option><option value="secondary">'+(dual?'修复副存储配置':'新增副存储 / 迁移')+'</option></select>':'')+
    '<div id="storage-form"></div><div class="provider-actions">'+(wizard?button('provider-skip','暂时跳过'):'')+button('provider-test','测试连接')+button('provider-save',wizard?'保存并继续':'保存配置',true)+'</div>';
   let editing,existing,selectedFolder='';
   function form(){
    editing=val('storage-edit')||'primary';
    existing=locked&&(editing==='primary'||dual);
    const current=editing==='secondary'?settings.secondary:(settings.primary||{mode:settings.storage_mode,provider:settings.provider,bucket:settings.bucket,endpoint:settings.endpoint,region:settings.region,path_style:settings.path_style,local_folder:settings.local_folder});
    const mode=existing?(current.mode||'local'):'local';
    selectedFolder=existing?current.local_folder||'':'';
    find('storage-form').innerHTML='<p>选择服务器本地或私有对象存储。'+(editing==='secondary'&&!existing?'副存储只从主存储异步复制文件，完成后可切换主副。':'')+'</p>'+
    '<fieldset class="provider-modes"><legend>录音存储方式</legend>'+['local','cloud'].map(m=>'<label class="provider-option"><input type="radio" name="provider-storage-mode" value="'+m+'" '+(mode===m?'checked ':'')+(existing&&mode!==m?'disabled':'')+'><span><strong>'+(m==='local'?'本地存储':'云存储（S3 兼容）')+'</strong></span></label>').join('')+'</fieldset><div id="provider-storage-fields"></div>';
    function update(){
     const fields=find('provider-storage-fields');
     if(selected('provider-storage-mode')==='local'){
      const notice=!locked&&editing==='primary'?localASRNotice:'';
      if(!settings.fnos_storage){fields.innerHTML=notice+'<div class="provider-note"><strong>录音保存目录</strong><code>'+escape(settings.local_path||'.sogoupromise-data/audio')+'</code><span>专用私有目录，可映射 NAS。安装时自动初始化，不覆盖已有数据。</span></div>';return}
      fields.innerHTML=notice+'<div class="provider-note"><strong>录音保存目录</strong><code id="fnos-selected">'+escape(selectedFolder?selectedFolder+'/audio':'尚未选择')+'</code><span>请先在飞牛应用中心授权所需存储空间或文件夹。录音将保存在选定目录的私有 audio 子目录。</span>'+(existing?'<span>已有存储不能直接改路径；请新增副存储，待同步完成后切换。</span>':'')+'</div>'+(existing?'':button('fnos-browse','选择目录')+'<div id="fnos-folders"></div><div id="fnos-reset"></div>');
      if(existing)return;
      let directory='',parents=[],seq=0;
      const formatSize=n=>Number.isFinite(n)?(n/1073741824).toFixed(1)+' GiB':'未知';
      async function browse(path){
       const token=++seq, box=find('fnos-folders');if(!box)return;
       box.textContent='正在读取授权目录…';
       try{
        const data=await api('/v1/admin/settings/fnos-folders'+(path?'?folder='+encodeURIComponent(path):''));
        if(!visible()||token!==seq||find('fnos-folders')!==box)return;
        directory=path;
        box.innerHTML='<div class="provider-note"><strong>'+escape(path||'飞牛已授权目录')+'</strong></div>'+
         (path?'<div class="provider-actions">'+button('fnos-up','返回上级')+button('fnos-select','选择当前文件夹',true)+button('fnos-new','新建文件夹')+'</div>':'')+
         (data.folders.length?data.folders.map((f,i)=>'<button type="button" class="secondary" data-fnos-index="'+i+'">'+escape(f.path)+' · 可用 '+formatSize(f.free_bytes)+' / '+formatSize(f.total_bytes)+'</button>').join(''):'<p class="provider-note">'+(path?'当前没有子文件夹，可直接选择当前文件夹。':'尚无可访问目录，请在飞牛应用中心授权后重新打开应用。')+'</p>')+'<div id="fnos-create"></div>';
        box.querySelectorAll('[data-fnos-index]').forEach(b=>b.onclick=()=>{parents.push(directory);browse(data.folders[Number(b.dataset.fnosIndex)].path)});
        if(path){
         find('fnos-up').onclick=()=>browse(parents.pop()||'');
         find('fnos-select').onclick=()=>{selectedFolder=directory;find('fnos-selected').textContent=directory+'/audio';box.innerHTML='';find('fnos-reset').innerHTML='';notify('')};
         find('fnos-new').onclick=()=>{const create=find('fnos-create');create.innerHTML=field('fnos-name','新建文件夹名称')+button('fnos-mkdir','创建',true);action('fnos-mkdir',async()=>{const name=val('fnos-name');if(!name)throw Error('请输入文件夹名称');await api('/v1/admin/settings/providers',{action:'fnos_mkdir',local_folder:directory,folder_name:name});await browse(directory)})};
        }
       }catch(e){if(visible()&&token===seq&&find('fnos-folders')===box)box.textContent=e.message||'目录读取失败'}
      }
      find('fnos-browse').onclick=()=>{parents=[];browse('')};
     }else{
      const provider=existing?(current.provider==='s3'?'custom':'doge'):'doge';
      fields.innerHTML='<label class="provider-label" for="storage-provider">存储服务商</label><select id="storage-provider">'+presets.map(v=>'<option value="'+v[0]+'" '+(v[0]===provider?'selected ':'')+(existing&&v[0]!==provider?'disabled':'')+'>'+v[1]+'</option>').join('')+'</select><div id="s3-parameters"></div>'+
       field('provider-access','AccessKey','password','',existing?'留空保留已保存密钥':'请输入 AccessKey')+
       field('provider-secret','SecretKey','password','',existing?'留空保留已保存密钥':'请输入 SecretKey')+
       field('provider-bucket','存储空间名称','text',existing?current.bucket||'':'')+
       '<p class="provider-note">请使用私有存储桶，保存前验证读写、SHA256、分段读取、匿名访问拒绝及删除。</p>';
      if(existing)find('provider-bucket').readOnly=true;
      function providerFields(){
       const v=presets.find(p=>p[0]===val('storage-provider'))||presets[0];
       find('s3-parameters').innerHTML='<p class="provider-note">'+escape(v[5])+(v[6]?' <a href="'+v[6]+'" target="_blank" rel="noopener noreferrer">官方额度与价格</a>':'')+'</p>'+
        (v[0]==='doge'?'':field('provider-endpoint','HTTPS S3 Endpoint','text',existing?current.endpoint||'':'',v[2])+field('provider-region','签名 Region','text',existing?current.region||'':v[3],'服务商指定区域')+'<label class="provider-consent"><input type="checkbox" id="provider-path" '+((existing?current.path_style:v[4])?'checked':'')+'>Path-style 地址（按服务商要求）</label>');
       if(existing&&v[0]!=='doge'){find('provider-endpoint').readOnly=true;find('provider-region').readOnly=true;find('provider-path').disabled=true}
      }
      find('storage-provider').onchange=providerFields;providerFields()
     }
    }
    root.querySelectorAll('[name=provider-storage-mode]').forEach(r=>r.onchange=update);update();
   }
   if(find('storage-edit'))find('storage-edit').onchange=form;form();
   function request(test){
    const storage_mode=selected('provider-storage-mode'),provider=val('storage-provider')==='doge'?'doge':'s3';
    const action=editing==='secondary'?(dual?(test?'secondary_update_test':'secondary_update'):test?'secondary_test':'secondary_save'):(dual?(test?'primary_test':'primary_update'):test?'storage_test':'storage_save');
    if(storage_mode==='local'&&settings.fnos_storage&&!selectedFolder)throw Error('请先选择飞牛授权目录');
    return {action,storage_mode,...(storage_mode==='local'&&settings.fnos_storage?{local_folder:selectedFolder}:{}),...(storage_mode==='cloud'?{provider,access_key:val('provider-access').trim(),secret_key:val('provider-secret').trim(),bucket:val('provider-bucket').trim(),endpoint:val('provider-endpoint').trim(),region:val('provider-region').trim(),path_style:!!find('provider-path')?.checked}:{})}
   }
   async function storageRequest(test){
    const reset=find('fnos-reset');if(reset)reset.innerHTML='';
    const req=request(test);
    try{return await api('/v1/admin/settings/providers',req)}
    catch(e){
     if(visible()&&reset&&find('fnos-reset')===reset&&!existing&&req.storage_mode==='local'&&settings.fnos_storage&&e.message==='该目录仅有旧实例的存储标识，可安全重新初始化'){
      reset.innerHTML='<div class="provider-note"><strong>检测到旧实例存储标识</strong><span>该 audio 目录没有录音。可保留旧目录为备份，再重新检测并保存。</span></div>'+button('fnos-reset-local','安全重新初始化');
      action('fnos-reset-local',async()=>{
       if(selectedFolder!==req.local_folder||selected('provider-storage-mode')!=='local')throw Error('目录已变化，请重新检测');
       if(!confirm('确认重新初始化此目录？请确保旧服务已停止。旧 audio 目录将完整备份，不会删除任何文件，也不会改变主存储。'))return;
       await api('/v1/admin/settings/providers',{action:'fnos_reset_local',local_folder:req.local_folder,consent:true});
       if(!visible())return;
       reset.innerHTML='';notify('旧目录已安全备份，请重新测试连接并保存配置。')
      })
     }
     throw e
    }
   }
   action('provider-test',async()=>{notify('正在检测存储读写与完整性…');await storageRequest(true);if(visible())notify('存储检测通过。尚未保存配置。')});
   action('provider-save',async()=>{notify('正在验证并保存…');const v=await storageRequest(false);save(v);if(!visible())return;if(wizard)onNext(v);else{render('storage');notify('存储配置已保存。')}});
   action('storage-refresh',async()=>{save(await api('/v1/admin/settings/providers'));render('storage')});
   action('original-refresh',async()=>{save(await api('/v1/admin/settings/providers'));render('storage')});
   action('original-recover',async()=>{
    const devices=await api('/v1/admin/devices');if(!visible())return;
    const box=find('original-recovery-form');
    box.innerHTML='<label class="provider-label" for="original-device">选择清单对应的录音笔</label><select id="original-device"><option value="">请选择设备</option>'+devices.filter(d=>d.device_id&&d.device_id!=='00000000000000000000000000000000').map(d=>'<option value="'+escape(d.device_id)+'">'+escape(d.model?'搜狗 '+d.model:'搜狗 E1（旧设备标识）')+' · '+escape(d.device_id.slice(0,12))+'</option>').join('')+'</select><label class="provider-label" for="original-inventory">USB 原始文件清单（JSON）</label><input id="original-inventory" type="file" accept=".json,application/json"><div class="provider-actions">'+button('original-match','匹配并恢复',true)+'</div>';
    action('original-match',async()=>{
     const device_id=val('original-device'),file=find('original-inventory')?.files?.[0];
     if(!device_id||!file||file.size>2097152)throw Error('请选择正确设备和不超过 2 MB 的原始文件清单');
     let data;try{data=JSON.parse(await file.text())}catch{throw Error('原始文件清单无效')}
     if(!Array.isArray(data.files)||!data.files.length)throw Error('清单没有音频文件');
     const files=data.files.map(f=>({filename:f.filename,format:f.format,size:f.size,sha256:f.sha256}));
     const request={device_id,files,apply:false},v=await api('/v1/admin/original-names/recover',request);
     const msg='录音笔清单：'+(data.model||'未知型号')+'，可恢复 '+v.matched+' 份；已有原名 '+v.already+' 份；未匹配 '+v.unmatched+' 份；同内容歧义 '+v.ambiguous+' 份。';
     if(!v.matched){notify(msg);return}
     if(!confirm(msg+' 确认这是所选设备的原始清单并开始恢复？只写原名，不重新上传音频。'))return;
     const result=await api('/v1/admin/original-names/recover',{...request,apply:true});
     save(await api('/v1/admin/settings/providers'));render('storage');notify('已恢复 '+result.matched+' 份原始文件名，存储自动归档。');
    });
   });
   action('storage-switch',async()=>{if(!confirm('确认切换主副存储？原数据不会删除。'))return;save(await api('/v1/admin/settings/providers',{action:'storage_switch',consent:true}));render('storage');notify('主副存储已切换。')});
   action('storage-disable',async()=>{if(!confirm('确认停用副存储？副存储原文件保留，后续不会继续同步。'))return;save(await api('/v1/admin/settings/providers',{action:'storage_disable_secondary',consent:true}));render('storage');notify('副存储已停用，历史文件保留。')});
   action('provider-skip',async()=>onSkip(settings));
  }
  function ai(){
   root.innerHTML=tabs()+(wizard?'<h2>AI 服务</h2>':'')+'<p>硅基流动 SiliconFlow · '+(settings.ai_configured?'已配置':'尚未配置')+'</p>'+
    (!settings.storage_configured?'<p class="provider-note">请先配置本地存储或云存储，再启用 AI 服务。</p>':'')+
    (settings.ai_configured?'<div class="provider-note"><strong>当前已保存的模型</strong><span>语音识别：'+escape(settings.asr)+'</span><span>文本处理：'+escape(settings.text_model||(settings.proofread===settings.summary?settings.proofread:'旧配置：'+settings.proofread+' / '+settings.summary))+'</span>'+(settings.legacy_text_models?'<span>保存新的统一模型后才会合并旧配置。</span>':'')+'</div>':'<p class="provider-note">获取列表后，请选择一个语音识别模型和一个统一文本处理模型（校对、总结、章节、金句、待办）。模型不会自动选为其他收费模型。</p>')+
    '<p class="provider-note">正式录音语音识别建议选择带时间戳的模型，否则不能按音频位置校对。腾讯云录音文件识别每月免费额度 10 小时，超额可能计费；以官方账户权益为准。</p>'+field('tencent-id','腾讯云 SecretId','password','',settings.tencent_configured?'留空保留':'选择腾讯云时填写')+field('tencent-key','腾讯云 SecretKey','password','',settings.tencent_configured?'留空保留':'选择腾讯云时填写')+field('provider-api-key','硅基流动 API Key','password','',settings.ai_configured?'留空保留已保存密钥':'请输入新版 API Key')+'<p class="provider-note">2026 年 12 月 9 日 20:00（北京时间）前创建的旧版密钥将于 2027 年 1 月 1 日失效。请在 <a href="https://cloud.siliconflow.cn/account/ak" target="_blank" rel="noopener noreferrer">硅基流动控制台</a> 新建密钥，获取可用模型并保存；确认正常后删除旧密钥。新版密钥沿用现有接口，无需更换模型。</p>'+
    '<p class="provider-note"><strong>录音过程中的实时转文字</strong><label class="provider-label" for="live-model">实时转文字模型</label><select id="live-model"><option value="FunAudioLLM/SenseVoiceSmall">SenseVoiceSmall · 无时间戳</option></select><span>独立使用硅基流动 SenseVoiceSmall，近实时预览，不保存至逐字稿。免费权益以供应商为准。</span><label class="provider-consent"><input id="live-enabled" type="checkbox" '+(settings.live_enabled?'checked':'')+'>启用实时转写（录音过程中的文本预览）</label></p>'+button('provider-load','获取可用模型')+'<div id="provider-model-fields"></div><p class="provider-note">获取列表只验证密钥与模型可用性，不进行收费推理。免费标记依据硅基流动中国站 2026-12-07 官方价格；未核实模型请查看 <a href="https://www.siliconflow.cn/pricing" target="_blank" rel="noopener noreferrer">官方定价</a>。不会自动切换付费模型。</p>'+
    '<label class="provider-consent"><input type="checkbox" id="provider-consent">确认启用后自动处理已同步及后续录音，可能产生供应商费用。</label>'+
    '<div class="provider-actions">'+(wizard?button('provider-back','返回存储方式')+button('provider-skip','暂时跳过'):'')+button('provider-save',wizard?'保存并完成':'保存配置',true)+'</div>';
   let loadedKey=null;
   const groups=[['provider-asr','语音识别'],['provider-text','文本处理']];
   const selections=()=>Object.fromEntries(groups.map(([id])=>[id,selected(id)]));
   function showModels(previous){
    const p=find('provider-model-fields');
    const a=(settings.asr_options||[]).filter(m=>m.id===asrRecommended||available.asr.includes(m.id)),options=available.chat.map(id=>({id}));
    p.innerHTML=models('语音识别','provider-asr',a,previous['provider-asr'])+models('文本处理（校对、总结、章节、金句、待办）','provider-text',options,previous['provider-text'],true);
    p.querySelectorAll('.provider-search').forEach(i=>i.oninput=()=>{
     i.parentElement.querySelectorAll('.provider-option').forEach(l=>l.hidden=!l.textContent.toLowerCase().includes(i.value.trim().toLowerCase()));
    });
    p.querySelectorAll('input[type=radio]').forEach(r=>r.onchange=()=>{
     const group=r.closest('fieldset');group.classList.remove('provider-missing');
     group.querySelector('.provider-choice').textContent='已选择：'+r.closest('label').querySelector('strong').textContent.trim();
    });
   }
   find('provider-api-key').oninput=()=>{
    if(loadedKey!==null&&val('provider-api-key').trim()!==loadedKey){
     available=null;loadedKey=null;find('provider-model-fields').replaceChildren();notify('API Key 已变更，请重新获取可用模型。');
    }
   };
   action('provider-load',async()=>{
    const key=val('provider-api-key').trim();
    const previous=available?selections():{'provider-asr':settings.ai_configured?settings.asr||asrRecommended:asrRecommended,'provider-text':settings.text_model||(settings.proofread===settings.summary?settings.proofread:'')||(!settings.ai_configured?textRecommended:'')};
    available=null;loadedKey=null;
    find('provider-model-fields').replaceChildren();
    notify('正在获取可用模型…');
    available=await api('/v1/admin/settings/providers',{action:'ai_models',api_key:key});
    loadedKey=key;
    if(visible()){showModels(previous);notify('已获取模型列表，请确认正式语音识别与文本处理模型。');}
   });
   action('provider-save',async()=>{
    if(!settings.storage_configured)throw Error('请先配置录音存储');
    if(!available||loadedKey!==val('provider-api-key').trim())throw Error('请先获取当前 API Key 的可用模型');
    const choices=selections();
    for(const [id,label] of groups){
     if(!choices[id]){
      const section=find(id+'-group');section.classList.add('provider-missing');
      section.scrollIntoView({block:'start',behavior:'smooth'});
      throw Error('请选择'+label+'模型');
     }
    }
    if(!find('provider-consent').checked){
     find('provider-consent').scrollIntoView({block:'center',behavior:'smooth'});
     throw Error('请勾选确认 AI 服务可能产生的费用');
    }
    notify('正在核对模型并保存…');
    const v=await api('/v1/admin/settings/providers',{action:'ai_save',api_key:val('provider-api-key').trim(),asr:choices['provider-asr'],tencent_id:val('tencent-id').trim(),tencent_key:val('tencent-key').trim(),live_enabled:find('live-enabled').checked,text_model:choices['provider-text'],consent:find('provider-consent').checked});
    save(v);if(!visible())return;if(wizard)onNext(v);else{render('ai');notify('AI 服务配置已保存。')}
   });
   action('provider-back',async()=>onBack(settings));action('provider-skip',async()=>onSkip(settings));
  }
  render(start);
  return {destroy(){active=false;root.replaceChildren()}};
 }
 return {mount};
})();

// A single app-styled select implementation shared by setup and all PWA
// screens. Keep the native control for legacy value/change handlers, but never
// display its operating-system picker.
(function appSelects(){
 function enhance(s){
  if(s.dataset.appSelect)return;s.dataset.appSelect='1';
  const box=document.createElement('div');box.className='app-select';
  const button=document.createElement('button');button.type='button';button.className='app-select-trigger';button.setAttribute('aria-haspopup','listbox');button.setAttribute('aria-expanded','false');
  const list=document.createElement('div');list.className='app-select-options';list.setAttribute('role','listbox');list.hidden=true;
  box.append(button,list);s.after(box);s.classList.add('app-select-native');s.tabIndex=-1;s.setAttribute('aria-hidden','true');
  const close=()=>{list.hidden=true;button.setAttribute('aria-expanded','false')};
  const sync=()=>{button.textContent=s.selectedOptions[0]?.textContent||'请选择';button.disabled=s.disabled;button.setAttribute('aria-label',s.getAttribute('aria-label')||s.labels?.[0]?.textContent||button.textContent)};
  const open=()=>{if(s.disabled)return;list.replaceChildren();for(const opt of s.options){
   const item=document.createElement('button');item.type='button';item.textContent=opt.textContent;item.disabled=opt.disabled;item.setAttribute('role','option');item.setAttribute('aria-selected',String(opt.selected));
   item.onclick=()=>{s.value=opt.value;s.dispatchEvent(new Event('change',{bubbles:true}));sync();close();button.focus()};list.append(item)
  }list.hidden=false;button.setAttribute('aria-expanded','true');(list.querySelector('[aria-selected=true]:not(:disabled)')||list.querySelector('button:not(:disabled)'))?.focus()};
  button.onclick=()=>list.hidden?open():close();
  box.addEventListener('keydown',e=>{if(e.key==='Escape'){close();button.focus();e.preventDefault();e.stopPropagation()}else if(e.key==='ArrowDown'||e.key==='ArrowUp'){e.preventDefault();if(list.hidden){open();return}const items=[...list.querySelectorAll('button:not(:disabled)')];let n=items.indexOf(document.activeElement);items[(n+(e.key==='ArrowDown'?1:-1)+items.length)%items.length]?.focus()}});
  box.addEventListener('focusout',e=>{if(!box.contains(e.relatedTarget))close()});
  s.addEventListener('change',sync);new MutationObserver(sync).observe(s,{attributes:true,childList:true,subtree:true});sync()
 }
 const scan=()=>document.querySelectorAll('select:not([data-app-select])').forEach(enhance);
 new MutationObserver(scan).observe(document.documentElement,{childList:true,subtree:true});scan();
})();
