package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// Local permanent audio is separate from the bounded incoming spool. The
// identity marker prevents an absent/replaced NAS mount from silently becoming
// a new destination. No browser-supplied path is ever used.
const localAudioDir = "audio"
const localAudioMarker = ".sogoupromise-storage-id"

type localAudioStore struct {
	dataDir, id string
	reserve     int64
	fnos        bool
	naming      *originalNaming
	relative    string
}

func (d *localAudioStore) path() string { return filepath.Join(d.dataDir, localAudioDir) }

func localBackend(s *store, id string) *localAudioStore {
	reserve := defaultDiskReserve
	if s.storage != nil {
		reserve = s.storage.reserve
	}
	return &localAudioStore{dataDir: s.root, id: id, reserve: reserve}
}

func (d *localAudioStore) openDir(create bool) (*os.Root, error) {
	if !validHex(d.id, 32) {
		return nil, errors.New("local_storage_invalid_identity")
	}
	var parent *os.Root
	var e error
	if d.fnos { parent,e=fnosOpenFolder(d.dataDir) } else { parent,e=os.OpenRoot(d.dataDir) }
	if e != nil {
		return nil, errors.New("local_storage_unavailable")
	}
	defer parent.Close()
	st, e := parent.Lstat(localAudioDir)
	if errors.Is(e, os.ErrNotExist) && create {
		if e = parent.Mkdir(localAudioDir, 0700); e != nil {
			return nil, errors.New("local_storage_directory_create_failed")
		}
		if e = syncAudioDir(parent); e != nil {
			return nil, e
		}
		st, e = parent.Lstat(localAudioDir)
	}
	if e != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("local_storage_directory_missing_or_not_private")
	}
	r, e := parent.OpenRoot(localAudioDir)
	if e != nil {
		return nil, errors.New("local_storage_unavailable")
	}
	actual, e := r.Stat(".")
	if e != nil || !os.SameFile(st, actual) {
		r.Close()
		return nil, errors.New("local_storage_directory_changed")
	}
	return r, nil
}

func localAudioSpace(r *os.Root) (diskSpace, error) {
	f, e := r.Open(".")
	if e != nil {
		return diskSpace{}, e
	}
	defer f.Close()
	var st syscall.Statfs_t
	if e = syscall.Fstatfs(int(f.Fd()), &st); e != nil {
		return diskSpace{}, e
	}
	return diskSpaceFromStatfs(st)
}

func syncAudioDir(r *os.Root) error {
	f, e := r.Open(".")
	if e != nil {
		return errors.New("local_storage_directory_sync_failed")
	}
	defer f.Close()
	if e = f.Sync(); e != nil {
		return errors.New("local_storage_directory_sync_failed")
	}
	return nil
}

func openPrivateAudio(r *os.Root, name string) (*os.File, error) {
	f, e := r.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, e
	}
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		f.Close()
		return nil, errors.New("unsafe local storage file")
	}
	return f, nil
}

func (d *localAudioStore) verifyMarker(r *os.Root) error {
	f, e := openPrivateAudio(r, localAudioMarker)
	if e != nil {
		return errors.New("local_storage_marker_missing_or_invalid")
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, 65))
	if e != nil || string(data) != d.id {
		return errors.New("local_storage_identity_mismatch")
	}
	return nil
}

func (d *localAudioStore) open() (*os.Root, error) {
	r, e := d.openDir(false)
	if e != nil {
		return nil, e
	}
	if e = d.verifyMarker(r); e != nil {
		r.Close()
		return nil, e
	}
	return r, nil
}

