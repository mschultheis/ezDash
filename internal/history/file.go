package history

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// File format (all integers little-endian):
//
//	header:  "EZDH" | version uint16 (1) | 2 reserved bytes (0)
//	record:  kind uint8 | len uint32 | payload[len] | crc32-IEEE(kind|len|payload) uint32
//	kind 1 (series): id uint32 | series key bytes
//	kind 2 (point):  id uint32 | t int64 (Unix seconds) | v float64 (IEEE 754 bits)
//
// The series key is a sequence of length-prefixed strings, each encoded as
// len uint32 | bytes: src, query, then for every label sorted by name the
// name followed by the value. Length prefixes make the key unambiguous for
// arbitrary bytes (including NUL, '=' and ','), and sorting makes it
// canonical. src|query is a prefix of the key, which Range uses as index.
//
// The file is an append log: later point records for the same series and
// second replace earlier ones. Compaction rewrites it from memory.

const (
	fileMagic   = "EZDH"
	fileVersion = 1
	headerSize  = 8

	kindSeries = 1
	kindPoint  = 2

	recOverhead  = 1 + 4 + 4 // kind, len, crc
	pointPayload = 4 + 8 + 8
	maxPayload   = 1 << 20 // anything larger is treated as corruption
)

func fileHeader() []byte {
	h := make([]byte, headerSize)
	copy(h, fileMagic)
	binary.LittleEndian.PutUint16(h[4:], fileVersion)
	return h
}

func appendRecord(b []byte, kind byte, payload []byte) []byte {
	start := len(b)
	b = append(b, kind)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(payload)))
	b = append(b, payload...)
	return binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b[start:]))
}

func appendSeriesRecord(b []byte, id uint32, key string) []byte {
	p := make([]byte, 0, 4+len(key))
	p = binary.LittleEndian.AppendUint32(p, id)
	p = append(p, key...)
	return appendRecord(b, kindSeries, p)
}

func appendPointRecord(b []byte, id uint32, t int64, v float64) []byte {
	var p [pointPayload]byte
	binary.LittleEndian.PutUint32(p[0:], id)
	binary.LittleEndian.PutUint64(p[4:], uint64(t))
	binary.LittleEndian.PutUint64(p[12:], math.Float64bits(v))
	return appendRecord(b, kindPoint, p[:])
}

func appendKeyString(b []byte, s string) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(len(s)))
	return append(b, s...)
}

// queryKey is the key prefix shared by all series of one (src, query).
func queryKey(src, query string) string {
	return string(appendKeyString(appendKeyString(nil, src), query))
}

// seriesKey encodes (src, query, labels) canonically; see the format comment.
func seriesKey(src, query string, labels map[string]string) string {
	names := make([]string, 0, len(labels))
	for k := range labels {
		names = append(names, k)
	}
	sort.Strings(names)
	b := appendKeyString(appendKeyString(nil, src), query)
	for _, k := range names {
		b = appendKeyString(appendKeyString(b, k), labels[k])
	}
	return string(b)
}

var errBadKey = errors.New("history: malformed series key")

// decodeKey reverses seriesKey. Labels is a non-nil map.
func decodeKey(key string) (src, query string, labels map[string]string, err error) {
	var parts []string
	for len(key) > 0 {
		if len(key) < 4 {
			return "", "", nil, errBadKey
		}
		n := binary.LittleEndian.Uint32([]byte(key[:4]))
		if uint64(n) > uint64(len(key)-4) {
			return "", "", nil, errBadKey
		}
		parts = append(parts, key[4:4+n])
		key = key[4+n:]
	}
	if len(parts) < 2 || len(parts)%2 != 0 {
		return "", "", nil, errBadKey
	}
	labels = make(map[string]string, (len(parts)-2)/2)
	for i := 2; i < len(parts); i += 2 {
		labels[parts[i]] = parts[i+1]
	}
	return parts[0], parts[1], labels, nil
}

// canonLabels renders labels as sorted k=v joined by "," (for logs).
func canonLabels(labels map[string]string) string {
	kv := make([]string, 0, len(labels))
	for k, v := range labels {
		kv = append(kv, k+"="+v)
	}
	sort.Strings(kv)
	return strings.Join(kv, ",")
}

