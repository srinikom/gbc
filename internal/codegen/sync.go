package codegen

import (
	"fmt"
	"strings"

	"gbc/internal/ir"
	"gbc/internal/types"
)

// Synchronization and shared ownership (docs/design/0011-sync.md,
// docs/design/0012-shared-ownership.md).
//
// mutex[T]   struct { gbc_mutex mu; T v; }
// rwmutex[T] struct { gbc_rwmutex mu; T v; }
// cell[T]    struct { int64_t flag; T v; }   flag: readers, or -1
// rc/arc/weak[T]  T* to v in a block { int64_t strong, weak; T v; }
// guards     T* to the v of their mutex/rwmutex/cell (offsetof finds it)

// rcBlock returns the C struct type of the heap block of rc/arc[elem].
func (g *gen) rcBlock(elem *types.Type) string {
	name := "gbc_rcblk_" + g.id(elem)
	if g.have[name] {
		return name
	}
	g.have[name] = true
	c := g.ctype(elem)
	u := elem
	if u.Kind == types.Named && u.Name.Underlying.Kind != types.Struct {
		u = u.Name.Underlying
	}
	var deps []string
	switch u.Kind {
	case types.Named, types.Struct, types.Tuple, types.Array, types.Slice, types.View, types.MutView, types.Mutex, types.RWMutex, types.Once, types.Cell, types.Maybe, types.MutMaybe:
		g.define(u)
		deps = append(deps, c)
	}
	text := fmt.Sprintf("typedef struct %s { int64_t strong; int64_t weak; %s v; } %s;\n", name, c, name)
	g.defs.WriteString(text)
	g.cdefs = append(g.cdefs, &cdef{name: name, text: text, deps: deps})
	return name
}

// blk returns a C expression for the block of the shared value at q.
func (g *gen) blk(elem *types.Type, q string) string {
	b := g.rcBlock(elem)
	return fmt.Sprintf("((%s *)((char *)(%s) - __builtin_offsetof(%s, v)))", b, q, b)
}

// guardOwner returns the C type of the mutex/rwmutex/cell a guard
// points into.
func (g *gen) guardOwner(t *types.Type) string {
	return g.ctype(types.NewWrap(t.Src, t.Elem))
}

// syncDropFn returns the destructor of a synchronization or shared type,
// or "" for other types.
func (g *gen) syncDropFn(t *types.Type) string {
	u := types.Under(t)
	switch u.Kind {
	case types.Rc, types.Arc, types.Weak, types.Guard, types.Mutex, types.RWMutex, types.Once, types.Cell:
	default:
		return ""
	}
	name := "gbc_drop_" + g.id(t)
	if g.have[name] {
		return name
	}
	ct := g.ctype(t)
	g.proto(fmt.Sprintf("static void %s(%s *p)", name, ct))
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void %s(%s *p) {\n", name, ct)
		switch u.Kind {
		case types.Mutex, types.RWMutex, types.Once, types.Cell:
			if types.NeedsDrop(u.Elem) {
				fmt.Fprintf(b, "\t%s(&p->v);\n", g.dropFn(u.Elem))
			}
			b.WriteString("\tmemset(p, 0, sizeof *p);\n}\n")
			return
		}
		fmt.Fprintf(b, "\t%s q = *p;\n\tif (!q) return;\n\t*p = NULL;\n", ct)
		switch u.Kind {
		case types.Rc, types.Arc:
			bl := g.blk(u.Elem, "q")
			dec := "--h->strong == 0"
			wdec := "--h->weak == 0"
			if u.Kind == types.Arc {
				dec = "__atomic_sub_fetch(&h->strong, 1, __ATOMIC_ACQ_REL) == 0"
				wdec = "__atomic_sub_fetch(&h->weak, 1, __ATOMIC_ACQ_REL) == 0"
			}
			fmt.Fprintf(b, "\t%s *h = %s;\n\tif (%s) {\n", g.rcBlock(u.Elem), bl, dec)
			if types.NeedsDrop(u.Elem) {
				// the strong handles' collective weak reference keeps the
				// block alive while the value is destroyed
				fmt.Fprintf(b, "\t\t%s(q);\n", g.dropFn(u.Elem))
			}
			fmt.Fprintf(b, "\t\tif (%s) gbc_free(h);\n\t}\n", wdec)
		case types.Weak:
			fmt.Fprintf(b, "\t%s *h = %s;\n\tif (--h->weak == 0) gbc_free(h);\n", g.rcBlock(u.Elem), g.blk(u.Elem, "q"))
		case types.Guard:
			own := g.guardOwner(u)
			fmt.Fprintf(b, "\t%s *o = (%s *)((char *)q - __builtin_offsetof(%s, v));\n", own, own, own)
			switch {
			case u.Src == types.Mutex:
				b.WriteString("\tgbc_mutex_unlock(&o->mu);\n")
			case u.Src == types.RWMutex && u.Excl:
				b.WriteString("\tgbc_rw_unlock(&o->mu);\n")
			case u.Src == types.RWMutex:
				b.WriteString("\tgbc_rw_runlock(&o->mu);\n")
			case u.Excl:
				b.WriteString("\to->flag = 0;\n")
			default:
				b.WriteString("\to->flag--;\n")
			}
		}
		b.WriteString("}\n")
	})
}

