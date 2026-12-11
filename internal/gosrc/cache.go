package gosrc

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"gbc/internal/driver"
	"gbc/internal/gofiles"
	"gbc/internal/translate"
)

// The lowering cache (M47 T12): a Go package's lowered GBC files, stored
// under the gbc cache directory ($GBC_CACHE, as for objects) in
// lowered/. An entry is found by the gbc executable, the translator's
// options and the root paths, and is used only if every file the
// translation read still has the same contents and every package
// directory still lists the same Go files (with and without the gbc
// tag): an edit, a new file or a removed one is a miss.

type fileSum struct {
	Path string
	Sum  [sha256.Size]byte
}

type dirFiles struct {
	Path           string
	WithTag, NoTag []string
}

type cacheEntry struct {
	Inputs  []fileSum
	Dirs    []dirFiles
	Lowered []byte // translate.EncodeLowered
	// Warnings are the translator's warnings, reported again on a hit
	Warnings []translate.Diag
	// Divergences are the class-2 directive sites (gbc build -explain)
	Divergences []translate.Diag
}

var toolID = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		return ""
	}
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
})

// lowerCacheKey identifies an entry; "" disables the cache (no tool
// identity).
func lowerCacheKey(paths []string, opts translate.Options) string {
	id := toolID()
	if id == "" {
		return ""
	}
	h := sha256.New()
	field := func(s string) {
		var n [8]byte
		binary.LittleEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	field("gbc lowering cache v1")
	field(id)
	flag := func(b bool) string {
		if b {
			return "1"
		}
		return "0"
	}
	field(flag(opts.Clone) + flag(opts.RC) + flag(opts.Strict))
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return ""
		}
		field(abs)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func lowerCachePath(setting, key string) string {
	dir := driver.CacheDir(setting)
	if dir == "" || key == "" {
		return ""
	}
	return filepath.Join(dir, "lowered", key[:2], key)
}

func listDir(dir string) dirFiles {
	with, _ := gofiles.List(dir, true)
	without, _ := gofiles.List(dir, false)
	return dirFiles{Path: dir, WithTag: with, NoTag: without}
}

// cacheGet returns the cached lowering for key if it is still valid.
func cacheGet(setting, key string) ([]*translate.Lowered, *cacheEntry, bool) {
	p := lowerCachePath(setting, key)
	if p == "" {
		return nil, nil, false
	}
	data, err := os.ReadFile(p)
	if err != nil || len(data) < sha256.Size {
		return nil, nil, false
	}
	body, sum := data[:len(data)-sha256.Size], data[len(data)-sha256.Size:]
	if s := sha256.Sum256(body); !bytes.Equal(s[:], sum) {
		return nil, nil, false
	}
	var e cacheEntry
	if gob.NewDecoder(bytes.NewReader(body)).Decode(&e) != nil {
		return nil, nil, false
	}
	current := map[string][]byte{}
	for _, in := range e.Inputs {
		b, err := os.ReadFile(in.Path)
		if err != nil && !os.IsNotExist(err) || sha256.Sum256(b) != in.Sum {
			return nil, nil, false
		}
		current[in.Path] = b
	}
	for _, d := range e.Dirs {
		now := listDir(d.Path)
		if !slices.Equal(now.WithTag, d.WithTag) || !slices.Equal(now.NoTag, d.NoTag) {
			return nil, nil, false
		}
	}
	ls, err := translate.DecodeLowered(e.Lowered, func(name string) ([]byte, error) {
		abs, err := filepath.Abs(name)
		if err != nil {
			return nil, err
		}
		if b, ok := current[abs]; ok {
			return b, nil
		}
		return nil, os.ErrNotExist // not an input: the entry is inconsistent
	})
	if err != nil {
		return nil, nil, false
	}
	driver.TouchCacheEntry(p)
	return ls, &e, true
}

// cachePut stores a successful translation (errors only lose the entry).
func cachePut(setting, key string, tr *translate.Result) {
	p := lowerCachePath(setting, key)
	if p == "" || len(tr.Inputs) == 0 {
		return
	}
	var e cacheEntry
	for _, in := range tr.Inputs {
		b, err := os.ReadFile(in)
		if err != nil && !os.IsNotExist(err) {
			return
		} // a missing input (gbc.hints) is recorded as empty
		e.Inputs = append(e.Inputs, fileSum{Path: in, Sum: sha256.Sum256(b)})
	}
	for _, d := range tr.Dirs {
		e.Dirs = append(e.Dirs, listDir(d))
	}
	var err error
	if e.Lowered, err = translate.EncodeLowered(tr.Lowered); err != nil {
		return
	}
	e.Warnings, e.Divergences = tr.Warnings, tr.Divergences
	var b bytes.Buffer
	if gob.NewEncoder(&b).Encode(e) != nil {
		return
	}
	sum := sha256.Sum256(b.Bytes())
	data := append(b.Bytes(), sum[:]...)
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(p), "tmp-*")
	if err != nil {
		return
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil || cerr != nil || os.Rename(f.Name(), p) != nil {
		os.Remove(f.Name())
	}
}
