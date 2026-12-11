package uuid

import "sync"

// google/uuid's node.go, reduced: the defer-first lock regions call
// setNodeInterface, an unexported helper that runs with nodeMu held
// (docs/design/0074-globals-written-after-start.md decision 2, inferred:
// no directive), which calls getHardwareInterface (node_net.go) two calls
// deep; zeroID is never written and stays a read-only global.

var (
	nodeMu sync.Mutex
	ifname string
	nodeID [6]byte
	zeroID [6]byte
	res    *Res
)

func NodeInterface() string {
	defer nodeMu.Unlock()
	nodeMu.Lock()
	return ifname
}

func SetNodeInterface(name string) bool {
	defer nodeMu.Unlock()
	nodeMu.Lock()
	return setNodeInterface(name)
}

func setNodeInterface(name string) bool {
	iname, addr := getHardwareInterface(name)
	if iname != "" && addr != nil {
		ifname = iname
		copy(nodeID[:], addr)
		return true
	}
	if name == "" {
		ifname = "random"
		randomBits(nodeID[:])
		return true
	}
	return false
}

// randomBits is called only by a helper but touches no guarded data: an
// ordinary function
func randomBits(b []byte) {
	for i := range b {
		b[i] = byte(0xa0 + i)
	}
}

func NodeID() [6]byte {
	defer nodeMu.Unlock()
	nodeMu.Lock()
	if nodeID == zeroID {
		setNodeInterface("")
	}
	return nodeID
}

func SetNodeID(id []byte) bool {
	if len(id) < 6 {
		return false
	}
	defer nodeMu.Unlock()
	nodeMu.Lock()
	copy(nodeID[:], id)
	ifname = "user"
	return true
}

// res is replaced by a helper: the old value is dropped once, under the
// lock, on a normal return, an early return and a panic in the helper.

func Attach(name string, early, fail bool) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	nodeMu.Lock()
	defer nodeMu.Unlock()
	return replaceRes(name, early, fail)
}

func replaceRes(name string, early, fail bool) bool {
	res = &Res{name: name}
	if early {
		return false
	}
	if fail {
		panic("attach failed")
	}
	return true
}

func ResName() string {
	nodeMu.Lock()
	defer nodeMu.Unlock()
	if res == nil {
		return "none"
	}
	return res.name
}
