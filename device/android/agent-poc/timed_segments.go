package main

import("encoding/json";"errors";"math";"os";"path/filepath";"strings")

// Preserve confirmed ASR interval starts; never derive timing from text length.
func readSpoolSegments(root string,v spoolOffer)([]syncSegment,error){
 if v.SegmentsSize==0{return nil,nil}
 if !v.validSegments()||!v.segmentsVerified(root){return nil,errors.New("segment integrity failed")}
 raw,e:=os.ReadFile(filepath.Join(root,"segments.json"));if e!=nil{return nil,e}
 var parts []syncSegment
 if e=json.Unmarshal(raw,&parts);e!=nil||len(parts)==0||len(parts)>10000{return nil,errors.New("invalid segment list")}
 var texts []string;previous:=-1.0
 for _,p:=range parts{
  if p.Start==nil||math.IsNaN(*p.Start)||math.IsInf(*p.Start,0)||*p.Start<0||*p.Start<previous||*p.Start>31536000||p.Speaker!=""||strings.TrimSpace(p.Text)==""||len(p.Text)>32000{return nil,errors.New("invalid segment interval")}
  previous=*p.Start;texts=append(texts,p.Text)
 }
 if !verifySpoolFile(filepath.Join(root,"transcript.txt"),v.TextSize,v.TextSHA){return nil,errors.New("transcript integrity failed")}
 text,e:=os.ReadFile(filepath.Join(root,"transcript.txt"))
 if e!=nil||strings.Join(texts,"\n")!=string(text){return nil,errors.New("segment text differs from transcript")}
 return parts,nil
}