func (d *localAudioStore) probe(ctx context.Context, fresh, save bool) error {
	r, e := d.openDir(fresh)
	if e != nil {
		return e
	}
	defer r.Close()
	newMarker := false
	if e = d.verifyMarker(r); e != nil {
		if !fresh {
			return e
		}
		// A new installation may claim only an empty dedicated directory.
		// Never replace another instance's marker or existing recordings.
		dir, er := r.Open(".")
		if er != nil {
			return errors.New("local_storage_directory_unreadable")
		}
		names, er := dir.Readdirnames(1)
		dir.Close()
		if er != io.EOF || len(names) != 0 {
			if d.fnos {
				if _, err := fnosStaleMarker(r, d.id); err == nil {
					return errFNOSStaleMarker
				}
			}
			return errors.New("local_storage_directory_not_empty_or_wrong_instance")
		}
		newMarker = true
	}
	space, e := localAudioSpace(r)
	if e != nil || space.free <= d.reserve+4096 || space.inodes == 0 {
		return errors.New("local_storage_insufficient_space")
	}
	rnd, e := randomHex(16)
	if e != nil {
		return errors.New("local_storage_probe_id_failed")
	}
	name := ".probe-" + rnd
	data := []byte("SogouPromise synthetic local storage probe")
	if e = writeAudioFile(ctx, r, name, bytes.NewReader(data), int64(len(data)), hashHex(data)); e != nil {
		return e
	}
	f, e := openPrivateAudio(r, name)
	if e != nil {
		_ = r.Remove(name)
		return errors.New("local_storage_probe_read_failed")
	}
	var part [10]byte
	n, er := f.ReadAt(part[:], 3)
	ce := f.Close()
	if e = r.Remove(name); e != nil {
		return errors.New("local_storage_probe_cleanup_failed")
	}
	if e = syncAudioDir(r); e != nil {
		return e
	}
	if n != len(part) || er != nil || ce != nil || !bytes.Equal(part[:], data[3:13]) {
		return errors.New("local_storage_probe_range_failed")
	}
	if save && newMarker {
		if e = writeAudioFile(ctx, r, localAudioMarker, bytes.NewReader([]byte(d.id)), int64(len(d.id)), hashHex([]byte(d.id))); e != nil {
			return e
		}
	}
	return nil
}

func localAudioName(id uploadIdentity) (string, error) {
	if !validUploadLimit(id, liveMaxAudio) && !(id.Protocol == 1 && id.Device == importNamespace && validHex(id.Record, 32) && validHex(id.SHA, 32) && allowedImportFormat(id.Format) && id.Bytes > 0 && id.Bytes <= importLimit) {
		return "", errors.New("local_storage_invalid_audio_identity")
	}
	key := hashHex([]byte(id.Device + "\x00" + id.Record + "\x00" + id.Format + "\x00" + id.SHA))
	return key + "." + id.Format, nil
}

type contextAudioReader struct {
	ctx context.Context
	src io.Reader
}

func (r contextAudioReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.src.Read(p)
}

func checkAudioFile(ctx context.Context, r *os.Root, name string, size int64, sha string) error {
	f, e := openPrivateAudio(r, name)
	if e != nil {
		return e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || info.Size() != size {
		return errors.New("local_storage_size_mismatch")
	}
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(contextAudioReader{ctx, f}, size+1))
	if e != nil || n != size || hex.EncodeToString(h.Sum(nil)) != sha {
		return errors.New("local_storage_checksum_failed")
	}
	return nil
}

// Write a new private file, fsync it, verify the actual bytes, then publish
// without overwriting an existing object. A crash may leave a private temp
// file; it never becomes a committed recording or replaces a good copy.
func audioTempName(name string) string {
	if len(name)>240{return ".incoming-"+hashHex([]byte(name))}
	return ".incoming-"+name
}

func removeAudioTemp(r *os.Root, name string) error {
	tmp := audioTempName(name)
	st, e := r.Lstat(tmp)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return errors.New("local_storage_unsafe_temporary_file")
	}
	if e = r.Remove(tmp); e != nil {
		return errors.New("local_storage_temp_cleanup_failed")
	}
	return nil
}

func writeAudioFile(ctx context.Context, r *os.Root, name string, src io.Reader, size int64, sha string) error {
	// Only one worker owns each deterministic recording name. Remove an
	// interrupted private write for that exact object before retrying.
	if e := removeAudioTemp(r, name); e != nil {
		return e
	}
	tmp := audioTempName(name)
	f, e := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return errors.New("local_storage_write_failed")
	}
	defer func() {
		_ = f.Close()
		_ = r.Remove(tmp)
	}()
	n, e := io.Copy(f, io.LimitReader(contextAudioReader{ctx, src}, size+1))
	if e != nil || n != size {
		return errors.New("local_storage_write_failed")
	}
	if e = f.Sync(); e != nil {
		return errors.New("local_storage_file_sync_failed")
	}
	if e = f.Close(); e != nil {
		return errors.New("local_storage_file_close_failed")
	}
	if e = checkAudioFile(ctx, r, tmp, size, sha); e != nil {
		return errors.New("local_storage_checksum_failed")
	}
	if e = ctx.Err(); e != nil {
		return errors.New("local_storage_write_canceled")
	}
	if e = r.Link(tmp, name); e != nil {
		return errors.New("local_storage_publish_failed")
	}
	if e = r.Remove(tmp); e != nil {
		return errors.New("local_storage_temp_cleanup_failed")
	}
	return syncAudioDir(r)
}

