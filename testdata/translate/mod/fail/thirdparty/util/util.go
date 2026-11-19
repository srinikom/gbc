// Package util imports a third-party module: rejected at the import in
// whichever package it occurs (0031 decision 8).
package util

import "github.com/google/uuid" // CANNOT "import \"github.com/google/uuid\": not a standard or local package"

func ID() string { return uuid.NewString() }
