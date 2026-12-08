package main

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"time"
)

type deviceFileView struct {
	ID       string `json:"id"`
	OEMID    int64  `json:"oem_id,omitempty"`
	Name     string `json:"name"`
	OriginalName string `json:"original_name,omitempty"`
	Created  string `json:"created"`
	Type     int    `json:"record_type"`
	Local    bool   `json:"local"`
	Cloud    bool   `json:"cloud"`
	State    string `json:"state"`
	Revision int64  `json:"revision,omitempty"`
	Format   string `json:"format"`
	Size     int64  `json:"size"`
}
type deviceLibraryView struct {
	Ready           bool             `json:"ready"`
	CloudFresh      bool             `json:"cloud_fresh"`
	Items           []deviceFileView `json:"items"`
	Message         string           `json:"message"`
	DeleteReadyID   int64            `json:"delete_ready_oem_id,omitempty"`
	DeleteReadyName string           `json:"delete_ready_name,omitempty"`
}
type fileRequest struct{ ID, Action, Generation string }

func (c *liveControl) libraryStatus() deviceLibraryView {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.library
	v.Items = append([]deviceFileView{}, v.Items...)
	return v
}
func (c *liveControl) librarySet(v deviceLibraryView) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v.Message = c.library.Message
	v.DeleteReadyID = c.library.DeleteReadyID
	v.DeleteReadyName = c.library.DeleteReadyName
	c.library = v
}
func (c *liveControl) resetLibrary() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.library = deviceLibraryView{}
	c.fileRequest = nil
}
func (c *liveControl) libraryMessage(v string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.library.Message = v
}
func (c *liveControl) requestFile(g, id, action string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fileRequest != nil {
		return errors.New("已有文件操作正在等待")
	}
	for _, v := range c.library.Items {
		if v.ID != id {
			continue
		}
		if action == "sync" && !v.Local || (action == "delete_cloud" || action == "delete_both") && !v.Cloud || action == "delete_both" && !v.Local {
			return errors.New("录音不在所选存储中")
		}
		c.fileRequest = &fileRequest{id, action, g}
		c.library.DeleteReadyID = 0
		c.library.DeleteReadyName = ""
		c.library.Message = "操作已提交，等待后台处理"
		return nil
	}
	return errors.New("录音列表已变化，请刷新")
}
func (c *liveControl) consumeDelete() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.library.DeleteReadyID = 0
	c.library.DeleteReadyName = ""
}
func (c *liveControl) filePending(g string) *fileRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fileRequest != nil && c.fileRequest.Generation != g {
		c.fileRequest = nil
	}
	if c.fileRequest == nil {
		return nil
	}
	v := *c.fileRequest
	return &v
}
func (c *liveControl) fileDone(msg string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fileRequest = nil
	c.library.Message = msg
}

type remoteFileCache struct {
	entries map[string]agentLibraryRecord
	loading map[string]agentLibraryRecord
	next    time.Time
	offset  int
	fresh   bool
}

