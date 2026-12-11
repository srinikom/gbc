package uuid

// interfaces is declared in another file than nodeMu and written only in
// getHardwareInterface (a lazy cache), called only from setNodeInterface:
// it joins nodeMu's guarded set.

type netIface struct {
	Name         string
	HardwareAddr []byte
}

var interfaces []netIface

func listInterfaces() []netIface {
	return []netIface{{"lo", nil}, {"eth0", []byte{1, 2, 3, 4, 5, 6}}, {"eth1", []byte{6, 5, 4, 3, 2, 1}}}
}

func getHardwareInterface(name string) (string, []byte) {
	if interfaces == nil {
		interfaces = listInterfaces()
	}
	for _, ifs := range interfaces {
		if len(ifs.HardwareAddr) >= 6 && (name == "" || name == ifs.Name) {
			//gbc:clone
			return ifs.Name, ifs.HardwareAddr
		}
	}
	return "", nil
}
