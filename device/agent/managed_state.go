package main

import (
 "errors"
 "os"
 "path/filepath"
)

// Preview state lives only in its own private userdata directory. One atomic
// state commit covers the configured origin, device identity, credentials and
// any in-progress enrollment. The queue is separate and is not erased by a
// configuration change or unbind.
type managedDisk struct {
 Version int `json:"version"`
 Device string `json:"device_id"`
 Origin string `json:"server_origin"`
 Generation string `json:"generation"`
 Token string `json:"device_token,omitempty"`
 AutoClock *bool `json:"auto_clock,omitempty"`
 Pending *pendingPair `json:"pending,omitempty"`
}
func managedPath(dir string)string{return filepath.Join(dir,"managed.json")}
func validateManaged(s managedDisk)error{
 if s.Version!=1||!validHex(s.Device,16)||!validHex(s.Generation,16){return errors.New("invalid managed state")}
 if s.Origin!=""{o,e:=canonicalServerOrigin(s.Origin);if e!=nil||o!=s.Origin{return errors.New("invalid saved server origin")}}
 if s.Token!=""&&(!validHex(s.Token,32)||s.Origin==""||s.Pending!=nil){return errors.New("invalid saved binding")}
 if p:=s.Pending;p!=nil{
  if s.Origin==""||!validHex(p.Token,32)||p.Payload.Device!=s.Device||p.Payload.Origin!=s.Origin||!validHex(p.Payload.Grant,32)||!validHex(p.Payload.Nonce,16)||p.Payload.Expires<=0{return errors.New("invalid pending enrollment")}
 }
 return nil
}
func readManaged(dir string)(managedDisk,error){
 var s managedDisk
 if e:=privateDir(dir);e!=nil{return s,e}
 if e:=readPrivate(managedPath(dir),&s);e!=nil{return s,e}
 return s,validateManaged(s)
}
func saveManaged(dir string,s managedDisk)error{
 if e:=validateManaged(s);e!=nil{return e}
 return atomicJSON(managedPath(dir),s)
}
func initManaged(dir,origin string)(managedDisk,error){
 var s managedDisk
 if e:=privateDir(dir);e!=nil{return s,e}
 if _,e:=os.Lstat(managedPath(dir));e==nil{return readManaged(dir)}else if !errors.Is(e,os.ErrNotExist){return s,e}
 if origin!=""{o,e:=canonicalServerOrigin(origin);if e!=nil{return s,e};origin=o}
 id,e:=randomHex(16);if e!=nil{return s,e}
 gen,e:=randomHex(16);if e!=nil{return s,e}
 s=managedDisk{Version:1,Device:id,Origin:origin,Generation:gen}
 if e=saveManaged(dir,s);e!=nil{return managedDisk{},e}
 return s,nil
}
func changeManagedOrigin(s managedDisk,raw string)(managedDisk,error){
 o,e:=canonicalServerOrigin(raw);if e!=nil{return s,e}
 if o==s.Origin{return s,nil}
 gen,e:=randomHex(16);if e!=nil{return s,e}
 s.Origin=o;s.Generation=gen;s.Token="";s.Pending=nil
 return s,nil
}
func forgetManaged(s managedDisk)(managedDisk,error){
 gen,e:=randomHex(16);if e!=nil{return s,e}
 s.Generation=gen;s.Token="";s.Pending=nil
 return s,nil
}
// No scan or upload in stage 1. Keep an isolated empty planner state with
// the same stable device identity ready for the later real-audio integration.
func ensureManagedQueue(dir,device string)error{
 q:=filepath.Join(dir,"queue");if e:=os.Mkdir(q,0700);e!=nil&&!errors.Is(e,os.ErrExist){return e}
 if e:=privateDir(q);e!=nil{return e}
 p:=filepath.Join(q,"queue.json")
 if info,e:=os.Lstat(p);e==nil{
  if !info.Mode().IsRegular()||info.Mode().Perm()&0077!=0{return errors.New("unsafe queue file")}
  st,e:=loadState(q);if e!=nil||st.DeviceID!=device{return errors.New("queue identity mismatch")};return nil
 }else if !errors.Is(e,os.ErrNotExist){return e}
 return atomicJSON(p,&state{Schema:schema,DeviceID:device,Records:map[string]*record{}})
}