func (c *remoteFileCache) step(ctx context.Context, client *uploadClient, device string, now time.Time) {
	if now.Before(c.next) {
		return
	}
	if c.loading == nil {
		c.loading = map[string]agentLibraryRecord{}
		c.offset = 0
	}
	var page struct {
		Items []agentLibraryRecord `json:"items"`
		Total int                  `json:"total"`
	}
	req, done := context.WithTimeout(ctx, 4*time.Second)
	defer done()
	if e := client.libraryCall(req, "GET", "/v3/device/library?device_id="+device+"&limit=20&offset="+strconv.Itoa(c.offset), nil, &page); e != nil {
		c.fresh = false
		c.loading = nil
		c.next = now.Add(30 * time.Second)
		return
	}
	for _, r := range page.Items {
		if r.Device == device && validHex(r.Record, 32) && r.CloudDeleted == 0 {
			c.loading[r.Record] = r
		}
	}
	c.offset += len(page.Items)
	if c.offset >= page.Total || len(page.Items) < 20 || c.offset >= 20000 {
		c.entries = c.loading
		c.loading = nil
		c.fresh = c.offset >= page.Total
		c.next = now.Add(15 * time.Second)
	}
}
func makeDeviceLibrary(seen *state, d *liveDisk, cache remoteFileCache) deviceLibraryView {
	v := deviceLibraryView{Ready: true, CloudFresh: cache.fresh, Items: []deviceFileView{}}
	merged := map[string]deviceFileView{}
	for id, r := range cache.entries {
		if r.CloudDeleted != 0 || r.CloudState == "deleted" {
			continue
		}
		if r.CloudState != "complete" && r.CloudState != "mp3_ready" {
			continue
		}
		f := deviceFileView{ID: id, Name: r.Name, Created: r.Created, Type: r.Type, Cloud: true, State: "synced", Revision: r.Revision}
		for _, a := range r.Assets {
			if a.Verified && (f.Format == "" || a.Format == "mp3") {
				f.Format = a.Format
				f.Size = a.Size
			}
		}
		if r.DisplayTitle!=""{f.OriginalName=f.Name;f.Name=r.DisplayTitle}
		merged[id] = f
	}
	for id, r := range seen.Records {
		a := primaryAsset(r)
		if !r.Indexed || a == nil || !a.Present || r.Note != "" {
			continue
		}
		f := merged[id]
		f.ID = id
		f.OEMID = r.OEMID
		f.Local = true
		if remote,ok:=cache.entries[id];ok&&remote.DisplayTitle!=""{f.OriginalName=r.Name;f.Name=remote.DisplayTitle}else{f.Name=r.Name;f.OriginalName=""}
		f.Created = r.Created
		f.Type = r.Type
		f.Format = format(a.Path)
		f.Size = a.Size
		if f.Name == "" {
			f.Name = r.Created
		}
		if f.Cloud {
			f.State = "synced"
		} else {
			f.State = "local"
			if d != nil {
				if p := d.Queue.Records[id]; p != nil && p.Note != cloudDeletedNote {
					f.State = "pending"
					if p.Note != "" {
						f.State = "blocked"
					} else if liveComplete(p) {
						f.State = "received"
					}
				}
			}
		}
		merged[id] = f
	}
	// Missing queue entries remain in the durable synchronization queue, but
	// never masquerade as recordings. Only independently confirmed copies
	// belong in this view.
	for _, f := range merged {
		if f.Name == "" {
			f.Name = f.Created
		}
		v.Items = append(v.Items, f)
	}
	sort.Slice(v.Items, func(i, j int) bool {
		if v.Items[i].Created == v.Items[j].Created {
			return v.Items[i].ID < v.Items[j].ID
		}
		return v.Items[i].Created > v.Items[j].Created
	})
	return v
}
func (m *managedService) processFile(ctx context.Context, b managedDisk, client *uploadClient, d *liveDisk, seen *state, path string, cache *remoteFileCache, guard func() bool) {
	q := m.live.filePending(b.Generation)
	if q == nil || !guard() {
		return
	}
	if q.Action=="local_deleted"{
 r:=d.Queue.Records[q.ID];if r==nil{m.live.fileDone("本机录音已删除");return};if seen.Records[q.ID]!=nil&&seen.Records[q.ID].Indexed{return};
 if r.Note!=cloudDeletedNote{prior:=r.Note;r.Note=localDeletedNote;if e:=liveSave(path,d);e!=nil{r.Note=prior;return}};m.live.fileDone("本机录音已删除");return
 }
 if q.Action == "sync" {
		if r := d.Queue.Records[q.ID]; r != nil {
			if r.Note == cloudDeletedNote {
				m.live.fileDone("该录音已明确删除云端副本，不会自动重传")
				return
			}
			m.live.fileDone("录音已在同步队列中")
			return
		}
		r := seen.Records[q.ID]
		if r == nil {
			m.live.fileDone("本地录音不存在")
			return
		}
		test := *d
		test.History = true
		if liveAdmission(&test, r, 0) != "eligible" {
			return
		}
		d.Queue.Records[q.ID] = r
		if e := liveSave(path, d); e != nil {
			delete(d.Queue.Records, q.ID)
			m.live.fileDone("同步任务保存失败")
			return
		}
		m.live.fileDone("已加入同步队列")
		return
	}
	if q.Action == "delete_cloud" || q.Action == "delete_both" {
		var rec agentLibraryRecord
		e := client.libraryCall(ctx, "GET", "/v3/device/library/record?device_id="+b.Device+"&record_id="+q.ID, nil, &rec)
		if e != nil {
			m.live.fileDone("无法核对云端录音，请联网重试")
			return
		}
		if rec.Record != q.ID || rec.Device != b.Device || rec.Revision < 1 {
			m.live.fileDone("录音身份校验失败")
			return
		}
		if rec.CloudDeleted == 0 {
			req, e := randomHex(16)
			if e != nil {
				m.live.fileDone("无法生成操作编号")
				return
			}
			var result map[string]interface{}
			e = client.libraryCall(ctx, "POST", "/v3/device/library/action", map[string]interface{}{"device_id": b.Device, "record_id": q.ID, "request_id": req, "action": "delete_cloud", "expected_revision": rec.Revision}, &result)
			if e != nil {
				m.live.fileDone("云端删除未确认，请刷新后检查")
				return
			}
		}
		if d.Queue.Records[q.ID] != nil {
			if e = suppressCloudRecord(d, path, q.ID); e != nil {
				m.live.fileDone("云端删除已提交，等待本地状态确认")
				return
			}
		}
		delete(cache.entries, q.ID)
		delete(cache.loading, q.ID)
		m.live.fileDone("云端删除已提交，本机文件保留")
		if q.Action == "delete_both" {
			if r := seen.Records[q.ID]; r != nil && r.Indexed && guard() {
				m.live.mu.Lock()
				m.live.library.DeleteReadyID = r.OEMID
				m.live.library.DeleteReadyName = r.Name
				m.live.library.Message = "云端删除已提交，请确认本机删除"
				m.live.mu.Unlock()
			}
		}
	}
}
