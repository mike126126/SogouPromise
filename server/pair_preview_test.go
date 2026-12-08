package main

import (
 "bytes"
 "encoding/json"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestPairFixtureRestrictsRealAudio(t *testing.T){
 h:=&restrictedFixture{mac:"192.168.1.10",e1:"192.168.1.11"}
 dev:=strings.Repeat("1",32)
 id:=fixtureID(dev,"mp3")
 if !validUpload(id)||id.Bytes!=int64(chunkSize*2+123)||fixtureID(dev,"wav").Bytes!=int64(chunkSize+97){t.Fatal("invalid fixture identity")}
 bad:=id;bad.SHA=strings.Repeat("0",64)
 raw,_:=json.Marshal(bad)
 r:=httptest.NewRequest("POST","https://192.168.1.10/v1/uploads/status",bytes.NewReader(raw))
 r.RemoteAddr=h.e1+":1234";r.Header.Set("Content-Type","application/json")
 w:=httptest.NewRecorder();h.ServeHTTP(w,r)
 if w.Code!=400{t.Fatalf("nonfixture identity accepted: %d",w.Code)}
 raw,_=json.Marshal(id)
 r=httptest.NewRequest("POST","https://192.168.1.10/v1/uploads/status",bytes.NewReader(raw))
 r.RemoteAddr="192.168.1.12:1234";r.Header.Set("Content-Type","application/json")
 w=httptest.NewRecorder();h.ServeHTTP(w,r)
 if w.Code!=403{t.Fatalf("unexpected peer accepted: %d",w.Code)}
}
