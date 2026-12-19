package main
import("strings";"testing")
func TestCompanionPlanAndOriginalValidation(t *testing.T){
 id:=strings.Repeat("a",64)
 for _,p:=range []companionPlan{{id,"wav","mp3",false},{id,"mp3","wav",true},{id,"mp3","",false}}{if !p.valid(id){t.Fatal(p)}}
 if (companionPlan{id,"wav","wav",false}).valid(id){t.Fatal("same format accepted")}
 r:=companionRequest{Record:id,Binding:id,Format:"mp3",Name:"20261219_215236_interview_denoise.mp3",Size:100,SHA:id}
 if !r.valid(){t.Fatal("original refused")}
 r.Name="../bad.mp3";if r.valid(){t.Fatal("unsafe basename accepted")}
}

func TestCompanionListValidation(t *testing.T){
 if !(companionRequest{List:true}).valid(){t.Fatal("list refused")}
 if (companionRequest{List:true,Record:strings.Repeat("a",64)}).valid(){t.Fatal("mixed list request")}
 if (companionRequest{List:true,Format:"wav",Size:100}).valid(){t.Fatal("list carrying media")}
}