// sharedCloneFn returns clone for rc/arc/weak handles (another handle),
// or "".
func (g *gen) sharedCloneFn(t *types.Type) string {
	u := types.Under(t)
	if u.Kind != types.Rc && u.Kind != types.Arc && u.Kind != types.Weak {
		return ""
	}
	name := "gbc_clone_" + g.id(t)
	if g.have[name] {
		return name
	}
	ct := g.ctype(t)
	g.proto(fmt.Sprintf("static %s %s(%s *p)", ct, name, ct))
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static %s %s(%s *p) {\n\t%s q = *p;\n\tif (q) ", ct, name, ct, ct)
		bl := g.blk(u.Elem, "q")
		switch u.Kind {
		case types.Rc:
			fmt.Fprintf(b, "%s->strong++;\n", bl)
		case types.Arc:
			fmt.Fprintf(b, "__atomic_add_fetch(&%s->strong, 1, __ATOMIC_RELAXED);\n", bl)
		default:
			fmt.Fprintf(b, "%s->weak++;\n", bl)
		}
		b.WriteString("\treturn q;\n}\n")
	})
}

func (f *fgen) syncBuiltin(r *ir.Builtin) string {
	arg := func(i int) string { return f.operand(r.Args[i]) }
	switch r.Name {
	case "wrap":
		return fmt.Sprintf("((%s){ .v = %s })", f.ctype(r.Type), arg(0))
	case "rcnew", "arcnew":
		elem := types.Under(r.Type).Elem
		bt := f.rcBlock(elem)
		return fmt.Sprintf("({ %s _v = %s; %s *_b = (%s *)gbc_alloc(sizeof(%s)); _b->strong = 1; _b->weak = 1; _b->v = _v; &_b->v; })", f.ctype(elem), arg(0), bt, bt, bt)
	case "weak":
		elem := types.Under(r.Type).Elem
		return fmt.Sprintf("({ %s *_q = %s; if (_q) %s->weak++; _q; })", f.ctype(elem), arg(0), f.blk(elem, "_q"))
	case "upgrade":
		elem := types.Under(r.Args[0].Type).Elem
		return fmt.Sprintf("({ %s _t = {0}; %s *_q = %s; if (_q && %s->strong > 0) { %s->strong++; _t.f0 = _q; _t.f1 = true; } _t; })",
			f.ctype(r.Type), f.ctype(elem), arg(0), f.blk(elem, "_q"), f.blk(elem, "_q"))
	case "lock", "rlock":
		own := types.Under(r.Args[0].Type).Elem // ref[mutex[T]]
		fn := "gbc_mutex_lock"
		if own.Kind == types.RWMutex {
			fn = "gbc_rw_lock"
			if r.Name == "rlock" {
				fn = "gbc_rw_rlock"
			}
		}
		f.threads = true
		return fmt.Sprintf("({ %s *_o = %s; %s(&_o->mu); &_o->v; })", f.ctype(own), arg(0), fn)
	case "lockchecked":
		own := types.Under(r.Args[0].Type).Elem // ref[mutex[T]]
		f.threads = true
		return fmt.Sprintf("({ %s *_o = %s; if (__builtin_expect(!gbc_mutex_lock_checked(&_o->mu), 0)) { gbc_raise_cstr(\"mutex already locked by this goroutine\"); %s; } &_o->v; })", f.ctype(own), arg(0), f.fail)
	case "cborrow":
		own := types.Under(r.Args[0].Type).Elem
		return fmt.Sprintf("({ %s *_o = %s; if (__builtin_expect(_o->flag < 0, 0)) { gbc_raise_cstr(\"cell already mutably borrowed\"); %s; } _o->flag++; &_o->v; })", f.ctype(own), arg(0), f.fail)
	case "cborrowmut":
		own := types.Under(r.Args[0].Type).Elem
		return fmt.Sprintf("({ %s *_o = %s; if (__builtin_expect(_o->flag != 0, 0)) { gbc_raise_cstr(\"cell already borrowed\"); %s; } _o->flag = -1; &_o->v; })", f.ctype(own), arg(0), f.fail)
	case "once.do":
		// once[T].Do(f) (0072 decision 1): Go's algorithm, a fast path on
		// the done word, then f under the lock; done is set (release)
		// when f returns or panics, so later calls return at once. A
		// Do from f's own call on the same goroutine panics (Go
		// deadlocks); the panic flag is tested after the statement
		// (callMayPanic).
		own := types.Under(r.Args[0].Type)
		f.threads = true
		ft := types.Under(r.Args[1].Type)
		call := "((void (*)(void *))_c.fn)(_c.env)"
		if len(ft.Params) == 1 {
			_, ps := f.sigC(ft)
			call = fmt.Sprintf("((void (*)(void *, %s))_c.fn)(_c.env, (%s)&_o->v)", ps[0], ps[0])
		}
		return fmt.Sprintf("({ %s *_o = &%s; gbc_fnval _c = %s; if (!__atomic_load_n(&_o->done, __ATOMIC_ACQUIRE)) { "+
			"if (__builtin_expect(!gbc_mutex_lock_checked(&_o->mu), 0)) { gbc_raise_cstr(\"sync: Once.Do called again from its own function\"); %s; } "+
			"if (!_o->done) { if (__builtin_expect(!_c.fn, 0)) { __atomic_store_n(&_o->done, 1, __ATOMIC_RELEASE); gbc_mutex_unlock(&_o->mu); gbc_raise_nil(); %s; } "+
			"%s; __atomic_store_n(&_o->done, 1, __ATOMIC_RELEASE); } gbc_mutex_unlock(&_o->mu); } })",
			f.ctype(own), f.place(r.Args[0].Place), arg(1), f.fail, f.fail, call)
	case "onceget":
		own := types.Under(r.Args[0].Type).Elem // ref[once[T]]
		return fmt.Sprintf("({ %s *_o = %s; if (__builtin_expect(!__atomic_load_n(&_o->done, __ATOMIC_ACQUIRE), 0)) { gbc_raise_cstr(\"sync: once value read before Do finished\"); %s; } &_o->v; })", f.ctype(own), arg(0), f.fail)
	case "oncegetmut":
		// GetMut (0072 decision 1d): the exclusive borrow of the cell
		// rules out a running Do and every reader; no synchronization
		own := types.Under(r.Args[0].Type).Elem // mut[once[T]]
		return fmt.Sprintf("({ %s *_o = %s; &_o->v; })", f.ctype(own), arg(0))
	case "oncepeek":
		// Peek (0072 decision 1c): the value once the done word is set
		// (acquire: Do's writes happened before), else a static zero
		// value; the cell's value is never read while Do may write it.
		// Before done, a Peek from Do's own function (the goroutine
		// holding the cell's checked lock) panics: Go reads what the
		// function wrote so far there, not a zero value
		own := types.Under(r.Args[0].Type).Elem // ref[once[T]]
		et := types.Under(own).Elem
		f.threads = true
		return fmt.Sprintf("({ %s *_o = %s; %s *_p = &_o->v; if (!__atomic_load_n(&_o->done, __ATOMIC_ACQUIRE)) { "+
			"if (__builtin_expect(__atomic_load_n(&_o->mu.owner, __ATOMIC_RELAXED) == gbc_me(), 0)) { gbc_raise_cstr(\"sync: once value read from its own Do function before it returned\"); %s; } "+
			"_p = &%s; } _p; })", f.ctype(own), arg(0), f.ctype(et), f.fail, f.mapZero(et))
	case "unguard":
		t := r.Args[0].Type
		return fmt.Sprintf("({ %s _g = %s; %s(&_g); })", f.ctype(t), arg(0), f.dropFn(t))
	}
	panic("codegen: unknown sync builtin " + r.Name)
}

