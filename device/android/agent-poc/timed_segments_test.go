package main
import("os";"path/filepath";"testing")
func TestSpoolConfirmedSegments(t *testing.T){
 root:=t.TempDir();text:=[]byte("第一段\n第二段");raw:=[]byte(`[{"start":0,"speaker":"","text":"第一段"},{"start":8.125,"speaker":"","text":"第二段"}]`)
 v:=spoolOffer{Engine:"local",TextSize:int64(len(text)),TextSHA:digest(text),SegmentsSize:int64(len(raw)),SegmentsSHA:digest(raw)}
 for name,data:=range map[string][]byte{"transcript.txt":text,"segments.json":raw}{if e:=os.WriteFile(filepath.Join(root,name),data,0600);e!=nil{t.Fatal(e)}}
 p,e:=readSpoolSegments(root,v);if e!=nil||len(p)!=2||*p[1].Start!=8.125{t.Fatal(p,e)}
 if e=os.WriteFile(filepath.Join(root,"segments.json"),[]byte("bad"),0600);e!=nil{t.Fatal(e)}
 if _,e=readSpoolSegments(root,v);e==nil{t.Fatal("accepted corrupt timing")}
 v.SegmentsSize=0;v.SegmentsSHA="";if p,e=readSpoolSegments(root,v);e!=nil||p!=nil{t.Fatal("legacy manifest changed")}
}
