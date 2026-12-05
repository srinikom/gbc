package main

// A //gbc:recv own method cannot implement an interface method: an
// interface call borrows its receiver (M57,
// docs/design/0044-consuming-receivers.md decision 3).

import (
	"fmt"
	"strings"
)

type Doc struct{ Body []string }

//gbc:recv own
func (d Doc) String() string { return strings.Join(d.Body, " ") }

type Texter interface{ String() string }

func main() {
	d := Doc{Body: []string{"a"}}
	var s Texter = d // ERROR type "Doc.String consumes its receiver (//gbc:recv own); an interface call borrows it"
	fmt.Println(s.String())
}
