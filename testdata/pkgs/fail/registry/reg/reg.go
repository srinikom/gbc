// Package reg is a registry its importers fill from their init
// functions (docs/design/0059-package-init-order.md): the translator
// infers //gbc:registry; a read during package initialization and a
// write after main starts are rejected at the Go positions.
package reg

var formats []string

func Register(name string) {
	formats = append(formats, name)
}

// Count is read by png's init: during initialization.
func Count() int { return len(formats) } // ERROR mutability "registry formats is read by reg.Count, which may run during package initialization (before every registration is done): an init function of package example.com/registry/png calls reg.Count"

// Names is read only after main starts.
func Names() []string {
	var out []string
	for _, f := range formats {
		out = append(out, f)
	}
	return out
}
