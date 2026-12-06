// Package gif registers itself from an initializer and an init.
package gif

import "example.com/registry/reg"

var registered = register()

func register() bool {
	reg.RegisterFormat("gif", "GIF8")
	return true
}

func init() {
	reg.RegisterHash(reg.SHA1, 20)
	reg.Register("gifdb", "gif driver")
}

// Registered reports whether the initializer ran.
func Registered() bool { return registered }
