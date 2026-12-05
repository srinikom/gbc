package codegen

// Maps (docs/design/0007-maps.md). The table layout and growth live in the
// runtime (gbc_map, gbc_map_grow, gbc_map_index); everything that depends
// on the key or value type is generated here per map type N:
//
//	gbc_ment_N          entry struct {uint64_t h; K k; V v;}
//	gbc_mfind_N         lookup (entry or NULL)
//	gbc_mslot_N         lookup-or-append an entry (panics on a nil map)
//	gbc_mget_N          shared lookup: value or the static zero value
//	gbc_mmut_N          exclusive lookup: value, panics if missing
//	gbc_mins_N          inserting lookup (moves the key in, zero value)
//	gbc_mput_N          m[k] = v
//	gbc_mdel_N          delete(m, k)
//
// and per key type K: gbc_mhash_K, gbc_meq_K, gbc_mcmp_K (fmt ordering).

import (
	"fmt"
	"strings"

	"gbc/internal/ir"
	"gbc/internal/types"
)

// mapEnt returns the entry struct name of map type mt.
func (g *gen) mapEnt(mt *types.Type) string {
	u := types.Under(mt)
	name := "gbc_ment_" + g.id(u)
	kt, vt := g.ctype(u.Key), g.ctype(u.Elem)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "typedef struct %s { uint64_t h; %s k; %s v; } %s;\n", name, kt, vt, name)
	})
}

// keyHash returns the hash function of key type t (not finalized).
func (g *gen) keyHash(t *types.Type) string {
	name := "gbc_mhash_" + g.id(t)
	ct := g.ctype(t)
	return g.helper(name, func(b *strings.Builder) {
		u := types.Under(t)
		var body string
		switch {
		case types.IsString(u):
			body = "return gbc_hash_bytes(k->ptr, k->len);"
		case types.IsFloat(u):
			body = "return gbc_hash_f64(*k);"
		case types.IsComplex(u):
			body = "return gbc_hash_mix(gbc_hash_f64(__real__ *k), gbc_hash_f64(__imag__ *k));"
		case types.IsBasic(u):
			body = "return gbc_hash64((uint64_t)*k);"
		case u.Kind == types.Array:
			body = fmt.Sprintf("uint64_t h = %d; for (int64_t i = 0; i < %d; i++) h = gbc_hash_mix(h, %s(&k->a[i])); return h;", u.Len, u.Len, g.keyHash(u.Elem))
		case u.Kind == types.Struct:
			var sb strings.Builder
			fmt.Fprintf(&sb, "uint64_t h = %d;", len(u.Fields))
			for i, f := range u.Fields {
				fmt.Fprintf(&sb, " h = gbc_hash_mix(h, %s(&k->%s));", g.keyHash(f.Type), fieldName(t, i))
			}
			sb.WriteString(" return h;")
			body = sb.String()
		}
		fmt.Fprintf(b, "static inline uint64_t %s(const %s *k) { %s }\n", name, ct, body)
	})
}

// keyEq returns the equality function of key type t.
func (g *gen) keyEq(t *types.Type) string {
	name := "gbc_meq_" + g.id(t)
	ct := g.ctype(t)
	return g.helper(name, func(b *strings.Builder) {
		u := types.Under(t)
		var body string
		switch {
		case types.IsString(u):
			body = "return gbc_str_eq(*a, *b);"
		case types.IsBasic(u):
			body = "return *a == *b;"
		case u.Kind == types.Array:
			body = fmt.Sprintf("for (int64_t i = 0; i < %d; i++) if (!%s(&a->a[i], &b->a[i])) return false; return true;", u.Len, g.keyEq(u.Elem))
		case u.Kind == types.Struct:
			var sb strings.Builder
			for i, f := range u.Fields {
				fn := fieldName(t, i)
				fmt.Fprintf(&sb, "if (!%s(&a->%s, &b->%s)) return false; ", g.keyEq(f.Type), fn, fn)
			}
			sb.WriteString("return true;")
			body = sb.String()
		}
		fmt.Fprintf(b, "static inline bool %s(const %s *a, const %s *b) { %s }\n", name, ct, ct, body)
	})
}

