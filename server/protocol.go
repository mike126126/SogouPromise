package main
import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "strconv"
)
const chunkSize = 1024 * 1024
const protocolVersion = 1

// The future authenticated service must bind every operation to the device token,
// enforce the expected digest/size/format, and return only committed offsets.
// No filenames, raw OEM paths, or titles are sent by this protocol.
type uploadIdentity struct {
 Protocol int `json:"protocol"`
 Device string `json:"device_id"`
 Record string `json:"record_id"`
 Format string `json:"format"`
 Bytes int64 `json:"size"`
 SHA string `json:"sha256"`
}
type uploadReply struct {
 uploadIdentity
 Offset int64 `json:"offset"`
 Verified bool `json:"verified"`
 Receipt string `json:"receipt,omitempty"`
}
type uploadChunk struct {
 uploadIdentity
 Offset int64 `json:"offset"`
 ChunkSHA string `json:"chunk_sha256"`
 // Raw binary request body: no base64 expansion.
 Data []byte `json:"-"`
}
func decodeUploadRequest(w http.ResponseWriter,r *http.Request,action string)(uploadChunk,error){
 var c uploadChunk;var e error
 id:=&c.uploadIdentity
 if action=="chunk"{
  if r.Header.Get("Content-Type")!="application/octet-stream"{return c,errors.New("bad content type")}
  id.Protocol,e=strconv.Atoi(r.Header.Get("X-E1-Protocol"));if e!=nil{return c,e}
  id.Device=r.Header.Get("X-E1-Device");id.Record=r.Header.Get("X-E1-Record");id.Format=r.Header.Get("X-E1-Format");id.SHA=r.Header.Get("X-E1-SHA256")
  id.Bytes,e=strconv.ParseInt(r.Header.Get("X-E1-Size"),10,64);if e!=nil{return c,e}
  c.Offset,e=strconv.ParseInt(r.Header.Get("X-E1-Offset"),10,64);if e!=nil{return c,e}
  c.ChunkSHA=r.Header.Get("X-E1-Chunk-SHA256")
  c.Data,e=io.ReadAll(http.MaxBytesReader(w,r.Body,chunkSize));return c,e
 }
 if action!="status"&&action!="commit"{return c,errors.New("unknown request")}
 if r.Header.Get("Content-Type")!="application/json"{return c,errors.New("bad content type")}
 dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16384));dec.DisallowUnknownFields()
 if e=dec.Decode(id);e!=nil{return c,e}
 var extra any;if dec.Decode(&extra)!=io.EOF{return c,errors.New("extra request data")}
 return c,nil
}

func hashHex(b []byte)string{v:=sha256.Sum256(b);return hex.EncodeToString(v[:])}
func validHex(v string,n int)bool{
 if len(v)!=n*2{return false};b,e:=hex.DecodeString(v);return e==nil&&hex.EncodeToString(b)==v
}
func validUpload(id uploadIdentity)bool{
 return validUploadLimit(id,64*1024*1024)
}
func validUploadLimit(id uploadIdentity,limit int64)bool{
 return id.Protocol==1&&validHex(id.Device,16)&&validHex(id.Record,32)&&validHex(id.SHA,32)&&(id.Format=="mp3"||id.Format=="wav")&&id.Bytes>0&&id.Bytes<=limit
}
