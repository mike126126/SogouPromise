package main

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Explicitly enabled by the Native FPK launcher only. Never infer NAS
// permissions from a client request, and never fall back to the system disk.
func fnosStorageEnabled() bool { return os.Getenv("SOGOU_FNOS") == "1" }

func fnosCleanPath(path string) bool {
	return filepath.IsAbs(path) && path == filepath.Clean(path) && path != "/" &&
		len(path) <= 4096 && !strings.ContainsAny(path, "\x00\r\n")
}

func fnosRoots() []string {
	out := []string{}
	if !fnosStorageEnabled() { return out }
	seen := map[string]bool{}
	for _, path := range strings.Split(os.Getenv("TRIM_DATA_ACCESSIBLE_PATHS"), ":") {
		if fnosCleanPath(path) && !seen[path] {
			seen[path] = true
			out = append(out, path)
		}
	}
	sort.Strings(out)
	return out
}

// Open only a directory beneath an explicitly authorized root. Reject
// symlink aliases; os.Root also confines traversal if a directory is changed.
func fnosOpenFolder(path string) (*os.Root, error) {
	if !fnosCleanPath(path) { return nil, errors.New("invalid NAS folder") }
	for _, authorized := range fnosRoots() {
		rel, err := filepath.Rel(authorized, path)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) { continue }
		real, err := filepath.EvalSymlinks(authorized)
		if err != nil || real != authorized { continue }
		root, err := os.OpenRoot(authorized)
		if err != nil { continue }
		if rel == "." { return root, nil }
		ok := true
		for _, name := range strings.Split(rel, string(os.PathSeparator)) {
			st, e := root.Lstat(name)
			if e != nil || !st.IsDir() { ok = false; break }
			child, e := root.OpenRoot(name)
			if e != nil { ok = false; break }
			actual, e := child.Stat(".")
			if e != nil || !os.SameFile(st, actual) { child.Close(); ok = false; break }
			root.Close()
			root = child
		}
		if ok { return root, nil }
		root.Close()
	}
	return nil, errors.New("NAS folder unavailable or not authorized")
}

type fnosFolderItem struct {
	Path string `json:"path"`
	Free int64 `json:"free_bytes"`
	Total int64 `json:"total_bytes"`
}

func fnosFolderInfo(path string) (fnosFolderItem, error) {
	r, e := fnosOpenFolder(path)
	if e != nil { return fnosFolderItem{}, e }
	defer r.Close()
	sp, e := localAudioSpace(r)
	if e != nil { return fnosFolderItem{}, e }
	return fnosFolderItem{path, sp.free, sp.total}, nil
}

func fnosFolders(path string) ([]fnosFolderItem, error) {
	items := []fnosFolderItem{}
	if path == "" {
		for _, p := range fnosRoots() { if item, e := fnosFolderInfo(p); e == nil { items = append(items, item) } }
		return items, nil
	}
	r, e := fnosOpenFolder(path)
	if e != nil { return nil, e }
	defer r.Close()
	dir, e := r.Open(".")
	if e != nil { return nil, e }
	defer dir.Close()
	// Bounded response; do not enumerate files or hidden application internals.
	entries, e := dir.ReadDir(4097)
	if e != nil && len(entries) == 0 && !errors.Is(e,io.EOF) { return nil, e }
	if len(entries) > 4096 { return nil, errors.New("too many entries; authorize a more specific folder") }
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || entry.Name() == localAudioDir { continue }
		if item, err := fnosFolderInfo(filepath.Join(path, entry.Name())); err == nil { items = append(items, item) }
	}
	sort.Slice(items,func(i,j int)bool{return items[i].Path<items[j].Path})
	return items,nil
}

func fnosMkdir(parent,name string) error {
	if name == "" || len(name)>255 || name != strings.TrimSpace(name) || strings.HasPrefix(name,".") ||
		name == localAudioDir || strings.ContainsAny(name,"/\\\x00\r\n") { return errors.New("invalid folder name") }
	r,e:=fnosOpenFolder(parent)
	if e!=nil{return e}
	defer r.Close()
	if e=r.Mkdir(name,0700);e!=nil{return e}
	return syncAudioDir(r)
}

func (t *webRuntime) fnosFolderList(w http.ResponseWriter,r *http.Request) {
	if !fnosStorageEnabled(){http.NotFound(w,r);return}
	t.s.mu.Lock()
	ok:=t.handler.api.adminOK(r,false)
	t.s.mu.Unlock()
	if !ok {http.Error(w,"administrator required",403);return}
	items,e:=fnosFolders(r.URL.Query().Get("folder"))
	if e!=nil{http.Error(w,"无法浏览目录，请检查飞牛授权和存储状态",422);return}
	writeJSON(w,map[string]any{"folders":items})
}
