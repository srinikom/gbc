package translate

import (
	"bytes"
	"fmt"
	"go/ast"
	"slices"

	"gbc/internal/directive"
)

// checkStale reports //gbc: directives that change nothing (0040
// decision 3, M48 T3): the package is translated again with each
// directive blanked out (spaces, so positions stay), and a directive
// whose removal leaves the output files, errors and warnings the same is
// stale: a warning, or an error with Options.Strict. Pins of exported
// signatures are contracts, never stale (apiPin). Only a successful
// translation is checked; a directive whose removal makes it fail is
// needed.
func checkStale(res *Result, t *translator, mod module, pkgs []srcPkg, srcs map[string][]byte, opts Options, roots []string) (*Result, error) {
	sub := opts
	sub.noStale = true
	var stale []Diag
	for _, d := range t.directives {
		if apiPin(d) || d.Name == "move" {
			continue // a contract, or an asserted move (movesites.go)
		}
		pos := t.fset.Position(d.Pos)
		src, ok := srcs[pos.Filename]
		if !ok || pos.Offset >= len(src) || !bytes.HasPrefix(src[pos.Offset:], []byte("//gbc:")) {
			continue
		}
		end := pos.Offset + bytes.IndexByte(src[pos.Offset:], '\n')
		if end < pos.Offset {
			end = len(src)
		}
		blank := slices.Clone(src)
		for i := pos.Offset; i < end; i++ {
			blank[i] = ' '
		}
		alt := make(map[string][]byte, len(srcs))
		for k, v := range srcs {
			alt[k] = v
		}
		alt[pos.Filename] = blank
		r2, _, err := translateOnce(mod, pkgs, alt, sub, roots)
		if err != nil || !sameTranslation(res, r2) {
			continue
		}
		why := "the translation is the same without it"
		switch n := d.Node.(type) {
		case *ast.Field:
			if owner := t.structOfFieldDecl(n); d.Name == "clone" && owner != nil && len(n.Names) > 0 {
				why = owner.Name() + "." + n.Names[0].Name + " never stores borrowed data, so " + why
			}
		case *ast.TypeSpec:
			if d.Name == "clone" {
				why = n.Name.Name + " never stores borrowed data in its slice fields, so " + why
			}
		}
		stale = append(stale, Diag{Pos: pos, Msg: fmt.Sprintf("stale directive %s: %s (remove it)", d, why)})
	}
	if opts.Strict {
		res.Errors = append(res.Errors, stale...)
	} else {
		res.Warnings = append(res.Warnings, stale...)
	}
	return res, nil
}

// apiPin reports whether d pins an exported function's or method's
// signature (//gbc:param, //gbc:recv, //gbc:result): a contract that a
// later body change cannot alter (M48 T5, written by gbc translate -pin,
// T21), not stale when it matches today's inference.
func apiPin(d directive.Directive) bool {
	switch d.Name {
	case "param", "recv", "result":
		fd, ok := d.Node.(*ast.FuncDecl)
		return ok && fd.Name.IsExported()
	case "any":
		// an exported generic API's constraint (0045 decision 9)
		switch n := d.Node.(type) {
		case *ast.FuncDecl:
			return n.Name.IsExported()
		case *ast.TypeSpec:
			return n.Name.IsExported()
		}
	}
	return false
}

// sameTranslation reports whether two translations produced the same
// files and diagnostics.
func sameTranslation(a, b *Result) bool {
	if len(a.Files) != len(b.Files) || !slices.Equal(a.Errors, b.Errors) || !slices.Equal(a.Warnings, b.Warnings) {
		return false
	}
	for n, f := range a.Files {
		if g, ok := b.Files[n]; !ok || !bytes.Equal(withoutDirectives(f), withoutDirectives(g)) {
			return false
		}
	}
	return true
}

// withoutDirectives drops //gbc: comments (the output keeps the input's
// comments, so the blanked directive is missing from one side) and blank
// lines (where it stood).
func withoutDirectives(src []byte) []byte {
	var out []byte
	for line := range bytes.Lines(src) {
		if i := bytes.Index(line, []byte("//gbc:")); i >= 0 {
			line = line[:i]
		}
		line = bytes.TrimRight(line, " \t\r\n")
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		out = append(append(out, line...), '\n')
	}
	return out
}
