package translate

import (
	"fmt"
	"go/types"
	"strings"
)

// Function values across packages (docs/design/0040-go-source-mode.md,
// "Summary contents", M49 rule 2, human 2026-12-04): a function's
// parameter modes are decided in its own package. A use as a function
// value there keeps Go's owned modes (valueFuncs); a use as a value in
// another package cannot change them, so when the function borrows a
// parameter the use is an error suggesting //gbc:param NAME=own on the
// function (a gbc.hints entry for a dependency's).

// reportForeignValues reports the uses of a function with borrowed
// parameters as a value from another package.
func (t *translator) reportForeignValues() {
	for _, id := range t.foreignValues {
		fn, _ := t.info.Uses[id].(*types.Func)
		if fn == nil {
			continue
		}
		fn = fn.Origin()
		fd := t.funcs[fn]
		if fd == nil {
			continue
		}
		var own, desc []string
		for _, v := range t.paramVars(fd) {
			if v == nil {
				continue
			}
			if m, ok := t.modes[v]; ok && m.borrowed() {
				own = append(own, v.Name()+"=own")
				desc = append(desc, v.Name()+" ("+pinName(m)+")")
			}
		}
		if len(own) == 0 {
			continue
		}
		at := t.fset.Position(fd.Pos())
		fix := Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:param " + strings.Join(own, " ")}
		t.errs = append(t.errs, Diag{Pos: t.fset.Position(id.Pos()), Fix: fix, Msg: fmt.Sprintf(
			"%s is used as a function value, but package %s borrows its parameter %s; %s so it takes Go's owned parameters",
			t.chainName(fn), fn.Pkg().Name(), strings.Join(desc, ", "), fix.add(t.fset.Position(id.Pos())))})
	}
}
