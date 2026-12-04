// Package util imports a module go.mod requires but go.sum does not
// verify: rejected at the import (M50 T1: gbc resolves modules offline).
package util

import "github.com/google/uuid" // CANNOT "import \"github.com/google/uuid\": cannot resolve the module: missing go.sum entry for module providing package github.com/google/uuid (imported by example.com/tp/util) (gbc resolves modules offline: run go mod download)"

func ID() string { return uuid.NewString() }
