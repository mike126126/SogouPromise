package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFNOSResetMarkerOnly(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root,"recordings")
	if e:=os.Mkdir(folder,0700);e!=nil{t.Fatal(e)}
	t.Setenv("SOGOU_FNOS","1")
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS",root)
	data:=t.TempDir();if e:=os.Chmod(data,0700);e!=nil{t.Fatal(e)}
	s,e:=openStore(data);if e!=nil{t.Fatal(e)};defer s.close()
	if _,e=webKey(s,true);e!=nil{t.Fatal(e)}
	expected,e:=fnosLocalIdentity(s,folder);if e!=nil{t.Fatal(e)}
	old:=strings.Repeat("a",64)
	d:=&localAudioStore{dataDir:folder,id:old,fnos:true}
	if e=d.probe(t.Context(),true,true);e!=nil{t.Fatal(e)}
	next:=&localAudioStore{dataDir:folder,id:expected,fnos:true}
	if e=next.probe(t.Context(),true,false);!errors.Is(e,errFNOSStaleMarker){t.Fatal("missing reset hint",e)}
	c:=webProviderConfig{StorageMode:"cloud"}
	audio:=filepath.Join(folder,localAudioDir)
	marker:=filepath.Join(audio,localAudioMarker)
	check:=func(){t.Helper();raw,e:=os.ReadFile(marker);if e!=nil||string(raw)!=old{t.Fatal("original marker changed",e)}}
	if e=os.WriteFile(filepath.Join(audio,"record.mp3"),[]byte("recording"),0600);e!=nil{t.Fatal(e)}
	if e=fnosResetLocal(s,c,folder);e==nil{t.Fatal("audio directory reset")};check()
	if e=os.Remove(filepath.Join(audio,"record.mp3"));e!=nil{t.Fatal(e)}
	if e=fnosResetLocal(s,webProviderConfig{StorageMode:"local",LocalFolder:folder,LocalID:old},folder);e==nil{t.Fatal("configured directory reset")};check()
	if _,e=s.db.Exec("INSERT INTO stageb_config(id,target) VALUES(1,?)","local/"+old);e!=nil{t.Fatal(e)}
	if e=fnosResetLocal(s,c,folder);e==nil{t.Fatal("referenced directory reset")};check()
	if _,e=s.db.Exec("DELETE FROM stageb_config WHERE id=1");e!=nil{t.Fatal(e)}
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS",t.TempDir())
	if e=fnosResetLocal(s,c,folder);e==nil{t.Fatal("unauthorized reset")};check()
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS",root)
	if e=fnosResetLocal(s,c,folder);e!=nil{t.Fatal(e)}
	backups,e:=filepath.Glob(filepath.Join(folder,".sogoupromise-storage-backup-*",localAudioDir,localAudioMarker));if e!=nil||len(backups)!=1{t.Fatal("missing preserved backup",backups,e)}
	raw,e:=os.ReadFile(backups[0]);if e!=nil||string(raw)!=old{t.Fatal("backup changed",e)}
	if _,e=os.Stat(audio);!os.IsNotExist(e){t.Fatal("reset silently initialized destination")}
	if e=next.probe(t.Context(),true,true);e!=nil{t.Fatal("new storage save",e)}
	if e=next.probe(t.Context(),false,false);e!=nil{t.Fatal("new storage validation",e)}
	if e=fnosResetLocal(s,c,folder);e==nil{t.Fatal("current identity reset")}
}
