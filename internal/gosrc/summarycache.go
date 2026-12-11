package gosrc

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"

	"gbc/internal/driver"
	"gbc/internal/translate"
)

// The summary cache (M49 T6): the bottom-up driver's per-package
// analyses and summaries (translate.Cache), stored under the gbc cache
// directory in summaries/. Each file ends with the SHA-256 of its
// contents; a damaged file is a miss.
type summaryCache struct{ dir string }

func newSummaryCache(setting string) translate.Cache {
	dir := driver.CacheDir(setting)
	if dir == "" {
		return nil
	}
	return summaryCache{dir: filepath.Join(dir, "summaries")}
}

func (c summaryCache) path(key string) string {
	return filepath.Join(c.dir, key)
}

func (c summaryCache) Get(key string) ([]byte, bool) {
	data, err := os.ReadFile(c.path(key))
	if err != nil || len(data) < sha256.Size {
		return nil, false
	}
	body, sum := data[:len(data)-sha256.Size], data[len(data)-sha256.Size:]
	if s := sha256.Sum256(body); !bytes.Equal(s[:], sum) {
		return nil, false
	}
	driver.TouchCacheEntry(c.path(key))
	return body, true
}

func (c summaryCache) Put(key string, body []byte) {
	if os.MkdirAll(c.dir, 0o755) != nil {
		return
	}
	sum := sha256.Sum256(body)
	data := append(append([]byte{}, body...), sum[:]...)
	f, err := os.CreateTemp(c.dir, "tmp-*")
	if err != nil {
		return
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil || cerr != nil || os.Rename(f.Name(), c.path(key)) != nil {
		os.Remove(f.Name())
	}
}

// lower translates paths: bottom-up with the summary cache when a
// cache directory and the tool's identity are available (M49 T6),
// otherwise as one whole-program analysis.
func lower(paths []string, opts Options) (*translate.Result, error) {
	c := newSummaryCache(opts.Cache)
	id := toolID()
	if c == nil || id == "" {
		return translate.Translate(paths, opts.Translate)
	}
	o := opts.Translate
	o.Cache, o.ToolID = c, id
	o.Trace = func(s string) { trace(opts.Trace, "%s\n", s) }
	return translate.BottomUp(paths, o)
}
