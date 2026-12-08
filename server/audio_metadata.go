package main

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"time"
)

const audioMetadataSchema = `CREATE TABLE IF NOT EXISTS audio_metadata (
device_id TEXT NOT NULL,record_id TEXT NOT NULL,format TEXT NOT NULL,sha256 TEXT NOT NULL,duration_ms INTEGER NOT NULL,
PRIMARY KEY(device_id,record_id,format,sha256),FOREIGN KEY(device_id,record_id,format,sha256) REFERENCES uploads(device_id,record_id,format,sha256) ON DELETE CASCADE);`

// Duration is read from the verified bytes, not from browser playback. MP3
// frame reservoirs affect independent decoding, not the duration of a frame.
func audioDuration(path, format string) int64 {
	f, e := os.Open(path)
	if e != nil {
		return 0
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return 0
	}
	size := st.Size()
	if format == "wav" {
		var h [12]byte
		if _, e = io.ReadFull(f, h[:]); e != nil || string(h[:4]) != "RIFF" || string(h[8:]) != "WAVE" {
			return 0
		}
		var rate, data int64
		for p := int64(12); p+8 <= size; {
			var c [8]byte
			if _, e = f.ReadAt(c[:], p); e != nil {
				return 0
			}
			n := int64(binary.LittleEndian.Uint32(c[4:]))
			p += 8
			if n > size-p {
				return 0
			}
			switch string(c[:4]) {
			case "fmt ":
				if n >= 16 {
					var b [16]byte
					if _, e = f.ReadAt(b[:], p); e != nil {
						return 0
					}
					rate = int64(binary.LittleEndian.Uint32(b[8:]))
				}
			case "data":
				data = n
			}
			if rate > 0 && data > 0 {
				return data * 1000 / rate
			}
			p += n + n%2
		}
		return 0
	}
	if format != "mp3" {
		return 0
	}
	rd := bufio.NewReaderSize(f, 8192)
	pos := int64(0)
	if h, e := rd.Peek(10); e == nil && string(h[:3]) == "ID3" {
		pos = 10 + (int64(h[6]&127) << 21) + (int64(h[7]&127) << 14) + (int64(h[8]&127) << 7) + int64(h[9]&127)
		if h[3] == 4 && h[5]&16 != 0 {
			pos += 10
		}
		if pos >= size {
			return 0
		}
		if _, e = f.Seek(pos, io.SeekStart); e != nil {
			return 0
		}
		rd.Reset(f)
	}
	var micros int64
	frames, skipped := 0, 0
	for pos+8 <= size {
		h, e := rd.Peek(8)
		if e != nil {
			break
		}
		if size-pos == 128 && string(h[:3]) == "TAG" {
			break
		}
		fr, e := parseMP3Frame(h)
		if e != nil || int64(fr.size) > size-pos {
			if skipped >= 65536 {
				return 0
			}
			_, _ = rd.Discard(1)
			pos++
			skipped++
			continue
		}
		if _, e = rd.Discard(fr.size); e != nil {
			return 0
		}
		pos += int64(fr.size)
		frames++
		micros += int64(fr.samples) * 1000000 / int64(fr.rate)
	}
	if frames < 2 {
		return 0
	}
	return micros / 1000
}

// Prior verified recordings also obtain duration from bytes, without asking
// users to play each file or reset the library. Only one idle storage task at
// a time, verified temporary reads, no permanent second audio copy.
func (b *stageB) backfillDuration(ctx context.Context) (bool, error) {
	if time.Now().Before(b.nextMetadata) {
		return false, nil
	}
	id := uploadIdentity{Protocol: 1}
	e := b.s.db.QueryRow(`SELECT a.device_id,a.record_id,a.format,a.sha256,u.size FROM remote_assets a
 JOIN uploads u USING(device_id,record_id,format,sha256) JOIN record_library l USING(device_id,record_id)
 WHERE a.state='verified' AND l.cloud_deleted=0 AND a.format=COALESCE((SELECT format FROM record_primary p WHERE p.device_id=a.device_id AND p.record_id=a.record_id),'mp3')
 AND NOT EXISTS(SELECT 1 FROM audio_metadata m WHERE m.device_id=a.device_id AND m.record_id=a.record_id AND m.format=a.format AND m.sha256=a.sha256)
 ORDER BY a.verified_at LIMIT 1`).Scan(&id.Device, &id.Record, &id.Format, &id.SHA, &id.Bytes)
	if errors.Is(e, sql.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	path, release, e := b.audioForAI(ctx, id)
	if e != nil {
		b.nextMetadata = time.Now().Add(time.Minute)
		return false, e
	}
	defer release()
	duration := audioDuration(path, id.Format)
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	_, e = b.s.db.Exec(`INSERT OR IGNORE INTO audio_metadata SELECT ?,?,?,?,? WHERE EXISTS(SELECT 1 FROM record_library WHERE device_id=? AND record_id=? AND cloud_deleted=0)`, id.Device, id.Record, id.Format, id.SHA, duration, id.Device, id.Record)
	return true, e
}
