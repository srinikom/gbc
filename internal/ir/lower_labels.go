package ir

import (
	"go/ast"
	"go/token"
)

// Labels and goto (M16, docs/design/0018-labels.md). The checker enforces
// Go's rules: a label's statement list encloses every goto to it, and a
// forward goto skips no variable declaration. So the scopes at the label
// are a prefix of the scopes at the goto; a jump destroys the locals of
// the deeper scopes, and (going backward) the locals the label's own scope
// gained since the label.

func (b *builder) label(name string) *labelInfo {
	li := b.labels[name]
	if li == nil {
		li = &labelInfo{block: b.newBlock()}
		b.labels[name] = li
	}
	return li
}

func (b *builder) scopeChain() []scopeMark {
	ch := make([]scopeMark, len(b.scopes))
	for i, sc := range b.scopes {
		ch[i] = scopeMark{sc, len(sc.locals)}
	}
	return ch
}

func (b *builder) labeledStmt(s *ast.LabeledStmt) {
	inner := s.Stmt
	if s.Label.Name != "_" {
		li := b.label(s.Label.Name)
		b.gotoBlock(li.block)
		li.defined = true
		li.chain = b.scopeChain()
		for _, g := range li.pending {
			b.jump(g.tramp, g.chain, g.lowered, li, g.pos)
		}
		li.pending = nil
		b.cur = li.block
		switch inner.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			b.labelOf[inner] = s.Label.Name
		}
	}
	b.stmt(inner)
}

func (b *builder) gotoStmt(s *ast.BranchStmt) {
	li := b.label(s.Label.Name)
	if li.defined {
		b.ensureBlock()
		from := b.cur
		b.cur = nil
		b.jump(from, b.scopeChain(), len(b.lowered), li, s.Pos())
		return
	}
	tramp := b.newBlock()
	b.gotoBlock(tramp)
	li.pending = append(li.pending, pendingGoto{tramp: tramp, chain: b.scopeChain(), lowered: len(b.lowered), pos: s.Pos()})
}

// jump emits, into block from, the cleanup for leaving the scopes in
// chain for the label's scopes, and the jump. lowered is the number of
// deferred calls registered at the goto (for the unwind target of
// destructors that panic).
func (b *builder) jump(from *Block, chain []scopeMark, lowered int, li *labelInfo, pos token.Pos) {
	saveLowered := b.lowered
	b.lowered = b.lowered[:lowered]
	b.cur = from
	d := len(li.chain) - 1
	for i := len(chain) - 1; i > d; i-- {
		b.cleanupLocals(chain[i].sc.locals[:chain[i].n], pos)
	}
	if d >= 0 && chain[d].n > li.chain[d].n {
		b.cleanupLocals(chain[d].sc.locals[li.chain[d].n:chain[d].n], pos)
	}
	b.terminate(&Goto{Target: li.block.ID})
	b.lowered = saveLowered
}
