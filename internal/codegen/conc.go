package codegen

import (
	"fmt"
	"strings"

	"gbc/internal/ir"
	"gbc/internal/types"
)

// Concurrency (docs/design/0010-concurrency.md): channel operations,
// go statements, select and the environments of wg.Go literals. The
// runtime side is the GBC_THREADS section of gbc_rt.h.

func (f *fgen) chanBuiltin(r *ir.Builtin) string {
	f.threads = true
	arg := func(i int) string { return f.operand(r.Args[i]) }
	switch r.Name {
	case "makechan":
		et := types.Under(r.Type).Elem
		ce := f.ctype(et)
		drop := "NULL"
		if types.NeedsDrop(et) {
			drop = "(void (*)(void *))" + f.dropFn(et)
		}
		return fmt.Sprintf("({ int64_t _cn = (int64_t)(%s); if (__builtin_expect(_cn < 0 || _cn > INT64_MAX / (int64_t)sizeof(%s), 0)) { gbc_raise_cstr(\"makechan: size out of range\"); %s; } gbc_chan_make(_cn, (int64_t)sizeof(%s), %s); })",
			arg(0), ce, f.fail, ce, drop)
	case "chansend":
		et := types.Under(r.Args[0].Type).Elem
		cleanup := ""
		if types.NeedsDrop(et) {
			cleanup = fmt.Sprintf("%s(&_sv); ", f.dropFn(et))
		}
		return fmt.Sprintf("({ gbc_chan *_ch = %s; %s _sv = %s; if (__builtin_expect(!gbc_chan_send(_ch, &_sv), 0)) { %sgbc_raise_cstr(\"send on closed channel\"); %s; } })",
			arg(0), f.ctype(et), arg(1), cleanup, f.fail)
	case "chanrecv":
		return fmt.Sprintf("({ %s _rv = {0}; gbc_chan_recv(%s, &_rv); _rv; })", f.ctype(r.Type), arg(0))
	case "chanrecv2":
		return fmt.Sprintf("({ %s _rt = {0}; _rt.f1 = gbc_chan_recv(%s, &_rt.f0); _rt; })", f.ctype(r.Type), arg(0))
	case "close":
		return fmt.Sprintf("({ int _cr = gbc_chan_close(%s); if (__builtin_expect(_cr != 0, 0)) { gbc_raise_cstr(_cr == 1 ? \"close of nil channel\" : \"close of closed channel\"); %s; } })",
			arg(0), f.fail)
	}
	panic("codegen: unknown channel builtin " + r.Name)
}

// goStmt starts a goroutine: the operands are evaluated (pre: operands
// materialized by f.materialize), moved into a heap block, and an entry
// function generated for this statement moves them out of the block,
// frees it and calls the callee with them (freed first, so a goroutine
// that never returns, such as os/signal's dispatcher, leaks nothing).
func (f *fgen) goStmt(s *ir.Go, pre string) {
	f.threads = true
	f.nGo++
	sname := fmt.Sprintf("gbc_gostart_%d", f.nGo)
	entry := fmt.Sprintf("gbc_goentry_%d", f.nGo)
	var params []*types.Type
	var ret *types.Type
	if s.Func != nil {
		if s.Func.Recv != nil {
			params = append(params, s.Func.Recv.Type)
		}
		for _, p := range s.Func.Params {
			params = append(params, p.Type)
		}
		ret = s.Func.Result()
	} else {
		params, ret = s.Sig.Params, s.Sig.Elem
	}
	var b strings.Builder
	fmt.Fprintf(&b, "typedef struct %s {\n", sname)
	if s.Func == nil {
		b.WriteString("\tgbc_fnval f;\n")
	} else if len(params) == 0 {
		b.WriteString("\tuint8_t __empty;\n")
	}
	var args []string
	for i, p := range params {
		fmt.Fprintf(&b, "\t%s a%d;\n", f.ctype(p), i)
		args = append(args, fmt.Sprintf("l.a%d", i))
	}
	fmt.Fprintf(&b, "} %s;\n", sname)
	var call string
	if s.Func != nil {
		call = fmt.Sprintf("%s(%s)", funcName(s.Func), strings.Join(args, ", "))
	} else {
		rc, ps := f.sigC(s.Sig)
		call = fmt.Sprintf("((%s (*)(%s))l.f.fn)(%s)", rc, strings.Join(append([]string{"void *"}, ps...), ", "), strings.Join(append([]string{"l.f.env"}, args...), ", "))
	}
	fmt.Fprintf(&b, "static void %s(void *p) {\n\t%s l = *(%s *)p;\n\tgbc_free(p);\n", entry, sname, sname)
	void := ret.Kind == types.Tuple && len(ret.Elems) == 0
	if void {
		fmt.Fprintf(&b, "\t%s;\n", call)
	} else {
		fmt.Fprintf(&b, "\t%s _r = %s;\n", f.ctype(ret), call)
	}
	// an unrecovered panic ends the program (gbc_thread_main)
	b.WriteString("\tif (GBC_PANICKING) return;\n")
	if !void && types.NeedsDrop(ret) {
		fmt.Fprintf(&b, "\t%s(&_r);\n", f.dropFn(ret))
	}
	if s.Func == nil {
		b.WriteString("\tgbc_fnval_drop(&l.f);\n")
	}
	b.WriteString("}\n")
	f.rawHelper(b.String())

	wg := "NULL"
	if s.WG >= 0 {
		wg = "&" + localName(f.fn, s.WG)
	}
	var st strings.Builder
	fmt.Fprintf(&st, "\t{ %s", pre)
	// operands first: their runtime checks run before anything is allocated
	if s.Func == nil {
		fmt.Fprintf(&st, "gbc_fnval _gf = %s; if (__builtin_expect(!_gf.fn, 0)) gbc_fatal(\"go of nil func value\"); ", f.operand(s.Callee))
	}
	for i, a := range s.Args {
		fmt.Fprintf(&st, "%s _ga%d = %s; ", f.ctype(params[i]), i, f.operand(a))
	}
	fmt.Fprintf(&st, "%s *_gs = (%s *)gbc_alloc(sizeof(%s)); ", sname, sname, sname)
	if s.Func == nil {
		st.WriteString("_gs->f = _gf; ")
	}
	for i := range s.Args {
		fmt.Fprintf(&st, "_gs->a%d = _ga%d; ", i, i)
	}
	fmt.Fprintf(&st, "gbc_go(%s, _gs, %s); }\n", entry, wg)
	f.b.WriteString(st.String())
}