// keyCmp returns the ordering function used to print maps (Go's fmtsort).
func (g *gen) keyCmp(t *types.Type) string {
	name := "gbc_mcmp_" + g.id(t)
	ct := g.ctype(t)
	return g.helper(name, func(b *strings.Builder) {
		u := types.Under(t)
		var body string
		switch {
		case types.IsString(u):
			body = "return gbc_str_cmp(*a, *b);"
		case types.IsFloat(u):
			body = "double x = *a, y = *b; if (x != x) return y != y ? 0 : -1; if (y != y) return 1; return (x > y) - (x < y);"
		case types.IsComplex(u):
			// fmtsort: the real parts, then the imaginary parts, as floats
			body = "for (int i = 0; i < 2; i++) { double x = i ? __imag__ *a : __real__ *a, y = i ? __imag__ *b : __real__ *b; if (x != x) { if (y != y) continue; return -1; } if (y != y) return 1; if (x != y) return (x > y) - (x < y); } return 0;"
		case types.IsBasic(u):
			body = "return (*a > *b) - (*a < *b);"
		case u.Kind == types.Array:
			body = fmt.Sprintf("for (int64_t i = 0; i < %d; i++) { int c = %s(&a->a[i], &b->a[i]); if (c) return c; } return 0;", u.Len, g.keyCmp(u.Elem))
		case u.Kind == types.Struct:
			var sb strings.Builder
			for i, f := range u.Fields {
				fn := fieldName(t, i)
				fmt.Fprintf(&sb, "{ int c = %s(&a->%s, &b->%s); if (c) return c; } ", g.keyCmp(f.Type), fn, fn)
			}
			sb.WriteString("return 0;")
			body = sb.String()
		}
		fmt.Fprintf(b, "static int %s(const %s *a, const %s *b) { %s }\n", name, ct, ct, body)
	})
}

// mapZero returns a static zero value of type t (target of shared lookups
// of missing keys).
func (g *gen) mapZero(t *types.Type) string {
	name := "gbc_mzero_" + g.id(t)
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "static %s %s;\n", g.ctype(t), name)
	})
}

