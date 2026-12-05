// gocompat
// encoding/json encoding (M42 T4, docs/design/0038-type-descriptors.md
// amendment): Marshal borrows its argument and walks it with the
// read-only reflect; struct tags (rename, omitempty, omitzero, string,
// "-"), embedded structs, maps with sorted keys, []byte as base64,
// Marshaler and TextMarshaler, MarshalIndent and an Encoder on
// os.Stdout.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type Address struct {
	Street string `json:"street"`
	City   string `json:"city,omitempty"`
}

type Meta struct {
	Created string `json:"created"`
	Version int    `json:"version,string"`
}

type Level int

func (l Level) MarshalText() ([]byte, error) {
	return []byte(strings.Repeat("*", int(l))), nil
}

type Money struct{ Cents int64 }

func (m Money) MarshalJSON() ([]byte, error) {
	return []byte(fmt.Sprintf(`"%d.%02d"`, m.Cents/100, m.Cents%100)), nil
}

type Person struct {
	Meta
	Name     string           `json:"name"`
	Age      int              `json:"age,omitempty"`
	Email    string           `json:"-"`
	Home     *Address         `json:"home,omitempty"`
	Work     *Address         `json:"work,omitempty"`
	Tags     []string         `json:"tags"`
	Scores   map[string]int   `json:"scores"`
	Rank     Level            `json:"rank"`
	ByLevel  map[Level]string `json:"by_level,omitempty"`
	Balance  Money            `json:"balance"`
	Avatar   []byte           `json:"avatar"`
	Extra    any              `json:"extra"`
	Friends  []Person         `json:"friends,omitempty"`
	internal int
}

func main() {
	p := Person{
		Meta:    Meta{Created: "2026-12-05", Version: 3},
		Name:    "Ada <admin>",
		Email:   "ada@example.com",
		Home:    &Address{Street: "1 Main St", City: "Springfield"},
		Tags:    []string{"math", "engines"},
		Scores:  map[string]int{"zeta": 1, "alpha": 2, "mid": 3},
		Rank:    3,
		ByLevel: map[Level]string{1: "low", 2: "mid"},
		Balance: Money{12345},
		Avatar:  []byte{0xde, 0xad, 0xbe, 0xef},
		Extra:   map[string]any{"pi": 3.14159, "ok": true},
		Friends: []Person{{Name: "Bob", Age: 40, Rank: 1}},
	}
	b, err := json.Marshal(p)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(string(b))

	b, err = json.MarshalIndent(p.Home, "", "  ")
	fmt.Println(string(b), err)

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	enc.Encode(p.Scores)
	enc.SetIndent("", "")
	enc.SetEscapeHTML(false)
	enc.Encode(p.Name)

	_, err = json.Marshal(map[string]float64{"bad": p.Balance.ratio()})
	fmt.Println(err)
}

// ratio is NaN: Marshal reports it.
func (m Money) ratio() float64 {
	zero := float64(m.Cents - m.Cents)
	return zero / zero
}
