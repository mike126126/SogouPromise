package main

import (
 "context"
 "database/sql"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "os"
 "os/signal"
 "path/filepath"
 "strings"
 "sync"
 "syscall"
 "time"
)

const webSetupSchema = `CREATE TABLE IF NOT EXISTS web_install(id INTEGER PRIMARY KEY CHECK(id=1),origin TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS web_provider_config(id INTEGER PRIMARY KEY CHECK(id=1), ciphertext BLOB NOT NULL);`

type webRuntime struct{
 s *store
 gate sync.RWMutex
 configMu sync.Mutex
 storageWork sync.Mutex // excludes replacement of an in-flight primary, not adding a replica
 handler *productionHandler
 expectedOrigin string
 cfg webProviderConfig
 // Internal dependency for synthetic model-catalog tests. Production always
 // uses the fixed SiliconFlow API (not configurable by a request).
 lookupModels func(context.Context,string,string)([]string,error)
}

func openWebStore(dir string)(*store,error){
 // An existing nonempty instance directory without its database is not fresh.
 // Never recreate a lost database beside surviving objects or keys.
 entries,e:=os.ReadDir(dir)
 if e==nil&&len(entries)>0{
  f,e:=os.Lstat(filepath.Join(dir,"app.sqlite"))
  if e!=nil||!f.Mode().IsRegular()||f.Size()==0{
   // Docker may pre-mount an empty private audio directory. Only this
   // exact fresh layout is permitted without a database.
   freshMount:=false
   if errors.Is(e,os.ErrNotExist)&&len(entries)==1&&entries[0].Name()==localAudioDir{
    audio:=filepath.Join(dir,localAudioDir)
    st,er:=os.Lstat(audio)
    if er==nil&&st.IsDir()&&st.Mode().Perm()&0077==0{
     names,er:=os.ReadDir(audio);freshMount=er==nil&&len(names)==0
    }
   }
   if !freshMount{return nil,errors.New("existing instance database missing or invalid; restore your backup")}
  }
 }
 if e!=nil&&!errors.Is(e,os.ErrNotExist){return nil,e}
 for _,name:=range []string{"app.sqlite-wal","app.sqlite-shm","master.key"}{
  if f,e:=os.Lstat(filepath.Join(dir,name));e==nil&&!f.Mode().IsRegular(){return nil,errors.New("unsafe instance file")}
 }
 return openStore(dir)
}

func newWebRuntime(s *store,expected string)(*webRuntime,error){
 t:=&webRuntime{s:s,expectedOrigin:expected}
 if fnosStorageEnabled()&&expected!=""{return nil,errors.New("NAS uses request origin, omit --origin")}
 if expected!=""{if _,e:=newProduction(s,expected,true);e!=nil{return nil,e}}
 var origin string
 e:=s.db.QueryRow("SELECT origin FROM web_install WHERE id=1").Scan(&origin)
 var admins,targets,devices int
 if err:=s.db.QueryRow("SELECT (SELECT count(*) FROM admin),(SELECT count(*) FROM stageb_config),(SELECT count(*) FROM devices)").Scan(&admins,&targets,&devices);err!=nil{return nil,err}
 if errors.Is(e,sql.ErrNoRows){
  if admins!=0||targets!=0||devices!=0{return nil,errors.New("existing or legacy instance: use original deployment mode or restore installation data")}
  return t,nil
 }
 if e!=nil{return nil,e}
 if admins!=1{return nil,errors.New("installed instance has no administrator; restore backup")}
 if expected!=""&&expected!=origin{return nil,errors.New("saved origin differs from requested origin")}
 h,e:=newWebProduction(s,origin);if e!=nil{return nil,e}
 t.handler=h
 t.cfg,e=loadWebProviders(s);if e!=nil{return nil,e}
 s.phaseB,e=t.cfg.stage(s);if e!=nil{return nil,e}
 if (s.phaseB==nil)!=(targets==0){return nil,errors.New("storage configuration missing or inconsistent")}
 if targets!=0{
  var target string
  if e=s.db.QueryRow("SELECT target FROM stageb_config WHERE id=1").Scan(&target);e!=nil||target!=t.cfg.target(){return nil,errors.New("storage target mismatch; restore configuration")}
 }
 return t,nil
}