// mapFns generates the lookup functions of map type mt and returns its id.
func (g *gen) mapFns(mt *types.Type) string {
	u := types.Under(mt)
	id := g.id(u)
	ent := g.mapEnt(u)
	kt, vt := g.ctype(u.Key), g.ctype(u.Elem)
	hash, eq := g.keyHash(u.Key), g.keyEq(u.Key)
	find := "gbc_mfind_" + id
	if g.have[find] {
		return id
	}
	zero := g.mapZero(u.Elem)
	dropK, dropV := "", ""
	if types.NeedsDrop(u.Key) {
		dropK = g.dropFn(u.Key)
	}
	if types.NeedsDrop(u.Elem) {
		dropV = g.dropFn(u.Elem)
	}
	g.helper(find, func(b *strings.Builder) {
		fmt.Fprintf(b, "static %s *%s(const gbc_map *m, const %s *k) {\n", ent, find, kt)
		b.WriteString("\tif (!m->len) return NULL;\n")
		fmt.Fprintf(b, "\tuint64_t h = gbc_hash_fin(%s(k)), mask = (uint64_t)m->cap * 2 - 1;\n", hash)
		fmt.Fprintf(b, "\t%s *e = (%s *)m->ents;\n", ent, ent)
		b.WriteString("\tfor (uint64_t i = h & mask;; i = (i + 1) & mask) {\n\t\tint32_t j = m->idx[i];\n\t\tif (!j) return NULL;\n")
		fmt.Fprintf(b, "\t\tif (e[j - 1].h == h && %s(&e[j - 1].k, k)) return &e[j - 1];\n\t}\n}\n", eq)
	})
	slot := g.helper("gbc_mslot_"+id, func(b *strings.Builder) {
		fmt.Fprintf(b, "static %s *gbc_mslot_%s(gbc_map *m, const %s *k, bool *found) {\n", ent, id, kt)
		b.WriteString("\tif (__builtin_expect(!m->idx, 0)) gbc_panic_nilmap();\n")
		fmt.Fprintf(b, "\tuint64_t h = gbc_hash_fin(%s(k)), mask = (uint64_t)m->cap * 2 - 1, i;\n", hash)
		fmt.Fprintf(b, "\t%s *e = (%s *)m->ents;\n", ent, ent)
		b.WriteString("\tfor (i = h & mask; m->idx[i]; i = (i + 1) & mask) {\n\t\tint32_t j = m->idx[i];\n")
		fmt.Fprintf(b, "\t\tif (e[j - 1].h == h && %s(&e[j - 1].k, k)) { *found = true; return &e[j - 1]; }\n\t}\n", eq)
		fmt.Fprintf(b, "\tif (m->n == m->cap) {\n\t\tgbc_map_grow(m, sizeof(%s));\n\t\te = (%s *)m->ents;\n\t\tmask = (uint64_t)m->cap * 2 - 1;\n\t\tfor (i = h & mask; m->idx[i]; i = (i + 1) & mask) {}\n\t}\n", ent, ent)
		b.WriteString("\tint64_t j = m->n++;\n\tm->idx[i] = (int32_t)(j + 1);\n\te[j].h = h;\n\tm->len++;\n\t*found = false;\n\treturn &e[j];\n}\n")
	})
	g.helper("gbc_mget_"+id, func(b *strings.Builder) {
		fmt.Fprintf(b, "static inline %s *gbc_mget_%s(const gbc_map *m, const %s *k) { %s *e = %s(m, k); return e ? &e->v : &%s; }\n", vt, id, kt, ent, find, zero)
	})
	g.helper("gbc_mmut_"+id, func(b *strings.Builder) {
		fmt.Fprintf(b, "static inline %s *gbc_mmut_%s(gbc_map *m, const %s *k) { %s *e = %s(m, k); return e ? &e->v : NULL; }\n", vt, id, kt, ent, find)
	})
	drop := func(fn, lv string) string {
		if fn == "" {
			return ""
		}
		return fmt.Sprintf("%s(&%s); ", fn, lv)
	}
	g.helper("gbc_mins_"+id, func(b *strings.Builder) {
		fmt.Fprintf(b, "static %s *gbc_mins_%s(gbc_map *m, %s k) {\n\tbool found;\n\t%s *e = %s(m, &k, &found);\n", vt, id, kt, ent, slot)
		fmt.Fprintf(b, "\tif (found) { %s} else memset(&e->v, 0, sizeof e->v);\n\te->k = k;\n\treturn &e->v;\n}\n", drop(dropK, "e->k"))
	})
	g.helper("gbc_mput_"+id, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void gbc_mput_%s(gbc_map *m, %s k, %s v) {\n\tbool found;\n\t%s *e = %s(m, &k, &found);\n", id, kt, vt, ent, slot)
		fmt.Fprintf(b, "\tif (found) { %s%s}\n\te->k = k; /* like Go, the new key replaces the equal old one (+0/-0) */\n\te->v = v;\n}\n", drop(dropK, "e->k"), drop(dropV, "e->v"))
	})
	g.helper("gbc_mdel_"+id, func(b *strings.Builder) {
		fmt.Fprintf(b, "static void gbc_mdel_%s(gbc_map *m, const %s *k) {\n\t%s *e = %s(m, k);\n\tif (!e) return;\n", id, kt, ent, find)
		fmt.Fprintf(b, "\t%s%se->h = 0;\n\tm->len--;\n}\n", drop(dropK, "e->k"), drop(dropV, "e->v"))
	})
	return id
}

