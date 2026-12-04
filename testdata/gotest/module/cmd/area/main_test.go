package main

import "testing"

func TestAreaMain(t *testing.T) {
	if area(2, 3) != 6 {
		t.Error("area(2, 3) != 6")
	}
}
