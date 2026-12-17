'use strict';
(() => {
 const displayModes=['standalone','minimal-ui','window-controls-overlay'].map(mode=>matchMedia('(display-mode: '+mode+')'));
 const installed=()=>displayModes.some(m=>m.matches)||navigator.standalone===true;
 const pwa={version:'4.0.9',secureContext:window.isSecureContext===true,supported:'serviceWorker' in navigator&&window.isSecureContext===true,ready:false,registration:null,waiting:null,installEvent:null,installed:installed(),online:navigator.onLine,checking:false,manifestStatus:'checking'};
 window.PromisePWA=pwa;
 const emit=()=>window.dispatchEvent(new CustomEvent('pwa-status'));
 const manifestLink=document.querySelector('link[rel="manifest"]');
 if(manifestLink){
   fetch(manifestLink.href,{credentials:'include',cache:'no-cache'}).then(async response=>{
     if(!response.ok){pwa.manifestStatus=response.status===401||response.status===403?'auth':'error';return}
     const m=await response.json();
     pwa.manifestStatus=m.name&&m.start_url&&Array.isArray(m.icons)&&m.icons.length?'ready':'invalid';
   }).catch(()=>{pwa.manifestStatus='error'}).finally(emit);
 }else {pwa.manifestStatus='invalid'}

 window.addEventListener('beforeinstallprompt',e=>{e.preventDefault();pwa.installEvent=e;emit()});
 window.addEventListener('appinstalled',()=>{pwa.installEvent=null;pwa.installed=true;emit()});
 displayModes.forEach(m=>m.addEventListener?.('change',()=>{pwa.installed=installed();emit()}));
 addEventListener('online',()=>{pwa.online=true;emit();pwa.registration?.update().catch(()=>{})});
 addEventListener('offline',()=>{pwa.online=false;emit()});
 pwa.install=async()=>{
   if(pwa.installed)return 'installed';
   if(!pwa.secureContext)return 'insecure';
   if(!pwa.installEvent)return 'manual';
   const event=pwa.installEvent;
   try{await event.prompt();const choice=await event.userChoice;pwa.installEvent=null;emit();return choice.outcome==='accepted'?'accepted':'dismissed'}catch{return 'manual'}
 };
 pwa.check=async()=>{if(!pwa.online)return 'offline';if(!pwa.registration)return 'unavailable';pwa.checking=true;emit();try{await pwa.registration.update();return 'checked'}catch{return 'error'}finally{pwa.checking=false;emit()}};
 let reloading=false,requested=false;
 const reloadOnce=()=>{if(!reloading){reloading=true;location.reload()}};
 pwa.apply=()=>{
   const worker=pwa.registration?.waiting||pwa.waiting;if(!worker)return false;
   requested=true;
   worker.addEventListener('statechange',()=>{if(worker.state==='activated'){pwa.waiting=null;emit();reloadOnce()}});
   worker.postMessage({type:'SKIP_WAITING'});
   // Handle a state transition that happens between registration and listener attachment.
   if(worker.state==='activated'){pwa.waiting=null;emit();reloadOnce()}
   return true
 };
 if(pwa.supported){
   navigator.serviceWorker.addEventListener('controllerchange',()=>{if(requested){pwa.waiting=null;reloadOnce()}else {pwa.ready=true;pwa.waiting=pwa.registration?.waiting||null;emit()}});
   navigator.serviceWorker.register('./sw.js',{updateViaCache:'none'}).then(reg=>{
     pwa.registration=reg;pwa.waiting=reg.waiting;
     const observe=worker=>{worker?.addEventListener('statechange',()=>{if(worker.state==='installed'&&navigator.serviceWorker.controller){pwa.waiting=reg.waiting||worker;emit()}if(worker.state==='activated'){pwa.ready=true;pwa.waiting=reg.waiting||null;emit();if(requested)reloadOnce()}})};
     observe(reg.installing);reg.addEventListener('updatefound',()=>observe(reg.installing));
     navigator.serviceWorker.ready.then(()=>{pwa.ready=true;emit()});
     pwa.ready=!!navigator.serviceWorker.controller;emit();
   }).catch(error=>{pwa.error=String(error);emit()});
   document.addEventListener('visibilitychange',()=>{if(document.visibilityState==='visible'&&pwa.online)pwa.registration?.update().catch(()=>{})});
 }
})();

