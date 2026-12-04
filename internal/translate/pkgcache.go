package translate

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gbc/internal/directive"
)

// The per-package analysis cache of the bottom-up driver (M49 T5-T6).
// A package's analysis is keyed by what it reads: its Go files and the
// gbc-tagged files beside them, the module's go.mod and gbc.hints, its
// direct imports' summary hashes, the tool and the flags. A body change
// that leaves a package's summary unchanged therefore leaves its
// importers' keys unchanged: they are not analysed again.

// Cache stores the bottom-up driver's entries (Options.Cache): an
// in-memory map in tests, a directory for gbc build (internal/gosrc).
type Cache interface {
	Get(key string) ([]byte, bool)
	Put(key string, data []byte)
}

// MemCache is an in-memory Cache.
type MemCache map[string][]byte

func (m MemCache) Get(key string) ([]byte, bool) { b, ok := m[key]; return b, ok }
func (m MemCache) Put(key string, data []byte)   { m[key] = data }

// pkgCacheVersion changes with the entry's encoding or key.
const pkgCacheVersion = "gbc package analysis v1"

// flagsKey identifies the tool, the flags and a package path.
func flagsKey(opts Options, path string) string {
	h := sha256.New()
	field(h, pkgCacheVersion)
	field(h, opts.ToolID)
	field(h, fmt.Sprint(opts.Clone, opts.RC, opts.Strict))
	field(h, path)
	return hex.EncodeToString(h.Sum(nil))
}

func field(h interface{ Write([]byte) (int, error) }, s string) {
	var n [8]byte
	binary.LittleEndian.PutUint64(n[:], uint64(len(s)))
	h.Write(n[:])
	h.Write([]byte(s))
}

// pkgKey is the key of p's analysis, "" when it cannot be cached (an
// import without a summary).
func pkgKey(mod module, pkgs []srcPkg, direct []int, p srcPkg, srcs map[string][]byte, opts Options, sums map[string]*Summary) string {
	h := sha256.New()
	field(h, flagsKey(opts, p.path))
	field(h, p.dep)
	for _, n := range p.files {
		abs, _ := filepath.Abs(n)
		field(h, abs)
		field(h, string(srcs[n]))
	}
	if len(p.files) > 0 {
		dir, _ := filepath.Abs(filepath.Dir(p.files[0]))
		for _, g := range gbcOnlyFiles(dir) {
			b, _ := os.ReadFile(g)
			field(h, g)
			field(h, string(b))
		}
	}
	// the program's reachability of p's code (reach.go)
	if opts.reach != nil {
		own := map[string]bool{}
		for _, n := range p.files {
			abs, _ := filepath.Abs(n)
			own[abs] = true
		}
		for _, m := range []map[string][]string{opts.reach.walk, opts.reach.unsup} {
			var ks []string
			for k := range m {
				if i := strings.LastIndex(k, ":"); i > 0 && own[k[:i]] {
					ks = append(ks, k)
				}
			}
			sort.Strings(ks)
			for _, k := range ks {
				field(h, k+" "+strings.Join(m[k], " → "))
			}
		}
		field(h, opts.reach.root)
	}
	field(h, string(mod.gomod))
	if mod.root != "" {
		b, _ := os.ReadFile(filepath.Join(mod.root, directive.HintsFile))
		field(h, string(b))
	}
	var imps []string
	for _, j := range direct {
		s := sums[pkgs[j].path]
		if s == nil || s.Hash == "" {
			return ""
		}
		imps = append(imps, pkgs[j].path+" "+s.Hash)
	}
	sort.Strings(imps)
	for _, x := range imps {
		field(h, x)
	}
	return hex.EncodeToString(h.Sum(nil))
}

type pkgEntry struct {
	Summary               []byte
	Lowered               []byte
	Warnings, Divergences []Diag
	Inputs, Dirs          []string
}

// encodePkgEntry stores package p's part of a successful analysis: its
// lowered files, summary, and the warnings and divergences in its files.
func encodePkgEntry(res *Result, p srcPkg) ([]byte, error) {
	path := p.path
	var e pkgEntry
	var own []*Lowered
	for _, l := range res.Lowered {
		if l.Pkg == path {
			own = append(own, l)
		}
	}
	var err error
	if e.Lowered, err = EncodeLowered(own); err != nil {
		return nil, err
	}
	for _, s := range res.Summaries {
		if s.Package == path {
			if e.Summary, err = s.Encode(); err != nil {
				return nil, err
			}
		}
	}
	ownFile := map[string]bool{}
	for _, n := range p.files {
		ownFile[n] = true
		if abs, err := filepath.Abs(n); err == nil {
			ownFile[abs] = true
		}
	}
	mine := func(ds []Diag) []Diag {
		var out []Diag
		for _, d := range ds {
			if ownFile[d.Pos.Filename] {
				out = append(out, d)
			}
		}
		return out
	}
	e.Warnings, e.Divergences, e.Inputs, e.Dirs = mine(res.Warnings), mine(res.Divergences), res.Inputs, res.Dirs
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(e); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func decodePkgEntry(b []byte, srcs map[string][]byte) (*Result, error) {
	var e pkgEntry
	if err := gob.NewDecoder(bytes.NewReader(b)).Decode(&e); err != nil {
		return nil, err
	}
	s, err := DecodeSummary(e.Summary)
	if err != nil {
		return nil, err
	}
	ls, err := DecodeLowered(e.Lowered, func(name string) ([]byte, error) {
		if b, ok := srcs[name]; ok {
			return b, nil
		}
		return nil, os.ErrNotExist
	})
	if err != nil {
		return nil, err
	}
	return &Result{Lowered: ls, Summaries: []*Summary{s}, Warnings: e.Warnings, Divergences: e.Divergences, Inputs: e.Inputs, Dirs: e.Dirs}, nil
}
