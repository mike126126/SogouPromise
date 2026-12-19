package main
import("flag";"fmt";"os")
func main(){
 if len(os.Args)==2&&os.Args[1]=="--schema-version"{fmt.Println(databaseSchemaVersion);return}
 if len(os.Args)==2&&os.Args[1]=="--version"{fmt.Println("SogouPromise Server 0.15.7 (original filename storage candidate)");return}
 admission:=flag.String("real-sample-admission","","explicit single-pair admission file; otherwise synthetic-only")
 realVerify:=flag.String("real-sample-verify","","verify admitted sample in existing fixed SQLite")
 syncPermitPath:=flag.String("sync-preview-permit","","private two-sample admission ledger")
 syncVerify:=flag.String("sync-preview-verify","","inspect existing fixed data")
 syncPhase:=flag.String("sync-preview-phase","","checkpoint or done")
 liveDevice:=flag.String("live-sync-device","","explicit single bound E1 for live sync")
 liveReport:=flag.String("live-report","","verify persistent recordings in existing fixed store")
 fixed:=flag.String("fixed-preview-server","","persistent private Wi-Fi development PWA")
 dir:=flag.String("pair-fixture-server","","start temporary private pairing receiver")
 pwa:=flag.Bool("pwa",false,"serve temporary PWA pairing interface")
 mac:=flag.String("mac-ip","","Mac private Wi-Fi address")
 e1:=flag.String("e1-ip","","E1 private Wi-Fi address")
 relay:=flag.String("pair-relay","","simulate PWA encrypted local relay")
 descriptor:=flag.String("descriptor","","scanned descriptor file")
 revoke:=flag.String("pair-revoke","","revoke fixture device")
 verify:=flag.String("pair-inspect","","reopen fixture SQLite")
 providerCheck:=flag.Bool("provider-check",false,"explicit operator-only real DogeCloud preflight")
 probeAudio:=flag.String("probe-audio","","non-private short MP3 fixture for explicit AI probe")
 allowAIProbe:=flag.Bool("allow-ai-probe",false,"authorize one ASR and two chat calls, possible charges")
 webInstall:=flag.Bool("web-install",false,"start browser installation and self-hosted service behind HTTPS proxy")
 prod:=flag.Bool("serve",false,"start self-hosted service")
 dataDir:=flag.String("data-dir","","private service data directory")
 origin:=flag.String("origin","","canonical HTTPS origin")
 listen:=flag.String("listen","127.0.0.1:8080","service listener")
 cert:=flag.String("tls-cert","","TLS certificate chain")
 key:=flag.String("tls-key","","TLS private key")
 proxy:=flag.Bool("behind-proxy",false,"HTTP on loopback only, trusted HTTPS reverse proxy")
 initAdmin:=flag.String("init-admin","","initialize administrator; password from stdin")
 resetAdmin:=flag.String("reset-password","","reset administrator; password from stdin, server stopped")
 flag.Parse()
 var err error
 if len(os.Args)==1||*webInstall{
  if *prod||*providerCheck||*initAdmin!=""||*resetAdmin!=""||*cert!=""||*key!=""{fmt.Fprintln(os.Stderr,"web installation mode conflicts with explicit administration or TLS flags");os.Exit(1)}
  portSet:=false;flag.Visit(func(f *flag.Flag){if f.Name=="listen"{portSet=true}});if !portSet{*listen="127.0.0.1:18080"}
  if err=runWebInstall(*dataDir,*origin,*listen,os.Stdout);err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)};return
 }
 switch{
 case *providerCheck:
  if *prod||*initAdmin!=""||*resetAdmin!=""{err=fmt.Errorf("provider-check must run separately")}else{err=providerPreflight(*probeAudio,*allowAIProbe,os.Stdout)}
 case *probeAudio!=""||*allowAIProbe:err=fmt.Errorf("probe options require --provider-check")
 case *initAdmin!=""&&*resetAdmin!="":err=fmt.Errorf("choose initialization or reset, not both")
 case *initAdmin!="":err=adminFromStdin(*dataDir,*initAdmin,false,os.Stdin)
 case *resetAdmin!="":err=adminFromStdin(*dataDir,*resetAdmin,true,os.Stdin)
 case *prod:err=runProduction(*dataDir,*origin,*listen,*cert,*key,*proxy,os.Stdout)
 case *liveReport!="":err=verifyLive(*liveReport,*liveDevice,os.Stdout)
 case *syncVerify!="":err=verifySync(*syncVerify,*syncPermitPath,*syncPhase,os.Stdout)
 case *realVerify!="":err=verifyReal(*realVerify,*admission,os.Stdout)
 case *fixed!="":err=runFixedPreview(*fixed,*mac,*e1,os.Stdout,*admission,*syncPermitPath,*liveDevice)
 case *dir!="":err=runPairServer(*dir,*mac,*e1,os.Stdout,*pwa)
 case *relay!="":err=relayPair(*relay,*descriptor,os.Stdout)
 case *revoke!="":err=revokeFixture(*revoke,os.Stdout)
 case *verify!="":err=inspectFixture(*verify,os.Stdout)
 default:err=fmt.Errorf("choose --serve, --init-admin, --reset-password or a preview command")
 }
 if err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}
}

