package main

import (
 "os"
 "path/filepath"
 "testing"
 "strings"
)

func TestFNOSAuthorizedFolders(t *testing.T){
 root:=t.TempDir()
 other:=t.TempDir()
 t.Setenv("SOGOU_FNOS","1")
 t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS",root)
 child:=filepath.Join(root,"recordings")
 if e:=fnosMkdir(root,"recordings");e!=nil{t.Fatal(e)}
 if e:=os.Symlink(other,filepath.Join(root,"escape"));e!=nil{t.Fatal(e)}
 for _,path:=range []string{other,filepath.Join(root,"escape"),root+"/../"+filepath.Base(other),"/",root+"-other"}{
  if r,e:=fnosOpenFolder(path);e==nil{r.Close();t.Fatalf("accepted %s",path)}
 }
 if e:=fnosMkdir(root,"../escape");e==nil{t.Fatal("accepted traversal")}
 list,e:=fnosFolders(root);if e!=nil||len(list)!=1||list[0].Path!=child{t.Fatalf("unexpected listing: %+v %v",list,e)}
 d:=&localAudioStore{dataDir:child,id:strings.Repeat("a",64),fnos:true}
 if e:=d.probe(t.Context(),true,true);e!=nil{t.Fatal(e)}
 if e:=d.probe(t.Context(),false,false);e!=nil{t.Fatal(e)}
 t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS",other)
 if r,e:=d.open();e==nil{r.Close();t.Fatal("revoked directory accepted")}
 t.Setenv("SOGOU_FNOS","")
 if len(fnosRoots())!=0{t.Fatal("ordinary deployment has NAS roots")}
}
