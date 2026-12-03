package translate

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"

	"gbc/internal/directive"
)

// Pinned modes (docs/design/0040-go-source-mode.md decision 4, M48 T5):
// //gbc:param x=MODE and //gbc:recv ref|mut fix a parameter's or the
// receiver's GBC mode, so the function's signature no longer follows its
// body. A pin the body contradicts (ref on a parameter it mutates) is
// not adjusted: GBC's checker reports it at the Go line.

var pinModes = map[string]mode{"own": mOwned, "ref": mRef, "mut": mMut, "view": mView, "mutview": mMutView}

// planPins turns the //gbc:param and //gbc:recv directives into
// t.pins, reporting pins the parameter's type cannot take.
func (t *translator) planPins() {
	t.pins = map[*types.Var]mode{}
	for _, d := range t.directives {
		fd, ok := d.Node.(*ast.FuncDecl)
		if !ok || (d.Name != "param" && d.Name != "recv") {
			continue
		}
		fn, _ := t.info.Defs[fd.Name].(*types.Func)
		if d.Name == "recv" {
			if fd.Recv == nil || len(fd.Recv.List[0].Names) == 0 {
				t.dirErrorf(d, "the receiver has no name to pin")
				continue
			}
			v, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var)
			t.pin(d, fn, v, d.Args[0])
			continue
		}
		for _, a := range d.Args {
			name, m, _ := strings.Cut(a, "=")
			for _, fl := range fd.Type.Params.List {
				for _, n := range fl.Names {
					if n.Name == name {
						v, _ := t.info.Defs[n].(*types.Var)
						t.pin(d, fn, v, m)
					}
				}
			}
		}
	}
}

// pin records mode m for parameter (or receiver) v of fn, if its type can
// take it.
func (t *translator) pin(d directive.Directive, fn *types.Func, v *types.Var, m string) {
	if v == nil {
		return
	}
	pm := pinModes[m]
	if fn != nil && t.valueFuncs[fn] && !t.isReceiver(v) {
		t.dirErrorf(d, "%s is used as a function value, so its parameters keep Go's modes", fn.Name())
		return
	}
	_, ok := t.initialMode(v)
	if !ok {
		if pm != mOwned {
			t.dirErrorf(d, "%s (%s) is passed by value in GBC; only own applies", v.Name(), types.TypeString(v.Type(), types.RelativeTo(t.pkg)))
		}
		return
	}
	_, slice := v.Type().Underlying().(*types.Slice)
	switch {
	case slice && (pm == mRef || pm == mMut):
		t.dirErrorf(d, "%s is a slice: pin view or mutview (or own)", v.Name())
		return
	case !slice && (pm == mView || pm == mMutView):
		t.dirErrorf(d, "%s is not a slice: view and mutview apply to slices", v.Name())
		return
	}
	t.pins[v] = pm
}

// dirErrorf reports a problem with directive d at its line.
func (t *translator) dirErrorf(d directive.Directive, format string, args ...any) {
	t.errs = append(t.errs, Diag{Pos: t.fset.Position(d.Pos), Msg: fmt.Sprintf("%s: %s", d.String(), fmt.Sprintf(format, args...))})
}