func (f *fgen) selectStmt(s *ir.Select) {
	f.threads = true
	n := len(s.Cases)
	var b strings.Builder
	fmt.Fprintf(&b, "\t{ gbc_scase _sc[%d]; bool _sok = false; ", max(n, 1))
	sends := false
	for i, c := range s.Cases {
		var elem string
		if c.Send {
			elem = "&" + f.place(c.Val.Place)
			sends = true
		} else {
			elem = "&" + localName(f.fn, c.Recv)
		}
		fmt.Fprintf(&b, "_sc[%d] = (gbc_scase){ %s, %s, %v }; ", i, f.operand(c.Chan), elem, c.Send)
	}
	fmt.Fprintf(&b, "int _si = gbc_select(_sc, %d, %v, &_sok); ", n, s.Default)
	if sends {
		// the value stays in its temporary, destroyed while unwinding
		fmt.Fprintf(&b, "if (__builtin_expect(_si <= -2, 0)) { gbc_raise_cstr(\"send on closed channel\"); %s; } ", f.fail)
	}
	fmt.Fprintf(&b, "%s = _si; ", localName(f.fn, s.Index))
	for i, c := range s.Cases {
		if !c.Send && c.OK >= 0 {
			fmt.Fprintf(&b, "if (_si == %d) %s = _sok; ", i, localName(f.fn, c.OK))
		}
	}
	b.WriteString("}\n")
	f.b.WriteString(b.String())
}

// spawnClosure creates the closure of a wg.Go literal: a heap block holding
// the environment (pointers to borrowed variables) followed by the values
// captured by copy or move, which the environment points into. The
// goroutine frees the block when the literal returns.
func (f *fgen) spawnClosure(r *ir.MakeClosure, env, tramp string) string {
	f.threads = true
	return f.heapClosure(r, env, tramp, "gbc_spawn_")
}

// heapClosure creates a closure whose environment is a heap block: the
// literal of wg.Go (freed by the goroutine) or a returned borrowing
// literal (r.Escape, docs/design/0034-iterators.md decision 1; freed by
// the holder of the func value). A func value captured by value is moved
// into the block (its source is cleared) and released with it.
func (f *fgen) heapClosure(r *ir.MakeClosure, env, tramp, prefix string) string {
	sname := prefix + litKey(r.Fn)
	isFn := func(i int) bool {
		return r.ByVal[i] && types.Under(r.Fn.Locals[r.Fn.Captures[i]].Type.Elem).Kind == types.Fn
	}
	drop := "gbc_free_env"
	for i := range r.Places {
		if isFn(i) {
			drop = sname + "_drop"
		}
	}
	if !f.have[sname] {
		f.have[sname] = true
		var b strings.Builder
		fmt.Fprintf(&b, "typedef struct %s {\n\t%s e;\n", sname, env)
		for i, id := range r.Fn.Captures {
			if r.ByVal[i] {
				fmt.Fprintf(&b, "\t%s v%d;\n", f.ctype(r.Fn.Locals[id].Type.Elem), i)
			}
		}
		fmt.Fprintf(&b, "} %s;\n", sname)
		if drop != "gbc_free_env" {
			fmt.Fprintf(&b, "static void %s(void *p) {\n\t%s *s = (%s *)p;\n", drop, sname, sname)
			for i := range r.Places {
				if isFn(i) {
					fmt.Fprintf(&b, "\tgbc_fnval_drop(&s->v%d);\n", i)
				}
			}
			b.WriteString("\tgbc_free(p);\n}\n")
		}
		f.gen.envs.WriteString(b.String())
		f.gen.envL = append(f.gen.envL, b.String())
	}
	var b strings.Builder
	fmt.Fprintf(&b, "({ %s *_s = (%s *)gbc_alloc(sizeof(%s)); ", sname, sname, sname)
	for i, p := range r.Places {
		switch {
		case isFn(i):
			// a func value moves in with its environment
			fmt.Fprintf(&b, "_s->v%d = GBC_MOVE(gbc_fnval, %s); _s->e.c%d = &_s->v%d; ", i, f.place(p), i, i)
		case r.ByVal[i]:
			// Copy values and references (no destructor): a bitwise copy
			fmt.Fprintf(&b, "_s->v%d = %s; _s->e.c%d = &_s->v%d; ", i, f.place(p), i, i)
		default:
			fmt.Fprintf(&b, "_s->e.c%d = %s; ", i, f.addrOf(p, i < len(r.NilOK) && r.NilOK[i]))
		}
	}
	fmt.Fprintf(&b, "(gbc_fnval){ (void (*)(void))%s, &_s->e, %s }; })", tramp, drop)
	return b.String()
}
