const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
const source=fs.readFileSync('frontend/app/integration.js','utf8');
const ctx=vm.createContext({esc:s=>String(s).replace(/[&<>"']/g,x=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[x]))});
vm.runInContext(source.slice(source.indexOf('function mdInline('),source.indexOf('function cloudSummary('))+
source.slice(source.indexOf('function splitSummary('),source.indexOf('async function taskKey(')),ctx);
const html=ctx.safeMarkdown('### 标题\n- **一级**\n  - *二级*\n- [ ] 待办\n> 引用\n| 项目 | 值 |\n|---|---|\n| A | B |\n<img src=x onerror=alert(1)>');
assert.ok(html.includes('<strong>一级</strong><ul><li><em>二级</em></li></ul>'));
assert.ok(html.includes('<table>')&&html.includes('<td>B</td>'));
assert.ok(html.includes('☐ 待办')&&html.includes('&lt;img')&&!html.includes('<img'));
const tasks=ctx.summaryTasks('## 待办事项\n- [ ] 第一条\n- [x] 第一条\n- [ ] 第二条');
assert.equal(tasks.length,2);assert.equal(tasks[1].index,2);
console.log('PASS: safe nested Markdown, table, HTML escaping and stable task-key indices');

const timed=ctx.safeMarkdown('## [音频 00:01:02] 主题\n> [音频 00:02:00] 原话', 100);
assert.ok(timed.includes('data-seconds="62"')&&!timed.includes('data-seconds="120"'));
assert.ok(!ctx.safeMarkdown('## [音频 00:01:02] 主题').includes('data-act="seek-summary"'));
assert.ok(!ctx.safeMarkdown('> [音频 00:70:02] 异常',10000).includes('data-act="seek-summary"'));
console.log('PASS: playback links only for trusted, bounded source timestamps; rich copy remains plain HTML');

const app=fs.readFileSync('frontend/app/app.js','utf8');
vm.runInContext(app.slice(app.indexOf('function stageBadge('),app.indexOf('function dateLabel(')),ctx);
const ready=ctx.transcriptBadges({asrState:'done',proofState:'done',summaryDoneState:true});
assert.ok(/已转写.*已校对.*is-complete">已总结/.test(ready));
assert.ok(ctx.transcriptBadges({asrState:'done',proofState:'done',summaryDoneState:false}).endsWith('status">未总结</span>'));
assert.ok(!ctx.transcriptBadges({asrState:'no_speech',summaryDoneState:false}).includes('未总结'));
console.log('PASS: independent summary badge, complete color and no-speech layout');

vm.runInContext(source.slice(source.indexOf('function applyProcessingBadges('),source.indexOf('async function refreshDetail(')),ctx);
for(const [field,stage] of [['asrState','转写'],['proofState','校对'],['summaryState','总结']]){
 for(const status of ['queued','running','retry']){
  const row={asrState:'done',proofState:'done',summaryDoneState:true,[field]:status};
  assert.ok(ctx.transcriptBadges(row).includes('is-active" title='));
  assert.ok(ctx.transcriptBadges(row).includes('>'+stage+'中</span>'));
 }
 assert.ok(ctx.transcriptBadges({[field]:'blocked'}).includes('>'+stage+'受阻</span>'));
}
const rec={};
const job=(kind,template,state,result='')=>({kind,template,state,result});
ctx.applyProcessingBadges(rec,[job('asr','','done'),job('proofread','','running'),job('summary','general','done','已完成内容'),job('summary','interview','retry')]);
assert.equal(rec.proofState,'running');assert.equal(rec.summaryState,'retry');assert.equal(rec.summaryDoneState,true);
assert.match(ctx.transcriptBadges(rec),/已转写.*校对中.*总结中/);
ctx.applyProcessingBadges(rec,[job('asr','','done'),job('proofread','','done'),job('summary','general','done','已完成内容'),job('summary','interview','blocked')]);
assert.equal(rec.summaryState,'done');assert.match(ctx.transcriptBadges(rec),/已转写.*已校对.*已总结/);
ctx.applyProcessingBadges(rec,[job('asr','','done'),job('summary','general','done',' '),job('summary','interview','blocked')]);
assert.equal(rec.summaryState,'blocked');assert.equal(rec.summaryDoneState,false);
ctx.applyProcessingBadges(rec,[]);assert.equal(rec.summaryState,'');assert.equal(rec.summaryDoneState,false);
assert.match(ctx.transcriptBadges({asrState:'running',transcript:{segments:['旧稿']}}),/转写中/);
assert.match(ctx.transcriptBadges({proofState:'running',transcript:{status:'reviewed'}}),/校对中/);
console.log('PASS: all three active labels, queued/retry hints, blocked state, and concurrent template precedence');

const v5='# 智能总结\n## 主题\n### 金句精选\n- **观点**\n# 章节概要\n## [音频 00:00:12] 主题\n# 金句精选\n> [音频 00:00:20] 真正值得记录的原话。\n# 待办事项\n- 待确认 · 发送资料';
const v5sections=ctx.splitSummary(v5,5);
assert.ok(v5sections.overview.includes('### 金句精选')&&v5sections.overview.includes('- **观点**'));
assert.ok(ctx.safeMarkdown(v5sections.chapters,30).includes('data-seconds="12"'));
assert.ok(ctx.safeMarkdown(v5sections.quotes,30).includes('data-seconds="20"'));
assert.equal(ctx.summaryTasks(v5,5)[0].text,'待确认 · 发送资料');
console.log('PASS: V5 nested headings cannot switch sections; source links and follow-ups preserved');
