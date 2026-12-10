// gocompat

// google/uuid's getHardwareInterface (M99 T2, 0078 decision 2): the
// interfaces cached in a package-level slice on first use, the first
// one with a hardware address of at least 6 bytes (or the one named),
// its name and address returned. uuid calls it with nodeMu held; here
// the mutex is declared just before the cache, the form GBC's globals
// need. The output checks the answer against InterfaceByName rather
// than printing this machine's addresses.
package main

import (
	"bytes"
	"fmt"
	"net"
	"sync"
)

var nodeMu sync.Mutex
var interfaces []net.Interface // cached list of interfaces

func getHardwareInterface(name string) (string, []byte) {
	nodeMu.Lock()
	defer nodeMu.Unlock()
	if interfaces == nil {
		var err error
		interfaces, err = net.Interfaces()
		if err != nil {
			return "", nil
		}
	}
	for _, ifs := range interfaces {
		if len(ifs.HardwareAddr) >= 6 && (name == "" || name == ifs.Name) {
			// uuid returns ifs.HardwareAddr as the []byte result; GBC
			// needs the conversion written out (Go's assignability of a
			// named slice type to []byte is not translated yet) and a
			// copy (the cache keeps the interface's address)
			//gbc:clone
			return ifs.Name, []byte(ifs.HardwareAddr)
		}
	}
	return "", nil
}

func check(label, want string) {
	name, hw := getHardwareInterface(want)
	if name == "" {
		fmt.Println(label, "none", hw == nil)
		return
	}
	ifi, err := net.InterfaceByName(name)
	fmt.Println(label, "found", err, len(hw) >= 6, bytes.Equal(ifi.HardwareAddr, hw), ifi.Name == name, want == "" || want == name)
}

func main() {
	check("first", "")
	check("lo", "lo")
	check("nosuch0", "nosuch0")
	name, _ := getHardwareInterface("")
	if name != "" {
		check("by name", name)
	}
	nodeMu.Lock()
	fmt.Println(len(interfaces) > 0)
	nodeMu.Unlock()
}
