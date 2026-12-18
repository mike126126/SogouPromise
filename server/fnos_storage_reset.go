package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var errFNOSStaleMarker = errors.New("该目录仅有旧实例的存储标识，可安全重新初始化")

func fnosStaleMarker(r *os.Root, expected string) (string, error) {
	if !validHex(expected, 32) {
		return "", errors.New("invalid current storage identity")
	}
	dir, e := r.Open(".")
	if e != nil {
		return "", e
	}
	names, e := dir.Readdirnames(2)
	dir.Close()
	if e != nil && !errors.Is(e, io.EOF) {
		return "", e
	}
	if len(names) != 1 || names[0] != localAudioMarker {
		return "", errors.New("not marker-only")
	}
	f, e := openPrivateAudio(r, localAudioMarker)
	if e != nil {
		return "", e
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, 65))
	if e != nil || !validHex(string(raw), 32) || string(raw) == expected {
		return "", errors.New("not a valid foreign marker")
	}
	return string(raw), nil
}

func fnosLocalIdentity(s *store, folder string) (string, error) {
	k, e := webKey(s, true)
	if e != nil {
		return "", e
	}
	seed := append(append([]byte("sogoupromise-fnos-storage-v1:"), k...), []byte("\x00"+folder)...)
	return hashHex(seed), nil
}

func fnosPathContains(parent, child string) bool {
	rel, e := filepath.Rel(parent, child)
	return e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func fnosResetAllowed(c webProviderConfig, folder string) bool {
	if c.Secondary != nil {
		return false
	}
	if c.mode() == "local" {
		if c.LocalFolder == "" {
			return false
		}
		a, b := filepath.Join(folder, localAudioDir), filepath.Join(c.LocalFolder, localAudioDir)
		if fnosPathContains(a, b) || fnosPathContains(b, a) {
			return false
		}
	}
	return true
}

// Called under configMu after explicit consent. Never replace an old marker
// or delete a file. Existing storage references veto reset.
func fnosResetLocal(s *store, c webProviderConfig, folder string) error {
	if !fnosStorageEnabled() || !fnosResetAllowed(c, folder) {
		return errors.New("已有存储配置不能重新初始化，请选择新的目录")
	}
	parent, e := fnosOpenFolder(folder)
	if e != nil {
		return errors.New("请选择飞牛已授权的存储目录")
	}
	defer parent.Close()
	expected, e := fnosLocalIdentity(s, folder)
	if e != nil {
		return errors.New("无法确认当前实例身份")
	}
	st, e := parent.Lstat(localAudioDir)
	if e != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return errors.New("目录不存在或不是私有目录，请重新检测")
	}
	r, e := parent.OpenRoot(localAudioDir)
	if e != nil {
		return errors.New("无法打开录音目录")
	}
	defer r.Close()
	actual, e := r.Stat(".")
	if e != nil || !os.SameFile(st, actual) {
		return errors.New("目录已变化，请重新检测")
	}
	old, e := fnosStaleMarker(r, expected)
	if e != nil {
		return errors.New("目录并非仅含旧标识，禁止重新初始化；请选择新目录")
	}
	var n int
	e = s.db.QueryRow("SELECT (SELECT count(*) FROM stageb_config WHERE target IN (?,?))+(SELECT count(*) FROM storage_roles WHERE active IN (?,?))+(SELECT count(*) FROM storage_copies WHERE target IN (?,?))",
		"local/"+old,"local/"+expected,"local/"+old,"local/"+expected,"local/"+old,"local/"+expected).Scan(&n)
	if e != nil || n != 0 {
		return errors.New("目录关联已有存储记录，禁止重新初始化")
	}
	rnd, e := randomHex(16)
	if e != nil {
		return errors.New("无法创建备份标识")
	}
	backup := ".sogoupromise-storage-backup-"+rnd
	if e = parent.Mkdir(backup, 0700); e != nil {
		return errors.New("无法创建私有备份目录")
	}
	latest, e := parent.Lstat(localAudioDir)
	if e != nil || !os.SameFile(st, latest) {
		return errors.New("目录已变化，未移动原目录")
	}
	if id, err := fnosStaleMarker(r, expected); err != nil || id != old {
		return errors.New("目录内容已变化，未移动原目录")
	}
	if e = parent.Rename(localAudioDir, filepath.Join(backup, localAudioDir)); e != nil {
		return errors.New("无法备份旧目录，未初始化")
	}
	moved, e := parent.Lstat(filepath.Join(backup, localAudioDir))
	if e != nil || !os.SameFile(st, moved) {
		return errors.New("旧目录已移动但复核失败，请检查备份，不要保存配置")
	}
	if id, err := fnosStaleMarker(r, expected); err != nil || id != old {
		return errors.New("备份中发现其他内容，已全部保留，请检查备份，不要保存配置")
	}
	br, e := parent.OpenRoot(backup)
	if e != nil {
		return errors.New("旧目录已备份但同步失败，请检查备份")
	}
	defer br.Close()
	if syncAudioDir(br) != nil || syncAudioDir(parent) != nil {
		return errors.New("旧目录已备份但同步失败，请检查备份")
	}
	return nil
}

func fnosStorageMessage(e error) string {
	if errors.Is(e, errFNOSStaleMarker) {
		return errFNOSStaleMarker.Error()
	}
	messages := map[string]string{
		"local_storage_directory_not_empty_or_wrong_instance": "录音目录非空或存储标识异常，禁止覆盖；请选择新的空目录",
		"local_storage_marker_missing_or_invalid": "存储身份标识缺失或不可读取，请检查原存储目录",
		"local_storage_identity_mismatch": "存储身份标识与当前实例不匹配，请检查原存储目录",
		"local_storage_directory_missing_or_not_private": "录音目录不存在或不是私有目录，请检查目录权限",
		"local_storage_directory_create_failed": "无法创建录音目录，请检查飞牛读写授权和剩余空间",
		"local_storage_directory_unreadable": "无法读取录音目录，请检查飞牛授权",
		"local_storage_unavailable": "本地存储不可用，请检查飞牛授权、磁盘及挂载状态",
		"local_storage_insufficient_space": "本地存储空间不足，请释放空间或选择其他目录",
		"local_storage_invalid_identity": "本地存储身份无效，请检查原配置",
		"local_storage_directory_changed": "存储目录已变化，请重新检测",
	}
	if msg, ok := messages[e.Error()]; ok {
		return msg
	}
	if strings.HasPrefix(e.Error(), "local_storage_") {
		return "本地存储读写或完整性检测失败，请检查目录权限与磁盘状态"
	}
	return e.Error()
}
