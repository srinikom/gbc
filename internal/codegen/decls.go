package codegen

import (
	"regexp"
	"sort"
	"strings"
)

// Per-unit declarations (docs/design/0041-c-package-tree.md, "Amendment
// (2026-12-05, delegated): no program header", M54 T2). The program's
// shared declarations that no package header holds (float->int
// conversions, forward typedefs and definitions of composite types,
// closure environments and spawn records, function prototypes, helper
// prototypes, instance helper prototypes and the static shared helpers)
// are kept as a pool of top-level declarations in program order. Each
// unit carries the ones it names, transitively; any closed subset of a
// valid C order is a valid C order. A name declared in a package header
// makes the unit include that header instead.

// decl is one top-level declaration (or a few that belong together, such
// as a helper's struct and its function).
type decl struct {
	text  string
	ids   map[string]bool // identifiers it names (memoized)
	order int
}

// declPool is the program's shared declarations, by declared name.
type declPool struct {
	decls  []*decl
	byName map[string][]*decl
	// hdrOf is the header declaring a name that a package header holds
	// (a named type's layout, an external function's prototype, a
	// variable, a helper of a named type).
	hdrOf map[string]string
}

func newDeclPool() *declPool {
	return &declPool{byName: map[string][]*decl{}, hdrOf: map[string]string{}}
}

// add appends text, one declaration, to the pool. A definition (a struct
// or function body) is guarded so that release.c, which includes every
// unit in one translation unit, defines it once; a declaration without a
// body (a prototype, a forward typedef, an extern) may repeat in C.
func (p *declPool) add(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	names := declNames(text)
	if len(names) == 0 {
		panic("codegen: no declared name in " + text)
	}
	if strings.Contains(text, "{") && !strings.HasPrefix(text, "#ifndef GBC_DEF_") {
		g := "GBC_DECL_" + names[0]
		text = "#ifndef " + g + "\n#define " + g + "\n" + text + "#endif\n"
	}
	d := &decl{text: text, order: len(p.decls)}
	p.decls = append(p.decls, d)
	for _, n := range names {
		p.byName[n] = append(p.byName[n], d)
	}
}

// addLines adds each line of text as its own declaration.
func (p *declPool) addLines(text string) {
	for _, l := range strings.SplitAfter(text, "\n") {
		p.add(l)
	}
}

// declare records that header path declares the top-level names of text.
func (p *declPool) declare(path, text string) {
	for _, n := range declNames(text) {
		if _, ok := p.hdrOf[n]; !ok {
			p.hdrOf[n] = path
		}
	}
}

var (
	declTypedefRe = regexp.MustCompile(`^typedef struct (\w+)`)
	declCloseRe   = regexp.MustCompile(`^\} (\w+);`)
	declStructRe  = regexp.MustCompile(`^struct (\w+) \{`)
	declFuncRe    = regexp.MustCompile(`^[^(=;{]*?(\w+)\(`)
	declVarRe     = regexp.MustCompile(`^[^(=;{]*?(\w+)\s*(?:\[[^\]]*\]\s*)?(?:=|;)`)
)

// declNames lists the names the top-level lines of text (those starting
// in column 0: generated bodies are indented) declare or define.
func declNames(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if l == "" || l[0] == ' ' || l[0] == '\t' || l[0] == '#' || l[0] == '/' {
			continue
		}
		for _, re := range []*regexp.Regexp{declTypedefRe, declCloseRe, declStructRe, declFuncRe, declVarRe} {
			if m := re.FindStringSubmatch(l); m != nil {
				out = append(out, m[1])
				break
			}
		}
	}
	return out
}

// forUnit returns the declarations a unit whose own code is src needs,
// in program order, and the headers declaring the other names they use.
func (p *declPool) forUnit(src string) (string, map[string]bool) {
	hdrs := map[string]bool{}
	need := map[*decl]bool{}
	seen := map[string]bool{}
	var work []string
	push := func(ids map[string]bool) {
		for id := range ids {
			if !seen[id] {
				seen[id] = true
				work = append(work, id)
			}
		}
	}
	push(idents(src))
	for len(work) > 0 {
		id := work[len(work)-1]
		work = work[:len(work)-1]
		if h, ok := p.hdrOf[id]; ok {
			hdrs[h] = true
			continue
		}
		for _, d := range p.byName[id] {
			if need[d] {
				continue
			}
			need[d] = true
			if d.ids == nil {
				d.ids = idents(d.text)
			}
			push(d.ids)
		}
	}
	var ds []*decl
	for d := range need {
		ds = append(ds, d)
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i].order < ds[j].order })
	var b strings.Builder
	for _, d := range ds {
		b.WriteString(d.text)
	}
	return b.String(), hdrs
}