func (f *fgen) atomicBuiltin(r *ir.Builtin) string {
	addr := "&" + f.place(r.Args[0].Place)
	arg := func(i int) string { return f.operand(r.Args[i]) }
	const sc = "__ATOMIC_SEQ_CST"
	switch strings.TrimPrefix(r.Name, "atomic.") {
	case "Load":
		return fmt.Sprintf("__atomic_load_n(%s, %s)", addr, sc)
	case "Store":
		return fmt.Sprintf("__atomic_store_n(%s, %s, %s)", addr, arg(1), sc)
	case "Add":
		return fmt.Sprintf("__atomic_add_fetch(%s, %s, %s)", addr, arg(1), sc)
	case "Swap":
		return fmt.Sprintf("__atomic_exchange_n(%s, %s, %s)", addr, arg(1), sc)
	case "CompareAndSwap":
		et := f.ctype(types.Under(r.Args[0].Type).Elem)
		return fmt.Sprintf("({ %s _e = %s; __atomic_compare_exchange_n(%s, &_e, %s, false, %s, %s); })", et, arg(1), addr, arg(2), sc, sc)
	}
	panic("codegen: unknown atomic builtin " + r.Name)
}

// cwgBuiltin generates Add/Done/Wait of a counting WaitGroup (0060).
func (f *fgen) cwgBuiltin(r *ir.Builtin) string {
	f.threads = true
	addr := "&" + f.place(r.Args[0].Place)
	switch strings.TrimPrefix(r.Name, "cwg.") {
	case "Add", "Done":
		delta := "-1"
		if len(r.Args) > 1 {
			delta = "(int64_t)" + f.operand(r.Args[1])
		}
		return fmt.Sprintf("({ if (__builtin_expect(!gbc_cwg_add(%s, %s), 0)) { gbc_raise_cstr(\"sync: negative WaitGroup counter\"); %s; } })", addr, delta, f.fail)
	case "Wait":
		return fmt.Sprintf("gbc_cwg_wait(%s)", addr)
	}
	panic("codegen: unknown WaitGroup builtin " + r.Name)
}