func webHeaders(w http.ResponseWriter){
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("Referrer-Policy","no-referrer")
 w.Header().Set("X-Frame-Options","DENY")
 w.Header().Set("Strict-Transport-Security","max-age=31536000")
 w.Header().Set("X-Robots-Tag","noindex, nofollow")
 w.Header().Set("Content-Security-Policy","default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
}
func(t *webRuntime) ServeHTTP(w http.ResponseWriter,r *http.Request){
 webHeaders(w)
 // Dedicated local readiness endpoint for the Native lifecycle script.
 if fnosStorageEnabled()&&r.Method=="GET"&&r.URL.Path=="/healthz"&&fnosLocalHealthHost(r){
  peer,_,e:=net.SplitHostPort(r.RemoteAddr)
  if e==nil&&net.ParseIP(peer).IsLoopback()&&r.TLS==nil&&r.Header.Get("X-Forwarded-Proto")==""&&r.Header.Get("X-Scheme")==""&&r.Header.Get("Forwarded")==""{
   if e=t.s.db.PingContext(r.Context());e!=nil{http.Error(w,"database unavailable",503);return}
   writeJSON(w,map[string]string{"status":"ok","service":"sogoupromise"});return
  }
 }
 // The public HTTPS origin is supplied only by a trusted local reverse proxy.
 // No forwarded-host header is trusted. Installation requires exact Origin.
 var origin string
 if fnosStorageEnabled(){
  var e error;origin,e=fnosRequestOrigin(r);if e!=nil{http.Error(w,e.Error(),400);return}
  r=fnosContext(r,origin)
  if strings.HasPrefix(origin,"http://"){w.Header().Del("Strict-Transport-Security")}
 }else{
  if !trustedHTTPSProxy(r){http.Error(w,"HTTPS reverse proxy required",400);return}
  origin="https://"+r.Host
 }
 if (!fnosStorageEnabled()&&!validOrigin(origin))||r.Host!=strings.ToLower(r.Host)||strings.ContainsAny(r.Host,"/\\@?#%"){http.Error(w,"invalid host",400);return}
 if t.expectedOrigin!=""&&origin!=t.expectedOrigin{http.Error(w,"host rejected",400);return}
 // Config mutations and setup use their own exclusive gate. Other requests
 // and workers hold a shared lease so a live client is never replaced mid-use.
 if r.URL.Path=="/v1/setup/admin"{t.createAdmin(w,r,origin);return}
 if r.URL.Path=="/v1/admin/settings/providers"&&r.Method=="POST"{t.providerChange(w,r,origin);return}
 // The signed Tencent audio route snapshots its reader under the store
 // mutex and can stream without holding the configuration gate.
 if r.URL.Path=="/v1/asr/audio"{
  t.gate.RLock();allowed:=t.handler!=nil&&strings.HasPrefix(origin,"https://")&&(t.handler.api.nas||t.handler.api.origin==origin);t.gate.RUnlock()
  if !allowed{http.Error(w,"host rejected",400);return};t.serveASRAudio(w,r);return
 }
 t.gate.RLock();defer t.gate.RUnlock()
 if t.handler==nil{
  switch r.URL.Path{
  case "/":if r.Method=="GET"{http.Redirect(w,r,"/setup",http.StatusSeeOther);return}
  case "/setup","/setup.js","/setup.css","/providers.js","/providers.css","/logo.webp","/icon-192.png":
   if r.Method=="GET"||r.Method=="HEAD"{serveSetupAsset(w,r);return}
  case "/v1/setup/status":
   if r.Method=="GET"{
    t.s.mu.Lock();v,e:=t.s.storageSnapshot();t.s.mu.Unlock()
    if e!=nil{http.Error(w,"storage check failed",503);return}
    writeJSON(w,map[string]any{"origin":origin,"ready":v.DBFree>v.Reserve&&v.dbInodesOK,"database":"SQLite WAL","free_bytes":v.DBFree,"reserve_bytes":v.Reserve,"database_inodes_ok":v.dbInodesOK,"fnos":fnosStorageEnabled()});return
   }
  }
  http.Error(w,"installation required",503);return
 }
 if !t.handler.api.nas&&origin!=t.handler.api.origin{http.Error(w,"host rejected",400);return}
 switch r.URL.Path{
 case "/v1/device/live-asr":if strings.HasPrefix(origin,"http://"){http.Error(w,"HTTPS required",403);return};t.liveASR(w,r);return
 case "/setup","/setup.js","/setup.css","/providers.js","/providers.css","/logo.webp","/icon-192.png":
  if r.Method=="GET"||r.Method=="HEAD"{serveSetupAsset(w,r);return}
 case "/v1/setup/status":
  http.Error(w,"installation already completed",409);return
 case "/v1/admin/settings/providers":
  if r.Method=="GET"{t.providerStatus(w,r);return}
 case "/v1/admin/settings/fnos-folders":
  if r.Method=="GET"{t.fnosFolderList(w,r);return}
 }
 if t.s.phaseB==nil&&(strings.HasPrefix(r.URL.Path,"/v1/uploads/")||r.URL.Path=="/v3/sync/record"||strings.HasPrefix(r.URL.Path,"/v3/android/")||r.URL.Path=="/v2/pair/start"||r.URL.Path=="/v2/admin/pair/approve"||r.URL.Path=="/v1/devices/enroll"){
  http.Error(w,"configure verified private storage first",503);return
 }
 t.handler.ServeHTTP(w,r)
}
func serveSetupAsset(w http.ResponseWriter,r *http.Request){
 name:=strings.TrimPrefix(r.URL.Path,"/")
 if name=="setup"{name="setup.html"}
 types:=map[string]string{"setup.html":"text/html; charset=utf-8","setup.js":"text/javascript; charset=utf-8","setup.css":"text/css; charset=utf-8","providers.js":"text/javascript; charset=utf-8","providers.css":"text/css; charset=utf-8","logo.webp":"image/webp","icon-192.png":"image/png"}
 typ,ok:=types[name];if !ok{http.NotFound(w,r);return}
 data,e:=productionShell.ReadFile("pwa_app/"+name);if e!=nil{http.NotFound(w,r);return}
 w.Header().Set("Content-Type",typ);if r.Method!="HEAD"{_,_=w.Write(data)}
}
func(t *webRuntime) createAdmin(w http.ResponseWriter,r *http.Request,origin string){
 if r.Method!="POST"||r.Header.Get("Origin")!=origin{http.Error(w,"origin or method rejected",403);return}
 // Both direct LAN and trusted HTTPS origins are allowed. ServeHTTP has
 // already verified the transport and Host; initialization remains one-time.
 if !t.gate.TryLock(){http.Error(w,"installation busy; retry",409);return};defer t.gate.Unlock()
 if t.handler!=nil{http.Error(w,"installation already completed",409);return}
 var req loginRequest
 if readJSON(w,r,&req)!=nil||!validPassword(req.Password)||strings.ContainsAny(req.Password,"\r\n\x00")||strings.TrimSpace(req.Username)!=req.Username||len(req.Username)==0||len(req.Username)>64||strings.ContainsAny(req.Username,"\r\n\x00"){
  http.Error(w,"invalid administrator name or password (12–128 bytes, upper/lowercase, digit and symbol)",400);return
 }

 h,e:=newWebProduction(t.s,origin);if e!=nil{http.Error(w,"invalid origin",400);return}
 salt,e:=randomHex(16);if e!=nil{http.Error(w,"initialization failed",500);return}
 hash,e:=passwordHash(req.Password,salt);if e!=nil{http.Error(w,"initialization failed",500);return}
 s:=t.s;s.mu.Lock();defer s.mu.Unlock()
 if e=s.dbWriteBudget();e!=nil{
  if isDiskPressure(e){http.Error(w,"数据库存储空间不足：请检查应用所在存储空间的剩余容量及文件系统状态（保留至少 512 MiB，或部署配置指定的容量）",507)}else{http.Error(w,"无法读取数据库存储状态，请检查应用目录权限及磁盘状态",503)};return
 }
 tx,e:=s.db.Begin();if e!=nil{http.Error(w,"initialization failed",500);return};defer tx.Rollback()
 if _,e=tx.Exec("INSERT INTO admin(id,username,salt,password_hash) VALUES(1,?,?,?)",req.Username,salt,hash);e!=nil{http.Error(w,"administrator already exists or initialization failed",409);return}
 if _,e=tx.Exec("INSERT INTO web_install(id,origin) VALUES(1,?)",origin);e!=nil{http.Error(w,"initialization failed",500);return}
 if e=tx.Commit();e!=nil{http.Error(w,"initialization failed",500);return}
 t.handler=h
 writeJSON(w,map[string]bool{"installed":true})
}
func(t *webRuntime) workers(ctx context.Context){
 var wg sync.WaitGroup
 for _,worker:=range []int{0,1,2,3}{
  wg.Add(1);go func(worker int){defer wg.Done()
   for ctx.Err()==nil{
    if worker==0{t.storageWork.Lock()}
    t.gate.RLock();b:=t.s.phaseB
    var ok bool;var e error
    if worker==0{t.gate.RUnlock();if b!=nil{ok,e=b.storageStep(ctx)};t.storageWork.Unlock()}else if worker==1{t.gate.RUnlock();if b!=nil{ok,e=b.aiStep(ctx)}}else{
    if b!=nil{switch worker{case 2:if d,yes:=b.remote.(*dualStore);yes{e=d.health(ctx)};case 3:if d,yes:=b.remote.(*dualStore);yes{ok,e=d.replicate(ctx)}}}
    t.gate.RUnlock()}
    if ok&&e==nil{continue}
    select{case <-ctx.Done():return;case <-time.After(2*time.Second):}
   }
  }(worker)
 }
 wg.Wait()
}
func runWebInstall(dir,origin,listen string,out io.Writer)error{
 if os.Geteuid()==0{return errors.New("run web installation as a dedicated non-root account")}
 syscall.Umask(0077)
 if dir==""{
  exe,e:=os.Executable();if e!=nil{return e}
  exe,e=filepath.EvalSymlinks(exe);if e!=nil{return e}
  dir=filepath.Join(filepath.Dir(exe),".sogoupromise-data")
 }
 host,_,e:=net.SplitHostPort(listen)
 if e!=nil||net.ParseIP(host)==nil{return errors.New("explicit IP listener required")}
 if !fnosStorageEnabled()&&!net.ParseIP(host).IsLoopback(){return errors.New("web installation listener must be loopback")}
 if fnosStorageEnabled()&&host!="0.0.0.0"&&!net.ParseIP(host).IsPrivate(){return errors.New("NAS listener must be private IP or 0.0.0.0")}
 s,e:=openWebStore(dir);if e!=nil{return e};defer s.close()
 if e=s.assertWAL();e!=nil{return e}
 s.storage,e=storagePolicyFromEnv();if e!=nil{return e}
 t,e:=newWebRuntime(s,origin);if e!=nil{return e}
 if e=s.cleanStageBWork();e!=nil{return e}
 if e=s.finishCloudDeletes();e!=nil{return e}
 if _,e=s.storageSnapshot();e!=nil{return e}
 ln,e:=net.Listen("tcp",listen);if e!=nil{return e};defer ln.Close()
 srv:=&http.Server{Handler:t,ReadHeaderTimeout:5*time.Second,ReadTimeout:30*time.Second,IdleTimeout:30*time.Second,MaxHeaderBytes:8192}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 workerCtx,cancel:=context.WithCancel(ctx);doneWorkers:=make(chan struct{})
 go func(){defer close(doneWorkers);t.workers(workerCtx)}()
 defer func(){cancel();<-doneWorkers}()
 done:=make(chan error,1);go func(){done<-srv.Serve(ln)}()
 fmt.Fprintf(out,"SOGOU_PROMISE_READY loopback=%s; web installation; configure HTTPS reverse proxy\n",listen)
 select{
 case e=<-done:if !errors.Is(e,http.ErrServerClosed){return e};return nil
 case <-ctx.Done():
  shutdown,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
  if e=srv.Shutdown(shutdown);e!=nil{_=srv.Close();return e};return nil
 }
}