// mapDropBody emits the body of a map destructor (p: gbc_map *).
func (g *gen) mapDropBody(b *strings.Builder, u *types.Type) {
	ent := g.mapEnt(u)
	if types.NeedsDrop(u.Key) || types.NeedsDrop(u.Elem) {
		fmt.Fprintf(b, "\tfor (int64_t i = 0; i < p->n; i++) {\n\t\t%s *e = &((%s *)p->ents)[i];\n\t\tif (!e->h) continue;\n", ent, ent)
		if types.NeedsDrop(u.Key) {
			fmt.Fprintf(b, "\t\t%s(&e->k);\n", g.dropFn(u.Key))
		}
		if types.NeedsDrop(u.Elem) {
			fmt.Fprintf(b, "\t\t%s(&e->v);\n", g.dropFn(u.Elem))
		}
		b.WriteString("\t}\n")
	}
	b.WriteString("\tgbc_map_free(p);\n")
}

// mapCloneBody emits the body of a map deep copy (p: source, r: result).
func (g *gen) mapCloneBody(b *strings.Builder, u *types.Type) {
	ent := g.mapEnt(u)
	fmt.Fprintf(b, "\tif (p->idx) {\n\t\tr.ents = gbc_alloc(p->cap * (int64_t)sizeof(%s));\n\t\tmemcpy(r.ents, p->ents, (size_t)p->n * sizeof(%s));\n", ent, ent)
	b.WriteString("\t\tr.idx = (int32_t *)gbc_alloc(p->cap * 2 * (int64_t)sizeof(int32_t));\n\t\tmemcpy(r.idx, p->idx, (size_t)p->cap * 2 * sizeof(int32_t));\n")
	if types.NeedsDrop(u.Key) || types.NeedsDrop(u.Elem) {
		fmt.Fprintf(b, "\t\tfor (int64_t i = 0; i < p->n; i++) {\n\t\t\t%s *s = &((%s *)p->ents)[i], *d = &((%s *)r.ents)[i];\n\t\t\tif (!s->h) continue;\n", ent, ent, ent)
		if types.NeedsDrop(u.Key) {
			fmt.Fprintf(b, "\t\t\td->k = %s(&s->k);\n", g.cloneFn(u.Key))
		}
		if types.NeedsDrop(u.Elem) {
			fmt.Fprintf(b, "\t\t\td->v = %s(&s->v);\n", g.cloneFn(u.Elem))
		}
		b.WriteString("\t\t}\n")
	}
	b.WriteString("\t}\n")
}

// mapFmtBody emits a %v formatter body: map[k:v ...] with sorted keys.
func (g *gen) mapFmtBody(b *strings.Builder, t *types.Type) {
	u := types.Under(t)
	ent := g.mapEnt(u)
	cmp := g.keyCmp(u.Key)
	sorter := g.helper("gbc_msort_"+g.id(u), func(sb *strings.Builder) {
		fmt.Fprintf(sb, "static int gbc_msort_%s(const void *a, const void *b) { return %s(&(*(%s *const *)a)->k, &(*(%s *const *)b)->k); }\n", g.id(u), cmp, ent, ent)
	})
	// %#v: map[string]int{"a":1, "b":2}, map[string]int(nil)
	fmt.Fprintf(b, "\tbool sv = GBC_SHARPV(f);\n\tif (sv) { gbc_buf_cstr(b, %s); if (!p->idx) { gbc_buf_cstr(b, \"(nil)\"); return; } gbc_buf_byte(b, '{'); }\n\telse gbc_buf_cstr(b, \"map[\");\n\tif (p->len) {\n", cString(g.goName(t)))
	fmt.Fprintf(b, "\t\t%s **es = (%s **)gbc_alloc(p->len * (int64_t)sizeof(%s *));\n\t\tint64_t n = 0;\n", ent, ent, ent)
	fmt.Fprintf(b, "\t\tfor (int64_t i = 0; i < p->n; i++) if (((%s *)p->ents)[i].h) es[n++] = &((%s *)p->ents)[i];\n", ent, ent)
	fmt.Fprintf(b, "\t\tqsort(es, (size_t)n, sizeof *es, %s);\n", sorter)
	fmt.Fprintf(b, "\t\tfor (int64_t i = 0; i < n; i++) {\n\t\t\tif (i) { if (sv) gbc_buf_cstr(b, \", \"); else gbc_buf_byte(b, ' '); }\n\t\t\t%s\n\t\t\tgbc_buf_byte(b, ':');\n\t\t\t%s\n\t\t}\n",
		g.fmtElem("b", "es[i]->k", u.Key, "fe"), g.fmtElem("b", "es[i]->v", u.Elem, "fe"))
	b.WriteString("\t\tgbc_free(es);\n\t}\n\tgbc_buf_byte(b, sv ? '}' : ']');\n")
}

