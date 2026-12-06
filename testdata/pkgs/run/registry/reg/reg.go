// Package reg holds registries its importers fill from their init
// functions (docs/design/0059-package-init-order.md decision 6): the
// translator infers //gbc:registry for each, GBC checks that they are
// written only during package initialization and read only after main
// starts.
package reg

import "sort"

// Format is a registered image format (image.RegisterFormat's shape).
type Format struct {
	Name, Magic string
}

var formats []Format

// RegisterFormat appends to a slice registry.
func RegisterFormat(name, magic string) {
	formats = append(formats, Format{name, magic})
}

// Hash identifies a registered hash (crypto.RegisterHash's shape).
type Hash int

const (
	SHA1 Hash = 1 + iota
	SHA256
	maxHash
)

var hashSizes = make([]int, maxHash)

// RegisterHash stores into a fixed-size slice registry.
func RegisterHash(h Hash, size int) {
	if h <= 0 || h >= maxHash {
		panic("reg: RegisterHash of unknown hash")
	}
	hashSizes[h] = size
}

// Available reports whether h was registered.
func (h Hash) Available() bool { return h > 0 && h < maxHash && hashSizes[h] != 0 }

// Size of the registered hash.
func (h Hash) Size() int { return hashSizes[h] }

var drivers = make(map[string]string)

// Register adds a driver (database/sql.Register's shape, without its
// mutex): a duplicate panics.
func Register(name, driver string) {
	if _, dup := drivers[name]; dup {
		panic("reg: Register called twice for driver " + name)
	}
	drivers[name] = driver
}

// Drivers lists the registered driver names, sorted.
func Drivers() []string {
	var list []string
	for name := range drivers {
		list = append(list, name)
	}
	sort.Strings(list)
	return list
}

// Sniff returns the name of the format whose magic prefixes data.
func Sniff(data string) string {
	for _, f := range formats {
		if len(data) >= len(f.Magic) && data[:len(f.Magic)] == f.Magic {
			return f.Name
		}
	}
	return "unknown"
}

// Count is the number of registered formats.
func Count() int { return len(formats) }
