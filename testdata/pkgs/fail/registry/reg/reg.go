// Package reg is a registry its importers fill from their init
// functions (crypto.RegisterHash's shape). reg is initialized before its
// importers, so no initializer can compute formats: the write stays
// rejected (docs/design/0055-set-once-globals.md decision 4; decision
// needed, progress M86 Blockers).
package reg

var formats []string

func Register(name string) {
	formats = append(formats, name) // ERROR translate "package-level variable formats is modified after initialization"
}

func Count() int { return len(formats) }
