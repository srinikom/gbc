package translate

import (
	"bytes"
	"os"
	"regexp"
	"sort"
	"strings"
)

// WriteDirectives inserts the directives a translation needs into its Go
// files (gbc translate -w, docs/design/0040-go-source-mode.md decision 7,
// M48 T20). It translates, puts each suggested directive (Diag.Fix)
// above its line, and translates again with the edited files, until no
// new directive is suggested; a fix with a placeholder (//gbc:guards
// FIELD...) is left to the programmer. With opts.Pin, the pins of
// exported API's inferred modes (Result.Pins) are inserted too. It returns the edited files'
// new contents (unchanged files are absent) and the last translation.
// Only //gbc: lines are added, plus the "//" line gofmt puts between a
// doc comment and a directive, so a gofmt-formatted file stays
// formatted. The caller writes the files.
func WriteDirectives(paths []string, opts Options) (map[string][]byte, *Result, error) {
	edited := map[string][]byte{}
	for round := 0; ; round++ {
		res, err := translateOverlay(paths, opts, edited)
		if err != nil {
			return nil, nil, err
		}
		byFile := map[string]map[int][]string{}
		fixes := res.Pins // with Options.Pin (gbc translate -pin, T21)
		for _, d := range res.Errors {
			fixes = append(fixes, d.Fix)
		}
		for _, f := range fixes {
			if f.Directive == "" || strings.Contains(f.Directive, "FIELD...") || f.Section != "" {
				continue // a placeholder, or a read-only dependency (-hints)
			}
			if byFile[f.File] == nil {
				byFile[f.File] = map[int][]string{}
			}
			if !slicesContains(byFile[f.File][f.Line], f.Directive) {
				byFile[f.File][f.Line] = append(byFile[f.File][f.Line], f.Directive)
			}
		}
		changed := false
		for file, at := range byFile {
			src, ok := edited[file]
			if !ok {
				if src, err = os.ReadFile(file); err != nil {
					return nil, nil, err
				}
			}
			if out := insertDirectives(src, at); !bytes.Equal(out, src) {
				edited[file] = out
				changed = true
			}
		}
		if !changed || round == 8 {
			return edited, res, nil
		}
	}
}

func slicesContains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// goDirectiveRe is a line gofmt treats as a directive (//gbc:, //go:,
// //line, //export, //extern).
var goDirectiveRe = regexp.MustCompile(`^//(line |extern |export |[a-z0-9]+:[a-z0-9])`)

// insertDirectives puts each directive of at[line] above that line (1-
// based), indented like it, skipping one already in the directive lines
// directly above. Above a declaration whose doc comment ends right
// there, a "//" line separates them, as gofmt does.
func insertDirectives(src []byte, at map[int][]string) []byte {
	lines := strings.SplitAfter(string(src), "\n")
	var ns []int
	for n := range at {
		ns = append(ns, n)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ns)))
	for _, n := range ns {
		if n < 1 || n > len(lines) {
			continue
		}
		target := lines[n-1]
		indent := target[:len(target)-len(strings.TrimLeft(target, " \t"))]
		// the directive block already above the line
		have := map[string]bool{}
		k := n - 1
		for k > 0 {
			l := strings.TrimSpace(lines[k-1])
			if !strings.HasPrefix(l, "//gbc:") {
				break
			}
			have[l] = true
			k--
		}
		var add []string
		for _, d := range at[n] {
			if !have[d] {
				add = append(add, indent+d+"\n")
			}
		}
		if len(add) == 0 {
			continue
		}
		// a doc comment ends at line k: gofmt separates it with "//"
		if k > 0 && indent == "" {
			prev := strings.TrimSpace(lines[k-1])
			if strings.HasPrefix(prev, "//") && prev != "//" && !goDirectiveRe.MatchString(prev) && k == n-1 {
				add = append([]string{"//\n"}, add...)
			}
		}
		lines = append(lines[:n-1], append(add, lines[n-1:]...)...)
	}
	return []byte(strings.Join(lines, ""))
}
