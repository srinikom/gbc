// Uses package config without reaching its //gbc:unsupported functions
// (M48 T16).
package main

import (
	"fmt"

	"example.com/unsupported/config"
)

const text = `
# server settings
host = example.com
port = 8080
`

func main() {
	c := config.Parse(text)
	fmt.Println(c.Len(), c.Get("host", "localhost"), c.Get("port", "80"), c.Get("user", "nobody"))
}
