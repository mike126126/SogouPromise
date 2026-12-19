package main

import("bytes";"context";"encoding/json";"errors";"fmt";"io";"net/http";"net/url")

type nativeLibraryStatus struct{
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Revision int64 `json:"revision"`
 State string `json:"cloud_state"`
 Local string `json:"local_state"`
 Deleted int64 `json:"cloud_deleted_at"`
 Pending bool `json:"cleanup_pending"`
}
func(t *syncTransport) recordLibrary(ctx context.Context,in contentRequest)(json.RawMessage,error){
 if !in.valid()||(in.Op!="library_status"&&in.Op!="delete_cloud"&&in.Op!="report_absent"){return nil,errors.New("invalid library request")}
 q:=url.Values{"device_id":{t.binding.Device},"record_id":{in.Record}}
 read:=func()(nativeLibraryStatus,error){
  var out nativeLibraryStatus
  req,e:=http.NewRequestWithContext(ctx,"GET",t.binding.Origin+"/v3/device/library/record?"+q.Encode(),nil);if e!=nil{return out,e}
  req.Header.Set("Authorization","Bearer "+t.binding.Token)
  res,e:=t.client.Do(req);if e!=nil{return out,e};defer res.Body.Close()
  if res.StatusCode!=200{return out,fmt.Errorf("library HTTP %d",res.StatusCode)}
  raw,e:=io.ReadAll(io.LimitReader(res.Body,65537))
  if e!=nil||len(raw)>65536||json.Unmarshal(raw,&out)!=nil||out.Device!=t.binding.Device||out.Record!=in.Record||out.Revision<1||out.Deleted<0{return nativeLibraryStatus{},errors.New("invalid library identity")}
  switch out.State{case "complete","mp3_ready","uploading","deleted":default:return nativeLibraryStatus{},errors.New("invalid cloud state")}
  if (out.State=="deleted")!=(out.Deleted>0){return nativeLibraryStatus{},errors.New("inconsistent cloud state")}
  return out,nil
 }
 v,e:=read();if e!=nil{return nil,e}
 if in.Op=="report_absent"&&v.Local!="absent"{
  raw,e:=json.Marshal(map[string]any{"device_id":t.binding.Device,"record_id":in.Record,"expected_revision":v.Revision,"local_state":"absent","explicit_delete":false});if e!=nil{return nil,e}
  req,e:=http.NewRequestWithContext(ctx,"POST",t.binding.Origin+"/v3/device/library/report",bytes.NewReader(raw));if e!=nil{return nil,e}
  req.Header.Set("Authorization","Bearer "+t.binding.Token);req.Header.Set("Content-Type","application/json")
  res,e:=t.client.Do(req);if e!=nil{return nil,e};_ =res.Body.Close()
  if res.StatusCode!=200{return nil,fmt.Errorf("local state report HTTP %d",res.StatusCode)}
  v,e=read();if e!=nil{return nil,e};if v.Local!="absent"{return nil,errors.New("local absence not confirmed")}
 }
 if in.Op=="delete_cloud"&&(v.Deleted==0||v.Pending){
  if v.Deleted==0{
   id,e:=randomHex(16);if e!=nil{return nil,e}
   raw,e:=json.Marshal(map[string]any{"device_id":t.binding.Device,"record_id":in.Record,"request_id":id,"expected_revision":v.Revision,"action":"delete_cloud"});if e!=nil{return nil,e}
   req,e:=http.NewRequestWithContext(ctx,"POST",t.binding.Origin+"/v3/device/library/action",bytes.NewReader(raw));if e!=nil{return nil,e}
   req.Header.Set("Authorization","Bearer "+t.binding.Token);req.Header.Set("Content-Type","application/json")
   res,e:=t.client.Do(req);if e!=nil{return nil,e}
   _=res.Body.Close()
   if res.StatusCode!=200{return nil,fmt.Errorf("library delete HTTP %d",res.StatusCode)}
  }
  // Never report physical deletion before the server confirms cleanup.
  v,e=read();if e!=nil{return nil,e}
  if v.Deleted==0{return nil,errors.New("cloud deletion not confirmed")}
 }
 return json.Marshal(v)
}
