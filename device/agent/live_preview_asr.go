package main

import (
	"bytes"
 "context"
 "fmt"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Read only an unambiguous actively written PCM WAV; no second microphone
// consumer, no writes to OEM audio, and no offline queue of preview audio.
type livePreviewState struct {
 mu sync.Mutex
 busy bool
 epoch uint64
 resultEpoch uint64
 generation,resultGeneration string
 lastPoll time.Time
 message,text string
 capture previewCapture
}
type previewCapture struct {
 path string
 identity os.FileInfo
 offset int64
 last time.Time
}
type wavPCM struct {
	start                int64
	rate, channels, bits int
}

func readPCM(f *os.File, size int64) (wavPCM, error) {
	var v wavPCM
	var h [12]byte
	if _, e := f.ReadAt(h[:], 0); e != nil || string(h[:4]) != "RIFF" || string(h[8:]) != "WAVE" {
		return v, errors.New("waiting for WAV header")
	}
	for p := int64(12); p+8 <= size && p < 65536; {
		var x [8]byte
		if _, e := f.ReadAt(x[:], p); e != nil {
			return v, e
		}
		n := int64(binary.LittleEndian.Uint32(x[4:]))
		p += 8
		switch string(x[:4]) {
		case "fmt ":
			var b [16]byte
			if n < 16 {
				return v, errors.New("invalid WAV format")
			}
			if _, e := f.ReadAt(b[:], p); e != nil {
				return v, e
			}
			if binary.LittleEndian.Uint16(b[:]) != 1 {
				return v, errors.New("non-PCM WAV")
			}
			v.channels = int(binary.LittleEndian.Uint16(b[2:]))
			v.rate = int(binary.LittleEndian.Uint32(b[4:]))
			v.bits = int(binary.LittleEndian.Uint16(b[14:]))
		case "data":
			v.start = p
			if v.channels < 1 || v.channels > 8 || v.rate < 8000 || v.rate > 192000 || (v.bits != 16 && v.bits != 24) {
				return v, errors.New("unsupported PCM encoding")
			}
			return v, nil
		}
		if n > size-p {
			return v, errors.New("incomplete WAV header")
		}
		p += n + n%2
	}
	return v, errors.New("waiting for PCM data")
}
func pcmPreview(raw []byte, v wavPCM) []byte {
	frame := v.channels * (v.bits / 8)
	count := len(raw) / frame
	n := count * 16000 / v.rate
	if n <= 0 {
		return nil
	}
	out := make([]byte, 44+n*2)
	copy(out, "RIFF")
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	copy(out[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(out[16:], 16)
	binary.LittleEndian.PutUint16(out[20:], 1)
	binary.LittleEndian.PutUint16(out[22:], 1)
	binary.LittleEndian.PutUint32(out[24:], 16000)
	binary.LittleEndian.PutUint32(out[28:], 32000)
	binary.LittleEndian.PutUint16(out[32:], 2)
	binary.LittleEndian.PutUint16(out[34:], 16)
	copy(out[36:], "data")
	binary.LittleEndian.PutUint32(out[40:], uint32(n*2))
	for i := 0; i < n; i++ {
		p := i * v.rate / 16000 * frame
		sum := int32(0)
		for ch := 0; ch < v.channels; ch++ {
			off := p + ch*v.bits/8
			if v.bits == 24 {
				off++
			}
			sum += int32(int16(binary.LittleEndian.Uint16(raw[off:])))
		}
		binary.LittleEndian.PutUint16(out[44+i*2:], uint16(int16(sum/int32(v.channels))))
	}
	return out
}
func (m *managedService) previewASR(w http.ResponseWriter,r *http.Request){
 reply:=func(msg,text string){localJSON(w,200,map[string]string{"message":msg,"text":text})}
 if m.live==nil{reply("实时转写不可用","");return}
 epoch,active:=m.live.previewSession()
 if !active{reply("等待录音","");return}
 m.mu.Lock();generation:=m.disk.Generation;m.mu.Unlock()
 st:=&m.preview
 st.mu.Lock()
 now:=time.Now()
 if !st.lastPoll.IsZero()&&now.Sub(st.lastPoll)>15*time.Second{st.text="";st.message="";if !st.busy{st.capture=previewCapture{}}}
 st.lastPoll=now
 msg,text:="正在监听…",""
 if st.resultEpoch==epoch&&st.resultGeneration==generation&&st.message!=""{msg,text=st.message,st.text;st.text=""}
 if !st.busy{
  st.busy=true
  if st.epoch!=epoch||st.generation!=generation{st.capture=previewCapture{};st.epoch=epoch;st.generation=generation}
  go func(){
   ctx,cancel:=context.WithTimeout(m.ctx,40*time.Second);defer cancel()
   done:=make(chan struct{})
   go func(){defer close(done);t:=time.NewTicker(250*time.Millisecond);defer t.Stop();for{select{case <-ctx.Done():return;case <-t.C:cur,ok:=m.live.previewSession();st.mu.Lock();leased:=time.Since(st.lastPoll)<=15*time.Second;st.mu.Unlock();m.mu.Lock();same:=m.disk.Generation==generation;m.mu.Unlock();if !ok||cur!=epoch||!leased||!same{cancel();return}}}}()
   result,words:=m.previewASRWork(ctx,&st.capture)
   expired:=errors.Is(ctx.Err(),context.Canceled)
   cancel();<-done
   m.mu.Lock();sameGeneration:=m.disk.Generation==generation;m.mu.Unlock()
   st.mu.Lock();defer st.mu.Unlock()
   if cur,ok:=m.live.previewSession();ok&&cur==epoch&&sameGeneration&&!expired&&time.Since(st.lastPoll)<=15*time.Second{st.resultEpoch=epoch;st.resultGeneration=generation;st.message=result;st.text=words}
   st.busy=false
  }()
 }
 st.mu.Unlock()
 reply(msg,text)
}
func(m *managedService) previewASRWork(ctx context.Context,st *previewCapture)(message,text string){
 reply:=func(msg,words string){message,text=msg,words}
	m.mu.Lock()
	b := m.disk
	root, proc := m.previewRoot, m.previewProc
	m.mu.Unlock()
	if b.Token == "" {
		reply("请先绑定服务器", "")
		return
	}
	c, e := m.dial(b.Origin, b.Token)
	if e != nil {
		reply("服务器连接不可用", "")
		return
	}
	defer c.close()
 // Preview is independent of upload timeout and never blocks its HTTP poll.
 client:=*c.client
 if tr,ok:=c.client.Transport.(*http.Transport);ok{copy:=tr.Clone();copy.ResponseHeaderTimeout=25*time.Second;client.Transport=copy;defer copy.CloseIdleConnections()}
 client.Timeout=30*time.Second
 call := func(method string, data []byte, out any) error {
		req, e := http.NewRequestWithContext(ctx, method, c.base+"/v1/device/live-asr", bytes.NewReader(data))
		if e != nil {
			return e
		}
		req.Header.Set("Authorization", "Bearer "+b.Token)
		req.Header.Set("X-E1-Device", b.Device)
		req.Header.Set("Content-Type", "audio/wav")
		resp, e := client.Do(req)
		if e != nil {
			return e
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 { return fmt.Errorf("HTTP %d",resp.StatusCode) }
		return json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(out)
	}
	var status struct{ Enabled bool }
	if e = call("GET", nil, &status); e != nil {
		reply("实时转写连接失败 · "+safePreviewError(e), "")
		return
	}
	if !status.Enabled {
		st.path = ""
		reply("请在 PWA 云服务启用实时转写", "")
		return
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		reply("录音存储不可用", "")
		return
	}
	writers, ok := writerHints(proc, root)
	var path string
	for p := range writers {
		if format(p) == "wav" {
			if path != "" {
				ok = false
			}
			path = p
		}
	}
	if !ok || path == "" {
		st.path = ""
		reply("等待可读取的实时 PCM 音频", "")
		return
	}
	verifiedPath,e:=canonical(root,path)
 if e!=nil||verifiedPath!=path{reply("等待安全的录音数据","");return}
 before,e:=os.Lstat(path);if e!=nil||!before.Mode().IsRegular(){reply("等待录音数据","");return}
 f, e := os.Open(path)
	if e != nil {
		reply("等待录音数据", "")
		return
	}
	defer f.Close()
	fi, e := f.Stat()
	if e != nil || !fi.Mode().IsRegular() || !os.SameFile(before,fi) {
		reply("等待录音数据", "")
		return
	}
	v, e := readPCM(f, fi.Size())
	if e != nil {
		reply("等待 PCM 音频", "")
		return
	}
	frame := int64(v.channels * v.bits / 8)
	end := v.start + (fi.Size()-v.start)/frame*frame
	now := time.Now()
	if st.path != path || st.identity == nil || !os.SameFile(st.identity, fi) || st.offset > end {
		st.path = path
		st.identity = fi
		st.offset = end
		st.last = now
		reply("实时转写已连接，正在监听", "")
		return
	}
	st.last = now
	rate := int64(v.rate) * frame
	if end-st.offset < rate*2 {
		reply("正在监听…", "")
		return
	}
	if end-st.offset > rate*8 {
		st.offset = end - rate*8
	}
	data := make([]byte, end-st.offset)
	if _, e = f.ReadAt(data, st.offset); e != nil {
		reply("等待录音数据", "")
		return
	}
	st.offset = end
 if ctx.Err()!=nil{reply("实时转写暂停","");return}
	if rec, _ := m.live.recorder(time.Now()); rec != "recording" {
		reply("录音已结束", "")
		return
	}
	var result struct{ Text string }
	if e = call("POST", pcmPreview(data, v), &result); e != nil {
		reply("实时转写失败 · "+safePreviewError(e), "")
		return
	}
	reply("实时转文字 · 仅预览", result.Text)
 return
}
func safePreviewError(e error)string{switch e.Error(){case "HTTP 401","HTTP 403":return "请检查绑定、模型权限";case "HTTP 429":return "服务限流，稍后自动恢复";case "HTTP 402":return "请检查 AI 额度";case "HTTP 400","HTTP 422":return "模型或音频格式不支持";case "HTTP 404":return "实时模型不可用";default:return "网络或服务暂不可用"}}