// mapRef emits a MapRef lookup (a pointer to the value).
func (f *fgen) mapRef(r *ir.MapRef) string {
	mt := f.fn.PlaceType(r.Map)
	id := f.mapFns(mt)
	m := "&" + f.place(r.Map)
	kt := f.ctype(types.Under(mt).Key)
	switch r.Mode {
	case ir.MapInsertKey:
		drop := ""
		if types.NeedsDrop(types.Under(mt).Key) {
			drop = fmt.Sprintf("%s(&_mk); ", f.dropFn(types.Under(mt).Key))
		}
		return fmt.Sprintf("({ gbc_map *_mm = %s; %s _mk = %s; if (__builtin_expect(!_mm->idx, 0)) { gbc_raise_nilmap(); %s } gbc_mins_%s(_mm, _mk); })",
			m, kt, f.operand(r.Key), withCleanup(drop, f.fail), id)
	case ir.MapPanic:
		vt := f.ctype(types.Under(mt).Elem)
		return fmt.Sprintf("({ %s _mk = %s; %s *_mv = gbc_mmut_%s(%s, &_mk); if (__builtin_expect(!_mv, 0)) { gbc_raise_mapkey(); %s; } _mv; })", kt, f.operand(r.Key), vt, id, m, f.fail)
	}
	return fmt.Sprintf("({ %s _mk = %s; gbc_mget_%s(%s, &_mk); })", kt, f.operand(r.Key), id, m)
}

// mapEntry emits a reference to the key or value of entry r.Index.
func (f *fgen) mapEntry(r *ir.MapEntry, dst *types.Type) string {
	mt := f.fn.PlaceType(r.Map)
	ent := f.mapEnt(mt)
	field := "v"
	if r.Key {
		field = "k"
	}
	lv := fmt.Sprintf("((%s *)(%s).ents)[%s].%s", ent, f.place(r.Map), f.operand(r.Index), field)
	if types.IsIfaceRef(dst) {
		return lv // a borrowed interface is a copy of the pair
	}
	return "(&" + lv + ")"
}

func (f *fgen) mapInsert(s *ir.MapInsert, pre string) {
	mt := f.fn.PlaceType(s.Map)
	id := f.mapFns(mt)
	u := types.Under(mt)
	drop := ""
	if types.NeedsDrop(u.Key) {
		drop += fmt.Sprintf("%s(&_k); ", f.dropFn(u.Key))
	}
	if types.NeedsDrop(u.Elem) {
		drop += fmt.Sprintf("%s(&_v); ", f.dropFn(u.Elem))
	}
	fmt.Fprintf(f.b, "\t{ %sgbc_map *_mm = &%s; %s _k = %s; %s _v = %s; if (__builtin_expect(!_mm->idx, 0)) { gbc_raise_nilmap(); %s } gbc_mput_%s(_mm, _k, _v); }\n",
		pre, f.place(s.Map), f.ctype(u.Key), f.operand(s.Key), f.ctype(u.Elem), f.operand(s.Val), withCleanup(drop, f.fail), id)
}

func (f *fgen) mapDelete(s *ir.MapDelete) {
	mt := f.fn.PlaceType(s.Map)
	id := f.mapFns(mt)
	fmt.Fprintf(f.b, "\t{ %s _k = %s; gbc_mdel_%s(&%s, &_k); }\n", f.ctype(types.Under(mt).Key), f.operand(s.Key), id, f.place(s.Map))
}
