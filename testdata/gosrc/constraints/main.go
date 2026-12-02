// Build constraints (0040 decision 5, M47 T2): gbc selects which_gbc.go
// and plat/name_gbc.go (//go:build gbc), go selects their !gbc twins;
// os_linux.go is selected on linux only; ignored.go, main_test.go and
// _hidden.go never are. gbc prints "gbc linux gbc"; go run . prints
// "go linux go".
package main

import (
	"fmt"

	"constraints/plat"
)

func main() { fmt.Println(which(), os(), plat.Name()) }
