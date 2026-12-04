package translate

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"strconv"
)

// Program reachability for the bottom-up driver (M49 T6). Two facts
// are the whole program's, not a package's: which functions of a
// required module's packages are reachable (pruned otherwise, M50 T8)
// and the call chain from main that diagnostics name (M48 T16, M50 T9).
// bottomUp computes them once, from a whole-program type check (no
// inference), and each package's analysis seeds its reachability walks
// with them: a body the program does not reach is not walked, and a
// reached body's chain is the program's.

// programReach records, per reached body (by file and offset), its
// call chain from the program's roots, for the two walks: reachWalk
// (pruning, unsupported uses) and checkUnsupported's.
type programReach struct {
	root        string // the root package's path
	walk, unsup map[string][]string
}

func newProgramReach(root string) *programReach {
	return &programReach{root: root, walk: map[string][]string{}, unsup: map[string][]string{}}
}

// walkChains and unsupChains are nil for a nil programReach.
func (r *programReach) walkChains() map[string][]string {
	if r == nil {
		return nil
	}
	return r.walk
}

func (r *programReach) unsupChains() map[string][]string {
	if r == nil {
		return nil
	}
	return r.unsup
}

// bodyKey identifies a body across translations: its file and offset.
func (t *translator) bodyKey(n ast.Node) string {
	p := t.fset.Position(n.Pos())
	abs, err := filepath.Abs(p.Filename)
	if err != nil {
		abs = p.Filename
	}
	return abs + ":" + strconv.Itoa(p.Offset)
}

// progReach reports whether the program reaches r's body, setting r's
// chain to the program's; always true without program reachability.
func (t *translator) progReach(chains map[string][]string, r *reachNode) bool {
	if t.opts.reach == nil || r.body == nil {
		return true
	}
	c := chains[t.bodyKey(r.body)]
	if c == nil {
		return false
	}
	r.full = c
	return true
}

// recordReach records r's chain when computing program reachability.
func (t *translator) recordReach(chains map[string][]string, r *reachNode) {
	if chains == nil || r.body == nil {
		return
	}
	if k := t.bodyKey(r.body); chains[k] == nil {
		chains[k] = r.chain()
	}
}

// isProgRoot reports whether p is the program's root package, whose
// names diagnostics leave unqualified.
func (t *translator) isProgRoot(p *types.Package) bool {
	if t.opts.reach != nil {
		return p != nil && p.Path() == t.opts.reach.root
	}
	return p == t.pkg
}
