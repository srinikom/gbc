// gocompat
// text/template (M42 T8, 0038 A6): a report with value and pointer
// methods, a (T, error) method, range over a slice and a sorted map,
// define/template, a pipeline, variables, and an execution error with
// Go's text.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"text/template"
)

type Line struct {
	Item  string
	Qty   int
	Price float64
}

func (l Line) Total() float64 { return float64(l.Qty) * l.Price }

type Order struct {
	ID     int
	Lines  []Line
	Notes  map[string]string
	Paid   bool
	Client *Client
}

type Client struct {
	Name string
}

func (c *Client) Upper() string { return strings.ToUpper(c.Name) }

func (o *Order) Sum() (float64, error) {
	s := 0.0
	for _, l := range o.Lines {
		if l.Qty < 0 {
			return 0, errors.New("negative quantity for " + l.Item)
		}
		s += l.Total()
	}
	return s, nil
}

const report = `{{define "line"}}{{printf "%-6s %2d x %5.2f = %6.2f" .Item .Qty .Price .Total}}{{end -}}
Order {{.ID}} for {{.Client.Upper}}{{if not .Paid}} (unpaid){{end}}
{{range $i, $l := .Lines}}{{$i}}: {{template "line" $l}}
{{end -}}
{{with $s := .Sum}}sum {{printf "%.2f" $s}}{{end}}
{{range $k, $v := .Notes}}{{$k}}={{$v | printf "%q"}} {{else}}no notes{{end}}
`

func main() {
	t := template.Must(template.New("report").Parse(report))
	o := Order{ID: 7, Lines: []Line{{"pen", 3, 1.5}, {"ink", 1, 12.25}}, Notes: map[string]string{"z": "last", "a": "first"}, Client: &Client{"ada"}}
	if err := t.Execute(os.Stdout, &o); err != nil {
		fmt.Println("error:", err)
	}
	o.Lines = append(o.Lines, Line{"cap", -1, 0.5})
	o.Paid = true
	o.Notes = nil
	if err := t.Execute(os.Stdout, &o); err != nil {
		fmt.Println()
		fmt.Println("error:", err)
	}
}
