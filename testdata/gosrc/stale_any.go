package main

// //gbc:any (M59, 0045 decision 9): on an unexported declaration whose T
// is never strengthened to copyable it is stale; on an exported one it
// is the API's constraint and never stale (TestStaleAny).

import "fmt"

//gbc:any T
func id[T any](x T) T { return x }

// Keep is exported API: its constraint stays any whatever the body.
//
//gbc:any T
func Keep[T any](x T) T { return x }

func main() {
	fmt.Println(id(1), Keep("k"))
}
