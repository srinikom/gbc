//go:build !gbc

// Selected only without the gbc tag (the Go twin of which_gbc.go).
package main

func which() string { return "go" }
