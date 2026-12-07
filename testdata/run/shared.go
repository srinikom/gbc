package main

// Shared ownership (docs/design/0012-shared-ownership.md): //gbc:shared
// types make *T an rc handle that shares one value; copying a pointer
// clones the handle, the last handle destroys the value; //gbc:weak
// pointers do not keep it alive and break cycles; cell[T] gives checked
// mutation of shared values; a //gbc:shared map is shared by its copies.

import "fmt"

// Res is shared (*Res is an rc handle) because watch.r is //gbc:weak.
type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("  destroy", r.name) }

//gbc:shared
type Config struct {
	env   string
	limit int
}

func (c *Config) String() string { return fmt.Sprint(c.env, "(", c.limit, ")") }

type Service struct {
	id  int
	cfg *Config
}

// A tree with strong child links and weak parent links: no cycle.
type Node struct {
	name     string
	children []*Node
	//gbc:weak
	parent *Node
	tag    Res
}

func newNode(name string) *Node {
	return &Node{name: name, tag: Res{"tag:" + name}}
}

func addChild(parent *Node, child *Node) {
	child.parent = parent
	parent.children = append(parent.children, child)
}

func path(n *Node) string {
	p := n.parent
	if p == nil {
		return n.name
	}
	return path(p) + "/" + n.name
}

func sharedConfig() {
	fmt.Println("shared config:")
	cfg := &Config{"prod", 10}
	svcs := []Service{}
	for i := 0; i < 3; i++ {
		svcs = append(svcs, Service{i, cfg})
	}
	for i := range svcs {
		s := &svcs[i]
		fmt.Println(" ", s.id, s.cfg.String(), s.cfg.limit)
	}
	copyCfg := *cfg // deep copy of the value
	copyCfg.limit = 99
	fmt.Println("  copy:", copyCfg.limit, "shared:", cfg.limit)
}

// watch holds a weak pointer: reading it gives nil once the value is gone.
type watch struct {
	//gbc:weak
	r *Res
}

// The locals a and b keep their handles to the end of the function, also
// at their last use (consume gets a clone: *Res is a //gbc:weak target,
// the human's decision 2026-12-06, 0040 T10 amendment), so r1 is
// destroyed when lastHandle returns.
func lastHandle() {
	fmt.Println("last handle:")
	a := &Res{"r1"}
	b := a
	w := watch{r: a}
	consume(a)
	fmt.Println("  after first handle: alive", w.r != nil)
	consume(b)
	fmt.Println("  after last handle: alive", w.r != nil)
}

func consume(r *Res) { fmt.Println("  consume", r.name) }

func tree() {
	fmt.Println("tree:")
	root := newNode("root")
	usr := newNode("usr")
	bin := newNode("bin")
	addChild(root, usr)
	addChild(usr, bin)
	fmt.Println(" ", path(bin))
	fmt.Println("  children of root:", len(root.children))
	// our handles go in reverse order; bin and usr are still held by
	// their parents, so only root's last handle destroys anything: its
	// fields in order, children (usr, then its child bin) before its tag
}

func counters() {
	fmt.Println("cell counters:")
	//gbc:shared
	hits := map[string]int{}
	a, b := hits, hits
	a["x"]++
	b["x"]++
	b["y"] = 5
	fmt.Println(" ", hits["x"], hits["y"], len(hits))
	clear(hits)
	fmt.Println("  cleared:", len(hits))
}

func main() {
	sharedConfig()
	lastHandle()
	tree()
	counters()
	var none *Config
	fmt.Println("nil handle:", none == nil)
	none = &Config{"dev", 1}
	fmt.Println("set:", none != nil, none.env)
}