// load reads the log at s.path into memory. A missing file is an empty
// store. A foreign header moves the file aside; a torn or corrupt record
// truncates the file at the last good record.
func (s *Store) load() error {
	fh, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("history: open: %w", err)
	}
	defer fh.Close()
	r := bufio.NewReaderSize(fh, 64<<10)

	hdr := make([]byte, headerSize)
	if _, err := io.ReadFull(r, hdr); err != nil || string(hdr[:4]) != fileMagic || binary.LittleEndian.Uint16(hdr[4:]) != fileVersion {
		if err == io.EOF { // empty file: treat as new
			return nil
		}
		aside := fmt.Sprintf("%s.corrupt-%d", s.path, s.opts.Now().Unix())
		if rerr := os.Rename(s.path, aside); rerr != nil {
			return fmt.Errorf("history: move aside unreadable file: %w", rerr)
		}
		s.log.Error("history: unrecognized file header, moved aside; starting empty", "file", filepath.Base(aside))
		return nil
	}

	ids := map[uint32]*series{}
	good := int64(headerSize)
	var head [5]byte
	for {
		if _, err := io.ReadFull(r, head[:]); err != nil {
			if err == io.EOF {
				return nil // clean end
			}
			break // torn record header
		}
		n := binary.LittleEndian.Uint32(head[1:])
		if n > maxPayload {
			break
		}
		body := make([]byte, int(n)+4)
		if _, err := io.ReadFull(r, body); err != nil {
			break
		}
		crc := crc32.Update(crc32.ChecksumIEEE(head[:]), crc32.IEEETable, body[:n])
		if crc != binary.LittleEndian.Uint32(body[n:]) {
			break
		}
		good += int64(recOverhead) + int64(n)
		s.applyRecord(ids, head[0], body[:n])
	}

	st, err := fh.Stat()
	if err != nil {
		return fmt.Errorf("history: stat: %w", err)
	}
	s.log.Warn("history: truncating damaged tail of history file", "bytes", st.Size()-good)
	if err := os.Truncate(s.path, good); err != nil {
		// Not fatal: the records before good are loaded and Open's
		// compaction rewrites the whole file.
		s.log.Error("history: truncate damaged tail failed", "err", err)
	}
	return nil
}

// applyRecord applies one valid record. Unknown kinds, malformed payloads
// and points of unknown series are skipped.
func (s *Store) applyRecord(ids map[uint32]*series, kind byte, p []byte) {
	switch kind {
	case kindSeries:
		if len(p) < 4 {
			return
		}
		key := string(p[4:])
		if se := s.series[key]; se != nil {
			ids[binary.LittleEndian.Uint32(p)] = se
			return
		}
		src, query, labels, err := decodeKey(key)
		if err != nil {
			return
		}
		ids[binary.LittleEndian.Uint32(p)] = s.addSeries(key, src, query, labels)
	case kindPoint:
		if len(p) != pointPayload {
			return
		}
		se := ids[binary.LittleEndian.Uint32(p)]
		v := math.Float64frombits(binary.LittleEndian.Uint64(p[12:]))
		if se == nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return
		}
		se.put(int64(binary.LittleEndian.Uint64(p[4:])), v)
	}
}

// rewrite writes the whole in-memory state to path.tmp, syncs it, renames it
// over path, syncs the directory and reopens the append handle. Series get
// fresh ids 1..n.
func (s *Store) rewrite() error {
	tmp := s.path + ".tmp"
	fh, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("history: rewrite: %w", err)
	}
	fail := func(err error) error {
		_ = fh.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("history: rewrite: %w", err)
	}
	w := bufio.NewWriterSize(fh, 256<<10)
	buf := fileHeader()
	keys := make([]string, 0, len(s.series))
	for k := range s.series {
		keys = append(keys, k)
	}
	sort.Strings(keys) // deterministic output
	for i, k := range keys {
		se := s.series[k]
		se.id = uint32(i + 1)
		buf = appendSeriesRecord(buf, se.id, k)
		for _, p := range se.points {
			buf = appendPointRecord(buf, se.id, p.t, p.v)
			if len(buf) >= 64<<10 {
				if _, err := w.Write(buf); err != nil {
					return fail(err)
				}
				buf = buf[:0]
			}
		}
	}
	s.nextID = uint32(len(keys) + 1)
	if _, err := w.Write(buf); err != nil {
		return fail(err)
	}
	if err := w.Flush(); err != nil {
		return fail(err)
	}
	if err := fh.Sync(); err != nil {
		return fail(err)
	}
	if err := fh.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("history: rewrite: %w", err)
	}
	if s.file != nil {
		_ = s.file.Close()
		s.file = nil
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("history: rewrite: %w", err)
	}
	if err := syncDir(filepath.Dir(s.path)); err != nil {
		return fmt.Errorf("history: rewrite: %w", err)
	}
	af, err := os.OpenFile(s.path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("history: rewrite: %w", err)
	}
	s.file = af
	return nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
