// gocompat
// encoding/xml (M42 T7): Marshal, MarshalIndent and Unmarshal round
// trip a struct with attributes, parent chains, an XMLName and slices of
// boxes; Unmarshal writes into the value lent by &x and appends to its
// slices.
package main

import (
	"encoding/xml"
	"fmt"
)

type Plant struct {
	XMLName xml.Name `xml:"plant"`
	Id      int      `xml:"id,attr"`
	Name    string   `xml:"name"`
	Origin  []string `xml:"origin"`
}

type Nesting struct {
	XMLName xml.Name `xml:"nesting"`
	Plants  []*Plant `xml:"parent>child>plant"`
}

func main() {
	coffee := &Plant{Id: 27, Name: "Coffee", Origin: []string{"Ethiopia", "Brazil"}}
	out, err := xml.MarshalIndent(coffee, " ", "  ")
	fmt.Println(string(out), err)
	fmt.Print(xml.Header)

	var p Plant
	if err := xml.Unmarshal(out, &p); err != nil {
		panic(err)
	}
	fmt.Println(p.XMLName.Local, p.Id, p.Name, p.Origin)

	tomato := &Plant{Id: 81, Name: "Tomato", Origin: []string{"Mexico", "California"}}
	nesting := &Nesting{Plants: []*Plant{coffee, tomato}}
	out, err = xml.Marshal(nesting)
	fmt.Println(string(out), err)

	var n Nesting
	if err := xml.Unmarshal(out, &n); err != nil {
		panic(err)
	}
	if err := xml.Unmarshal(out, &n); err != nil {
		panic(err)
	}
	for _, pl := range n.Plants {
		fmt.Println(pl.Id, pl.Name, pl.Origin)
	}
	fmt.Println(xml.Unmarshal([]byte("<plant><name>x</plant>"), &p))
}
