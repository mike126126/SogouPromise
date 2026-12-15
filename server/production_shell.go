package main

import (
 "bytes"
 "embed"
 "net/http"
 "time"
)

//go:embed pwa_app/*
var productionShell embed.FS

var shellTypes=map[string]string{
 "index.html":"text/html; charset=utf-8",
 "app.js":"text/javascript; charset=utf-8",
 "integration.js":"text/javascript; charset=utf-8",
 "providers.js":"text/javascript; charset=utf-8",
 "providers.css":"text/css; charset=utf-8",
 "pwa.js":"text/javascript; charset=utf-8",
 "sw.js":"text/javascript; charset=utf-8",
 "style.css":"text/css; charset=utf-8",
 "manifest.webmanifest":"application/manifest+json",
 "logo.webp":"image/webp","device-e1.webp":"image/webp","device-e2.webp":"image/webp",
 "icon-app-192.png":"image/png","icon-app-512.png":"image/png","icon-app-maskable.png":"image/png",
 "ios-startup-1080x2340.png":"image/png",
 "ios-startup-1125x2436.png":"image/png",
 "ios-startup-1136x640.png":"image/png",
 "ios-startup-1170x2532.png":"image/png",
 "ios-startup-1179x2556.png":"image/png",
 "ios-startup-1206x2622.png":"image/png",
 "ios-startup-1242x2208.png":"image/png",
 "ios-startup-1242x2688.png":"image/png",
 "ios-startup-1284x2778.png":"image/png",
 "ios-startup-1290x2796.png":"image/png",
 "ios-startup-1320x2868.png":"image/png",
 "ios-startup-1334x750.png":"image/png",
 "ios-startup-1488x2266.png":"image/png",
 "ios-startup-1536x2048.png":"image/png",
 "ios-startup-1620x2160.png":"image/png",
 "ios-startup-1640x2360.png":"image/png",
 "ios-startup-1668x2224.png":"image/png",
 "ios-startup-1668x2388.png":"image/png",
 "ios-startup-1792x828.png":"image/png",
 "ios-startup-2048x1536.png":"image/png",
 "ios-startup-2048x2732.png":"image/png",
 "ios-startup-2064x2752.png":"image/png",
 "ios-startup-2160x1620.png":"image/png",
 "ios-startup-2208x1242.png":"image/png",
 "ios-startup-2224x1668.png":"image/png",
 "ios-startup-2266x1488.png":"image/png",
 "ios-startup-2340x1080.png":"image/png",
 "ios-startup-2360x1640.png":"image/png",
 "ios-startup-2388x1668.png":"image/png",
 "ios-startup-2436x1125.png":"image/png",
 "ios-startup-2532x1170.png":"image/png",
 "ios-startup-2556x1179.png":"image/png",
 "ios-startup-2622x1206.png":"image/png",
 "ios-startup-2688x1242.png":"image/png",
 "ios-startup-2732x2048.png":"image/png",
 "ios-startup-2752x2064.png":"image/png",
 "ios-startup-2778x1284.png":"image/png",
 "ios-startup-2796x1290.png":"image/png",
 "ios-startup-2868x1320.png":"image/png",
 "ios-startup-640x1136.png":"image/png",
 "ios-startup-750x1334.png":"image/png",
 "ios-startup-828x1792.png":"image/png",
 "icon-180.png":"image/png","icon-192.png":"image/png","icon-512.png":"image/png","icon-maskable.png":"image/png",
}
func serveProductionShell(w http.ResponseWriter,r *http.Request){
 name:=r.URL.Path
 if name=="/"{name="/index.html"}
 if len(name)<2{http.NotFound(w,r);return}
 name=name[1:]
 typ,ok:=shellTypes[name]
 if !ok{http.NotFound(w,r);return}
 data,e:=productionShell.ReadFile("pwa_app/"+name)
 if e!=nil{http.Error(w,"application unavailable",503);return}
 w.Header().Set("Content-Type",typ)
 // Only the static shell allows style attributes, which are used by the
 // approved prototype for progress, position and layout. Scripts stay strict.
 w.Header().Set("Content-Security-Policy","default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; media-src 'self' blob:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
 w.Header().Set("Cache-Control","no-cache")
 if name=="sw.js"{w.Header().Set("Service-Worker-Allowed","/");w.Header().Set("Cache-Control","no-store")}
 http.ServeContent(w,r,name,time.Time{},bytes.NewReader(data))
}

