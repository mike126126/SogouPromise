const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
const source=fs.readFileSync('frontend/app/integration.js','utf8');
const app=fs.readFileSync('frontend/app/app.js','utf8');
const cancel={focus(){this.focused=true},disabled:false},submit={textContent:''};
let order=[];
cancel.parentElement={insertBefore(node,before){assert.equal(node,submit);assert.equal(before,cancel);order=[node,before]}};
for(const button of [cancel,submit])button.classList={replace(old,next){assert.equal(button.cls,old);button.cls=next;return true}};
const modal={open:false,querySelector(sel){return sel==='[data-cancel]'?cancel:submit},addEventListener(){},removeEventListener(){}};
const ctx=vm.createContext({
 session:{},webProviderMode:true,providerSettings:{backup_original:false},syncPolicyRequest:null,syncPolicyRevision:0,remoteEpoch:0,
 state:{page:'settings'},render(){},dialog:modal,openDialog(title,description,body,button,confirm){cancel.cls='secondary';submit.cls='primary';cancel.focused=false;order=[cancel,submit];modal.open=true;modal.title=title;modal.description=description;modal.body=body;modal.button=button;modal.confirm=confirm},document:{querySelector(){return null}},errorText:e=>e.message,
 calls:[],messages:[],toast(msg){ctx.messages.push(msg)},apiCall:async(path,body)=>{ctx.calls.push({path,body});return {backup_original:body.backup_original}}
});
vm.runInContext(source.slice(source.indexOf('function recordingSyncPolicyRow(){'),source.indexOf('function serverSettings(){')),ctx);
const markup=()=>ctx.recordingSyncPolicyRow();
(async()=>{
 assert.match(markup(),/role="switch" aria-checked="true"/);
 assert.match(markup(),/aria-label="快速同步"/);
 assert.doesNotMatch(markup(),/仅同步降噪音频/);
 assert.match(markup(),/仅有一种格式时仍会同步/);
 assert.doesNotMatch(app,/wifiOnly|仅 Wi-Fi 同步|设置录音同步|record-sync-original/);
 assert.ok(app.includes("toggleRow('自动同步','联网后自动刷新录音列表，录音笔上传由设备端独立管理。','autoSync')+\n recordingSyncPolicyRow()"));
 assert.ok(!source.includes('<h2>录音同步</h2>'));
 await ctx.toggleRecordingSyncPolicy();
 assert.equal(modal.open,true);
 assert.match(modal.title,/WAV 原始录音/);
 assert.match(modal.body,/忽大忽小/);
 assert.match(modal.body,/无损格式并不意味着听感更好/);
 assert.match(modal.body,/云端存储占用/);
 assert.equal(cancel.textContent,'保持开启');
 assert.equal(modal.button,'确认关闭');
 assert.match(modal.description,/关闭「快速同步」后/);
 assert.deepEqual(order,[submit,cancel]);
 assert.equal(cancel.cls,'primary');
 assert.equal(submit.cls,'secondary');
 assert.equal(cancel.focused,true);
 assert.equal(ctx.calls.length,0);
 assert.match(markup(),/aria-checked="true"/);
 modal.open=false; // cancel: no request or preference change
 assert.equal(ctx.calls.length,0);
 assert.match(markup(),/aria-checked="true"/);
 await ctx.toggleRecordingSyncPolicy();
 assert.equal(await modal.confirm(modal),true);
 modal.open=false;
 assert.equal(ctx.calls[0].path,'/v1/admin/settings/providers');
 assert.equal(ctx.calls[0].body.action,'sync_policy');
 assert.equal(ctx.calls[0].body.backup_original,true);
 assert.match(markup(),/aria-checked="false"/);
 await ctx.toggleRecordingSyncPolicy();
 assert.equal(modal.open,false);
 assert.equal(ctx.calls[1].body.backup_original,false);
 assert.match(markup(),/aria-checked="true"/);
 let resolve;
 ctx.apiCall=(path,body)=>{ctx.calls.push({path,body});return new Promise(r=>{resolve=r})};
 await ctx.toggleRecordingSyncPolicy();
 const pending=modal.confirm(modal);
 assert.match(markup(),/正在保存/);
 assert.match(markup(),/disabled aria-disabled="true"/);
 await ctx.toggleRecordingSyncPolicy();
 assert.equal(ctx.calls.length,3);
 assert.equal(cancel.disabled,true);
 resolve({backup_original:true});assert.equal(await pending,true);modal.open=false;
 assert.equal(cancel.disabled,false);
 assert.match(markup(),/aria-checked="false"/);
 ctx.apiCall=async()=>{throw Error('模拟网络错误')};
 await ctx.toggleRecordingSyncPolicy();
 assert.match(markup(),/aria-checked="false"/);
 assert.match(ctx.messages.at(-1),/保存失败：模拟网络错误/);
 assert.doesNotMatch(markup(),/disabled/);
 // A failed confirmed off-transition keeps the modal open for retry,
 // leaves MP3-only active, and never reports success.
 ctx.providerSettings={backup_original:false};
 await ctx.toggleRecordingSyncPolicy();
 assert.equal(await modal.confirm(modal),false);
 assert.equal(modal.open,true);
 assert.equal(cancel.disabled,false);
 assert.match(markup(),/aria-checked="true"/);
 modal.open=false;
 ctx.providerSettings={};
 assert.match(markup(),/暂无法读取同步设置/);
 assert.match(markup(),/disabled/);
 await ctx.toggleRecordingSyncPolicy();
 ctx.webProviderMode=false;
 assert.equal(markup(),'');
 console.log('PASS: WAV confirmation, cancel without mutation, direct re-enable, server-backed policy, duplicate click guard, retry and unavailable state');
})().catch(e=>{console.error(e);process.exitCode=1});
