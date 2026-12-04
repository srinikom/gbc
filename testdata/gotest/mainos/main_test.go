package main

import "testing"

func TestOS(t *testing.T) {
	if os() != "linux" {
		t.Error(os())
	}
}
