'use strict';
// Only the static application shell is cached. Recordings and private data remain on the self-hosted server.
const VERSION='sogou-promise-shell-v4.3.11-release-0.14.11-device-models-photos-v2';
const STATIC=['index.html','style.css','app.js','integration.js','providers.js','providers.css','pwa.js','manifest.webmanifest','logo.webp','device-e1.webp','device-e2.webp','icon-192.png','icon-512.png','icon-180.png','icon-maskable.png','icon-app-192.png','icon-app-512.png','icon-app-maskable.png'];
const root=self.registration.scope;
const urls=STATIC.map(p=>new URL(p,root).href);
self.addEventListener('install',event=>event.waitUntil((async()=>{
 const cache=await caches.open(VERSION);
 for(const url of urls){
   const response=await fetch(url,{cache:'reload',credentials:'same-origin'});
   if(!response.ok||response.redirected)throw new Error('Static app shell unavailable');
   if(url.endsWith('index.html') && !(await response.clone().text()).includes('id="app"'))throw new Error('Invalid app shell');
   await cache.put(url,response);
 }
})()));
self.addEventListener('activate',event=>event.waitUntil((async()=>{
 for(const key of await caches.keys())if(key.startsWith('sogou-promise-shell-')&&key!==VERSION)await caches.delete(key);
 await self.clients.claim();
})()));
self.addEventListener('message',event=>{if(event.data?.type==='SKIP_WAITING')event.waitUntil(self.skipWaiting())});
self.addEventListener('fetch',event=>{
 const req=event.request,url=new URL(req.url);if(req.method!=='GET'||url.origin!==new URL(root).origin)return;
 const pathname=url.pathname,base=new URL(root).pathname;
 if(req.mode==='navigate'&&(pathname===base||pathname===base+'index.html')){
   // Honor host authentication online, but serve a coherent cached app shell when offline.
   event.respondWith((async()=>{
     const cache=await caches.open(VERSION),shell=await cache.match(new URL('index.html',root).href);
     try{
       const network=await fetch(req);
       if(network.ok&&!network.redirected&&(network.headers.get('content-type')||'').includes('text/html')){
         const html=await network.clone().text();
         if(html.includes('id="app"'))return shell||network;
       }
       if(network.status>=500&&shell)return shell;
       return network; // Sign-in, permission denials and other network responses are never cached.
     }catch(error){if(shell)return shell;throw error}
   })());return;
 }
 // No API, account, externally hosted media, or sign-in response is cached.
 if(url.search)return;
 const exact=url.origin+url.pathname;
 if(urls.includes(exact))event.respondWith((async()=>{const cache=await caches.open(VERSION);return await cache.match(exact)||fetch(req)})());
});

