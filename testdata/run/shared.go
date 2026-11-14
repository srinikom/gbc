package main

// Shared ownership (docs/design/0012-shared-ownership.md): rc handles
// share one value, clone adds a handle, the last handle destroys the
// value; weak handles do not keep it alive and break cycles; cell[T]
// gives checked mutation of shared values; read-only access through rc.

import "fmt"

type Res struct{ name string }

func (r mut[Res]) Drop() { fmt.Println("  destroy", r.name) }

type Config struct {
	env   string
	limit int
}

func (c ref[Config]) String() string { return fmt.Sprint(c.env, "(", c.limit, ")") }

type Service struct {
	id  int
	cfg rc[Config]
}

// A tree with strong child links and weak parent links: no cycle.
type Node struct {
	name     string
	children []rc[cell[Node]]
	parent   weak[cell[Node]]
	tag      Res
}

func newNode(name string) rc[cell[Node]] {
	return rc(cell(Node{name: name, tag: Res{"tag:" + name}}))
}

func addChild(parent ref[rc[cell[Node]]], child rc[cell[Node]]) {
	child.BorrowMut().parent = weak(parent)
	g := parent.BorrowMut()
	g.children = append(g.children, child)
}

func path(n rc[cell[Node]]) string {
	g := n.Borrow()
	p, ok := g.parent.Upgrade()
	if !ok {
		return clone(g.name)
	}
	return path(p) + "/" + g.name
}

func sharedConfig() {
	fmt.Println("shared config:")
	cfg := rc(Config{"prod", 10})
	svcs := []Service{}
	for i := 0; i < 3; i++ {
		svcs = append(svcs, Service{i, clone(cfg)})
	}
	for i := range svcs {
		s := &svcs[i]
		fmt.Println(" ", s.id, s.cfg.String(), s.cfg.limit)
	}
	copyCfg := clone(*cfg) // deep copy of the value
	copyCfg.limit = 99
	fmt.Println("  copy:", copyCfg.limit, "shared:", cfg.limit)
}

func lastHandle() {
	fmt.Println("last handle:")
	a := rc(Res{"r1"})
	b := clone(a)
	w := weak(a)
	consume(a)
	_, ok := w.Upgrade()
	fmt.Println("  after first handle: alive", ok)
	consume(b)
	_, ok = w.Upgrade()
	fmt.Println("  after last handle: alive", ok)
}

func consume(r rc[Res]) { fmt.Println("  consume", r.name) }

func tree() {
	fmt.Println("tree:")
	root := newNode("root")
	usr := newNode("usr")
	bin := newNode("bin")
	addChild(&root, clone(usr))
	addChild(&usr, clone(bin))
	fmt.Println(" ", path(clone(bin)))
	fmt.Println("  children of root:", len(root.Borrow().children))
	// our handles go in reverse order; bin and usr are still held by
	// their parents, so only root's last handle destroys anything: its
	// fields in order, children (usr, then its child bin) before its tag
}

func counters() {
	fmt.Println("cell counters:")
	hits := rc(cell(map[string]int{}))
	a, b := clone(hits), clone(hits)
	a.BorrowMut()["x"]++
	b.BorrowMut()["x"]++
	b.BorrowMut()["y"] = 5
	g := hits.Borrow()
	fmt.Println(" ", g["x"], g["y"], len(*g))
	g.Release()
	*hits.BorrowMut() = map[string]int{}
	fmt.Println("  cleared:", len(*hits.Borrow()))
}

func main() {
	sharedConfig()
	lastHandle()
	tree()
	counters()
	var none rc[Config]
	fmt.Println("nil handle:", none == nil)
	none = rc(Config{"dev", 1})
	fmt.Println("set:", none != nil, none.env)
}
