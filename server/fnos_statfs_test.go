package main

import (
 "errors"
 "path/filepath"
 "syscall"
 "testing"
)

func TestFNOSStatfsDynamicInodes(t *testing.T) {
 for _, tc := range []struct{name string; fsType int64; files,freeInodes,blocks uint64; wantOK bool}{
  {"btrfs dynamic",0x9123683e,0,0,1<<20,true},
  {"btrfs finite counter exhausted",0x9123683e,100,0,1<<20,false},
  {"ext4 normal",0xef53,1000,100,1<<20,true},
  {"ext4 exhausted",0xef53,1000,0,1<<20,false},
  {"unknown zero counters",0x1234,0,0,1<<20,false},
  {"btrfs full disk",0x9123683e,0,0,1,false},
 }{
  t.Run(tc.name,func(t *testing.T){
   st:=syscall.Statfs_t{Type:tc.fsType,Bsize:4096,Blocks:1<<21,Bavail:tc.blocks,Files:tc.files,Ffree:tc.freeInodes}
   sp,e:=diskSpaceFromStatfs(st);if e!=nil{t.Fatal(e)}
   s,e:=openWebStore(filepath.Join(t.TempDir(),"data"));if e!=nil{t.Fatal(e)}
   defer s.close()
   s.storage=&storagePolicy{limit:defaultSpoolLimit,reserve:defaultDiskReserve,space:func(string)(diskSpace,error){return sp,nil},work:map[string]int64{}}
   v,e:=s.storageSnapshot();if e!=nil{t.Fatal(e)}
   ready:=v.DBFree>v.Reserve&&v.dbInodesOK
   if ready!=tc.wantOK{t.Fatalf("setup readiness=%t, want %t: %+v",ready,tc.wantOK,v)}
   if e=s.dbWriteBudget();tc.wantOK&&e!=nil||!tc.wantOK&&!errors.Is(e,errStoragePressure){t.Fatalf("write budget: %v, wantOK %t",e,tc.wantOK)}
   if e=s.admitSpool(4096);tc.wantOK&&e!=nil||!tc.wantOK&&!errors.Is(e,errStoragePressure){t.Fatalf("spool: %v, wantOK %t",e,tc.wantOK)}
  })
 }
}
