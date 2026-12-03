package codegen

import (
	"fmt"
	"hash/fnv"
	"strings"

	"gbc/internal/ir"
	"gbc/internal/types"
)

// Run-time deferred-call lists (docs/design/0022-defer-loops.md): a
// record is a struct of the call's values, stored in the function's
// gbc_dlist by gbc_dl_push and read back by gbc_dl_pop.

// drecType returns the C record type for values of types ts.
func (g *gen) drecType(ts []*types.Type) string {
	var fields []string
	for i, t := range ts {
		fields = append(fields, fmt.Sprintf("%s a%d;", g.ctype(t), i))
	}
	if len(fields) == 0 {
		fields = []string{"char a_;"}
	}
	body := strings.Join(fields, " ")
	h := fnv.New32a()
	h.Write([]byte(body))
	name := fmt.Sprintf("gbc_drec_%08x", h.Sum32())
	return g.helper(name, func(b *strings.Builder) {
		fmt.Fprintf(b, "typedef struct %s { %s } %s;\n", name, body, name)
	})
}

func (f *fgen) deferPush(s *ir.DeferPush) {
	var ts []*types.Type
	for _, a := range s.Args {
		ts = append(ts, a.Type)
	}
	rt := f.drecType(ts)
	fmt.Fprintf(f.b, "\t{ %s *_r = (%s *)gbc_dl_push(&%s, %d, sizeof(%s));", rt, rt, localName(f.fn, s.List), s.Tag, rt)
	for i, a := range s.Args {
		fmt.Fprintf(f.b, " _r->a%d = %s;", i, f.operand(a))
	}
	f.b.WriteString(" }\n")
}

func (f *fgen) deferPop(s *ir.DeferPop) {
	var ts []*types.Type
	for _, d := range s.Dsts {
		ts = append(ts, f.fn.Locals[d].Type)
	}
	rt := f.drecType(ts)
	fmt.Fprintf(f.b, "\t{ %s *_r = (%s *)gbc_dl_pop(&%s);", rt, rt, localName(f.fn, s.List))
	for i, d := range s.Dsts {
		fmt.Fprintf(f.b, " %s = _r->a%d;", localName(f.fn, d), i)
	}
	f.b.WriteString(" }\n")
}
