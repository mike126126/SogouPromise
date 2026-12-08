// E1 preview clock source. Read-only HTTP on loopback; never sets the clock itself.
package main

import (
 "bytes"
 "context"
 "crypto/rand"
 "encoding/binary"
 "encoding/json"
 "errors"
 "fmt"
 "net"
 "net/http"
 "os"
 "strconv"
 "sync/atomic"
 "time"
)

const ntpEpoch = 2208988800
var earliest = time.Date(2025,1,1,0,0,0,0,time.UTC)
var latest = time.Date(2038,1,1,0,0,0,0,time.UTC)
var sources = []string{"ntp.aliyun.com:123","ntp.tencent.com:123"}
var busy atomic.Bool

// Validate response, including echoed transmit stamp, leap, version, mode and stratum.
// Do not derive the year from the broken local wall clock. NTP era 0 covers our range.
func decodeReply(p, sent []byte) (time.Time,error) {
 if len(p)<48 || len(sent)!=8 || p[0]>>6==3 || (p[0]>>3&7)<3 || (p[0]>>3&7)>4 || p[0]&7!=4 || p[1]<1 || p[1]>15 || !bytes.Equal(p[24:32],sent) {
  return time.Time{},errors.New("invalid NTP response")
 }
 stamp := func(b []byte) time.Time {
  sec:=int64(binary.BigEndian.Uint32(b[:4]))-ntpEpoch
  ns:=int64(uint64(binary.BigEndian.Uint32(b[4:]))*1000000000>>32)
  return time.Unix(sec,ns).UTC()
 }
 rx,tx:=stamp(p[32:40]),stamp(p[40:48])
 if tx.Before(earliest)||!tx.Before(latest)||rx.Before(earliest)||tx.Before(rx)||tx.Sub(rx)>2*time.Second {
  return time.Time{},errors.New("invalid NTP time")
 }
 return tx,nil
}

func query(ctx context.Context, server string)(time.Time,error){
 d:=net.Dialer{Timeout:2500*time.Millisecond}
 c,e:=d.DialContext(ctx,"udp4",server);if e!=nil{return time.Time{},e};defer c.Close()
 if deadline,ok:=ctx.Deadline();ok{c.SetDeadline(deadline)}
 request:=make([]byte,48);request[0]=0x23
 binary.BigEndian.PutUint32(request[40:44],uint32(time.Now().Unix()+ntpEpoch))
 if _,e=rand.Read(request[44:48]);e!=nil{return time.Time{},e}
 start:=time.Now()
 if _,e=c.Write(request);e!=nil{return time.Time{},e}
 reply:=make([]byte,512);n,e:=c.Read(reply);if e!=nil{return time.Time{},e}
 t,e:=decodeReply(reply[:n],request[40:48]);if e!=nil{return time.Time{},e}
 rtt:=time.Since(start)
 if rtt>2*time.Second{return time.Time{},errors.New("excessive RTT")}
 return t.Add(rtt/2),nil
}

type sample struct { value time.Time; at time.Time; err error }
func consensus(a,b sample,now time.Time)(time.Time,error){
 if a.err!=nil||b.err!=nil{return time.Time{},errors.New("two NTP sources required")}
 x,y:=a.value.Add(now.Sub(a.at)),b.value.Add(now.Sub(b.at))
 diff:=x.Sub(y)
 if diff>3*time.Second||diff < -3*time.Second{return time.Time{},errors.New("NTP sources disagree")}
 return y.Add(diff/2),nil
}

func clock(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("Content-Type","application/json")
 if r.Method!="GET"||r.URL.Path!="/time"{http.NotFound(w,r);return}
 if !busy.CompareAndSwap(false,true){http.Error(w,"busy",http.StatusTooManyRequests);return};defer busy.Store(false)
 ctx,cancel:=context.WithTimeout(r.Context(),3500*time.Millisecond);defer cancel()
 results:=make(chan sample,2)
 for _,s:=range sources{go func(server string){v,e:=query(ctx,server);results<-sample{v,time.Now(),e}}(s)}
 a,b:=<-results,<-results
 v,e:=consensus(a,b,time.Now())
 if e!=nil{http.Error(w,"clock unavailable",http.StatusServiceUnavailable);return}
 json.NewEncoder(w).Encode(map[string]int64{"unix_ms":v.UnixMilli()})
}

func main(){
 if len(os.Args)!=2{os.Exit(2)}
 parent,e:=strconv.Atoi(os.Args[1]);if e!=nil||parent<2||os.Getppid()!=parent{os.Exit(2)}
 go func(){for range time.Tick(time.Second){if os.Getppid()!=parent{os.Exit(0)}}}()
 srv:=http.Server{Addr:"127.0.0.1:18861",Handler:http.HandlerFunc(clock),ReadHeaderTimeout:2*time.Second,ReadTimeout:4*time.Second,WriteTimeout:6*time.Second,IdleTimeout:5*time.Second,MaxHeaderBytes:4096}
 if err:=srv.ListenAndServe();err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}
}
