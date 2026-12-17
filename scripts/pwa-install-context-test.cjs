'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const src = fs.readFileSync('frontend/app/pwa.js','utf8');
assert.equal(src,fs.readFileSync('server/pwa_app/pwa.js','utf8'));
async function run(secure,standalone){
 const listeners = {};
 const window = {isSecureContext:secure,addEventListener:(n,fn)=>{listeners[n]=fn},dispatchEvent:()=>{}};
 const ctx = {window,navigator:{standalone,onLine:true},document:{querySelector:()=>null},matchMedia:()=>({matches:false}),addEventListener:()=>{},CustomEvent:class{}};
 vm.runInNewContext(src,ctx);
 const p = window.PromisePWA;
 assert.equal(p.secureContext,secure);
 let calls=0;
 p.installEvent={prompt:async()=>{calls++},userChoice:Promise.resolve({outcome:'accepted'})};
 assert.equal(await p.install(),standalone?'installed':secure?'accepted':'insecure');
 assert.equal(calls,secure&&!standalone?1:0);
}
(async()=>{await run(false,false);await run(true,false);await run(true,true);console.log('PWA installation context checks passed')})().catch(e=>{console.error(e);process.exitCode=1});