func (d *localAudioStore) persist(ctx context.Context, id uploadIdentity, path string) error {
	if d.naming!=nil{return d.naming.persist(ctx,d,id,path)}
	name, e := d.objectName(id)
	if e != nil {
		return e
	}
	r, e := d.objectRoot(true)
	if e != nil {
		return e
	}
	defer r.Close()
	// Retry after publish/DB commit interruption without overwriting data.
	if _, e = r.Lstat(name); e == nil {
		if e = checkAudioFile(ctx, r, name, id.Bytes, id.SHA); e != nil {
			return errors.New("local_storage_existing_object_invalid")
		}
		if e = removeAudioTemp(r, name); e != nil {
			return e
		}
		return syncAudioDir(r)
	} else if !errors.Is(e, os.ErrNotExist) {
		return errors.New("local_storage_unavailable")
	}
	if e = removeAudioTemp(r, name); e != nil {
		return e
	}
	space, e := localAudioSpace(r)
	if e != nil || space.inodes == 0 || space.free <= d.reserve || id.Bytes > space.free-d.reserve {
		return errors.New("local_storage_insufficient_space")
	}
	src, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return errors.New("local_storage_staging_unavailable")
	}
	defer src.Close()
	st, e := src.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() != id.Bytes {
		return errors.New("local_storage_staging_invalid")
	}
	return writeAudioFile(ctx, r, name, src, id.Bytes, id.SHA)
}

func (d *localAudioStore) available(id uploadIdentity) bool {
	if d.naming!=nil{rel,e:=d.naming.relative(id,true);return e==nil&&d.withRelative(rel).available(id)}
	name, e := d.objectName(id)
	if e != nil {
		return false
	}
	r, e := d.objectRoot(false)
	if e != nil {
		return false
	}
	defer r.Close()
	f, e := openPrivateAudio(r, name)
	if e != nil {
		return false
	}
	defer f.Close()
	st, e := f.Stat()
	return e == nil && st.Size() == id.Bytes
}

func (d *localAudioStore) verify(ctx context.Context, id uploadIdentity) bool {
	if d.naming!=nil{rel,e:=d.naming.relative(id,true);return e==nil&&d.withRelative(rel).verify(ctx,id)}
	name, e := d.objectName(id)
	if e != nil {
		return false
	}
	r, e := d.objectRoot(false)
	if e != nil {
		return false
	}
	defer r.Close()
	return checkAudioFile(ctx, r, name, id.Bytes, id.SHA) == nil
}

func (d *localAudioStore) remove(ctx context.Context, id uploadIdentity) error {
	if d.naming!=nil{return d.naming.remove(ctx,d,id)}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	name, e := d.objectName(id)
	if e != nil {
		return e
	}
	r, e := d.objectRoot(false)
	if e != nil {
		return e
	}
	defer r.Close()
	st, e := r.Lstat(name)
	if e == nil && !st.Mode().IsRegular() {
		return errors.New("local_storage_unsafe_delete")
	}
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return errors.New("local_storage_delete_failed")
	}
	if e = removeAudioTemp(r, name); e != nil {
		return e
	}
	if st != nil {
		if e = r.Remove(name); e != nil {
			return errors.New("local_storage_delete_failed")
		}
	}
	return syncAudioDir(r)
}

type localAudioRange struct {
	*io.SectionReader
	file *os.File
}

func (r localAudioRange) Close() error { return r.file.Close() }

func (d *localAudioStore) openRange(ctx context.Context, id uploadIdentity, start, end int64) (io.ReadCloser, error) {
	if d.naming!=nil{return d.naming.rangeRead(ctx,d,id,start,end)}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	name, e := d.objectName(id)
	if e != nil || start < 0 || end < start || end >= id.Bytes {
		return nil, errors.New("local_storage_invalid_range")
	}
	r, e := d.objectRoot(false)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	f, e := openPrivateAudio(r, name)
	if e != nil {
		return nil, errors.New("local_storage_audio_unavailable")
	}
	st, e := f.Stat()
	if e != nil || st.Size() != id.Bytes {
		f.Close()
		return nil, errors.New("local_storage_audio_size_mismatch")
	}
	return localAudioRange{io.NewSectionReader(f, start, end-start+1), f}, nil
}
