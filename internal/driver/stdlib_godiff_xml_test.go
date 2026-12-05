package driver_test

import "testing"

// TestStdDifferentialXML: GBC's encoding/xml (M42 T7) against Go's,
// under -leakcheck. "marshal": Marshal and MarshalIndent (with and
// without a prefix) of a struct with every tag form (attr, chardata,
// cdata, innerxml, comment, omitempty, "-", a>b parent chains, name
// spaces on elements and attributes, the xml name space), an embedded
// struct and an embedded box (set and nil), boxes, slices, arrays, an
// any field, TextMarshaler elements and attributes, a dynamic XMLName,
// a generic type, values outside a struct, escaping, and the errors
// (unsupported type, "--" in a comment, an invalid tag, conflicting
// paths). "unmarshal": Unmarshal of the same tag forms with entities,
// CDATA, a DOCTYPE, comments, ",any" and ",any,attr" fields, unknown
// elements skipped, slices appended to across calls, created boxes,
// an embedded box, TextUnmarshaler, innerxml with \r\n, name spaces
// (default and prefixed, xml.Name fields), numbers out of range, and
// every syntax error the tokenizer reports.
// Left out (docs/limitations.md): Marshal of a nil pointer variable
// (the translator lends the pointee), the Marshaler/Unmarshaler
// interfaces, Encoder and Decoder.
func TestStdDifferentialXML(t *testing.T) {
	t.Run("marshal", func(t *testing.T) { goDiffRun(t, xmlMarshal) })
	t.Run("unmarshal", func(t *testing.T) { goDiffRun(t, xmlUnmarshal) })
}

const xmlMarshal = `package main

import (
	"encoding/xml"
	"fmt"
	"os"
	"strings"
)

type Celsius float64

func (c Celsius) MarshalText() ([]byte, error) {
	return []byte(fmt.Sprintf("%.1fC", float64(c))), nil
}

type Addr struct {
	City  string ` + "`" + `xml:"city"` + "`" + `
	Zip   string ` + "`" + `xml:"zip,attr,omitempty"` + "`" + `
	Lines []string ` + "`" + `xml:"line"` + "`" + `
}

type Base struct {
	ID   int    ` + "`" + `xml:"id,attr"` + "`" + `
	Kind string ` + "`" + `xml:"kind"` + "`" + `
}

type Extra struct {
	Note string ` + "`" + `xml:"note"` + "`" + `
}

type Person struct {
	XMLName  xml.Name ` + "`" + `xml:"urn:people person"` + "`" + `
	Base
	*Extra
	Name     string   ` + "`" + `xml:"name"` + "`" + `
	Nick     string   ` + "`" + `xml:"nick,omitempty"` + "`" + `
	Age      int8     ` + "`" + `xml:"age"` + "`" + `
	Height   float64  ` + "`" + `xml:"height"` + "`" + `
	Score    uint32   ` + "`" + `xml:"score"` + "`" + `
	Active   bool     ` + "`" + `xml:"active"` + "`" + `
	Emails   []string ` + "`" + `xml:"contact>email"` + "`" + `
	Phone    string   ` + "`" + `xml:"contact>phone"` + "`" + `
	Home     *Addr    ` + "`" + `xml:"home"` + "`" + `
	Work     *Addr    ` + "`" + `xml:"work"` + "`" + `
	Temp     Celsius  ` + "`" + `xml:"temp"` + "`" + `
	TempAttr Celsius  ` + "`" + `xml:"t,attr"` + "`" + `
	Raw      []byte   ` + "`" + `xml:"raw"` + "`" + `
	Comment  string   ` + "`" + `xml:",comment"` + "`" + `
	Lang     string   ` + "`" + `xml:"http://www.w3.org/XML/1998/namespace lang,attr"` + "`" + `
	Ref      string   ` + "`" + `xml:"http://example.com/ns/ref ref,attr"` + "`" + `
	Hidden   string   ` + "`" + `xml:"-"` + "`" + `
	private  int
}

type Text struct {
	XMLName xml.Name ` + "`" + `xml:"text"` + "`" + `
	Lang    string   ` + "`" + `xml:"lang,attr"` + "`" + `
	Body    string   ` + "`" + `xml:",chardata"` + "`" + `
}

type CData struct {
	Body string ` + "`" + `xml:",cdata"` + "`" + `
}

type Inner struct {
	XMLName xml.Name
	Inner   string ` + "`" + `xml:",innerxml"` + "`" + `
}

type Number int

type Items struct {
	N   []Number ` + "`" + `xml:"n"` + "`" + `
	Arr [2]int   ` + "`" + `xml:"a"` + "`" + `
	Any any      ` + "`" + `xml:"any"` + "`" + `
	Ptr *int     ` + "`" + `xml:"ptr"` + "`" + `
	Nil *int     ` + "`" + `xml:"nil"` + "`" + `
}

type Bad struct {
	M map[string]int ` + "`" + `xml:"m"` + "`" + `
}

type BadComment struct {
	C string ` + "`" + `xml:",comment"` + "`" + `
}

type BadTag struct {
	X string ` + "`" + `xml:"x,attr,chardata"` + "`" + `
}

type Conflict struct {
	A string ` + "`" + `xml:"a>b"` + "`" + `
	B string ` + "`" + `xml:"a"` + "`" + `
}

type DynName struct {
	XMLName xml.Name
	V       int ` + "`" + `xml:"v"` + "`" + `
}

type Generic[T any] struct {
	V T ` + "`" + `xml:"v"` + "`" + `
}

func show(b []byte, err error) {
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(string(b))
}

func main() {
	p := &Person{
		Base:     Base{ID: 7, Kind: "admin"},
		Extra:    &Extra{Note: "a <note> & \"quotes\""},
		Name:     "Ada\tLovelace\n",
		Age:      36,
		Height:   1.65,
		Score:    4000000000,
		Active:   true,
		Emails:   []string{"ada@example.com", "al@example.org"},
		Phone:    "555",
		Home:     &Addr{City: "London", Zip: "N1", Lines: []string{"1 St", "Flat 2"}},
		Temp:     36.6,
		TempAttr: -4.25,
		Raw:      []byte("bytes&more"),
		Comment:  " a comment- ",
		Lang:     "en",
		Ref:      "r1",
		Hidden:   "no",
		private:  3,
	}
	show(xml.Marshal(p))
	show(xml.MarshalIndent(p, "", "  "))
	show(xml.MarshalIndent(p, "> ", "\t"))

	p.Extra = nil
	p.Emails = nil
	p.Home = nil
	show(xml.Marshal(p))

	show(xml.Marshal(&Text{Lang: "fr", Body: "bonjour <monde> & 'amis'"}))
	show(xml.Marshal(CData{Body: "x ]]> y <z>"}))
	show(xml.Marshal(CData{}))
	show(xml.Marshal(Inner{XMLName: xml.Name{Local: "wrap"}, Inner: "<b>bold</b>"}))
	show(xml.Marshal(DynName{XMLName: xml.Name{Space: "urn:x", Local: "dyn"}, V: 1}))
	show(xml.Marshal(DynName{V: 2}))
	n := new(int)
	*n = 42
	show(xml.Marshal(Items{N: []Number{1, 2, 3}, Arr: [2]int{4, 5}, Any: "str", Ptr: n}))
	show(xml.MarshalIndent(Items{Any: Text{Body: "t"}}, "", " "))
	show(xml.Marshal(Generic[int]{V: 9}))
	show(xml.Marshal("plain"))
	show(xml.Marshal(17))
	show(xml.Marshal([]int{1, 2}))
	show(xml.Marshal(Bad{M: map[string]int{"a": 1}}))
	show(xml.Marshal(BadComment{C: "a--b"}))
	show(xml.Marshal(BadTag{X: "x"}))
	show(xml.Marshal(Conflict{A: "a", B: "b"}))
	show(xml.Marshal(map[string]int{}))

	fmt.Println(strings.Repeat("-", 3))
	xml.EscapeText(os.Stdout, []byte("<a href=\"x\">'&'\n\r\t</a>"))
	fmt.Println()
	fmt.Print(xml.Header)
}
`

const xmlUnmarshal = `package main

import (
	"encoding/xml"
	"fmt"
	"strings"
)

type Level int

func (l *Level) UnmarshalText(b []byte) error {
	switch string(b) {
	case "low":
		*l = 1
	case "high":
		*l = 2
	default:
		return fmt.Errorf("bad level %q", string(b))
	}
	return nil
}

type Addr struct {
	City  string   ` + "`" + `xml:"city"` + "`" + `
	Zip   string   ` + "`" + `xml:"zip,attr"` + "`" + `
	Lines []string ` + "`" + `xml:"line"` + "`" + `
}

type Base struct {
	ID   int    ` + "`" + `xml:"id,attr"` + "`" + `
	Kind string ` + "`" + `xml:"kind"` + "`" + `
}

type Extra struct {
	Note string ` + "`" + `xml:"note"` + "`" + `
}

type Person struct {
	XMLName xml.Name ` + "`" + `xml:"person"` + "`" + `
	Base
	*Extra
	Name    string   ` + "`" + `xml:"name"` + "`" + `
	Age     int8     ` + "`" + `xml:"age"` + "`" + `
	Height  float64  ` + "`" + `xml:"height"` + "`" + `
	Score   uint32   ` + "`" + `xml:"score"` + "`" + `
	Active  bool     ` + "`" + `xml:"active"` + "`" + `
	Emails  []string ` + "`" + `xml:"contact>email"` + "`" + `
	Phone   string   ` + "`" + `xml:"contact>phone"` + "`" + `
	Home    *Addr    ` + "`" + `xml:"home"` + "`" + `
	Lvl     Level    ` + "`" + `xml:"level"` + "`" + `
	LvlAttr Level    ` + "`" + `xml:"lvl,attr"` + "`" + `
	Raw     []byte   ` + "`" + `xml:"raw"` + "`" + `
	Comment string   ` + "`" + `xml:",comment"` + "`" + `
	Lang    string   ` + "`" + `xml:"http://www.w3.org/XML/1998/namespace lang,attr"` + "`" + `
	Other   []xml.Attr ` + "`" + `xml:",any,attr"` + "`" + `
	Rest    []Elem   ` + "`" + `xml:",any"` + "`" + `
	Count   *int     ` + "`" + `xml:"count"` + "`" + `
}

type Elem struct {
	XMLName xml.Name
	Attr    xml.Attr ` + "`" + `xml:"k,attr"` + "`" + `
	Text    string   ` + "`" + `xml:",chardata"` + "`" + `
}

type Doc struct {
	XMLName xml.Name
	Lang    string ` + "`" + `xml:"lang,attr"` + "`" + `
	Body    string ` + "`" + `xml:",chardata"` + "`" + `
	Inner   string ` + "`" + `xml:",innerxml"` + "`" + `
}

type Raw struct {
	Inner []byte ` + "`" + `xml:",innerxml"` + "`" + `
	Notes []byte ` + "`" + `xml:",comment"` + "`" + `
}

type NS struct {
	XMLName xml.Name ` + "`" + `xml:"urn:a root"` + "`" + `
	A       string   ` + "`" + `xml:"urn:a item"` + "`" + `
	B       string   ` + "`" + `xml:"urn:b item"` + "`" + `
	N       xml.Name ` + "`" + `xml:"name"` + "`" + `
}

type Nums struct {
	I   int     ` + "`" + `xml:"i"` + "`" + `
	I8  int8    ` + "`" + `xml:"i8"` + "`" + `
	U8  uint8   ` + "`" + `xml:"u8"` + "`" + `
	F   float64 ` + "`" + `xml:"f"` + "`" + `
	B   bool    ` + "`" + `xml:"b"` + "`" + `
	Arr []int   ` + "`" + `xml:"a"` + "`" + `
}

const personXML = ` + "`" + `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE person [ <!ENTITY x "y"> <!-- c --> ]>
<person id=" 7" lvl="high" xml:lang="en" extra="e1" more='m2'>
  <kind>admin</kind>
  <note>a &lt;note&gt; &amp; &#34;q&#34; &#x41;&#66;</note>
  <name>Ada <![CDATA[<Lovelace> & co]]></name>
  <age> 36 </age>
  <height>1.65</height>
  <score>4000000000</score>
  <active>true</active>
  <contact><email>a@x</email><email>b@x</email><phone>555</phone><fax>0</fax></contact>
  <home zip="N1"><city>London</city><line>1 St</line><line>Flat 2</line><ignored><deep/></ignored></home>
  <level>low</level>
  <raw>bytes</raw>
  <!-- first --><!-- second -->
  <unknown k="v">text one</unknown>
  <other>text two</other>
  <count>5</count>
</person>` + "`" + `

func main() {
	var p Person
	err := xml.Unmarshal([]byte(personXML), &p)
	fmt.Println(err)
	fmt.Printf("%v %q %v %q %d %v %d %v\n", p.XMLName, p.Kind, p.ID, p.Name, p.Age, p.Height, p.Score, p.Active)
	if p.Extra != nil {
		fmt.Printf("note %q\n", p.Note)
	}
	fmt.Printf("%q %q %d %d %q %q %q\n", p.Emails, p.Phone, p.Lvl, p.LvlAttr, p.Raw, p.Comment, p.Lang)
	if p.Home != nil {
		fmt.Printf("home %q %q %q\n", p.Home.City, p.Home.Zip, p.Home.Lines)
	}
	for _, a := range p.Other {
		fmt.Printf("attr %v=%q\n", a.Name, a.Value)
	}
	for _, e := range p.Rest {
		fmt.Printf("rest %v %v=%q %q\n", e.XMLName, e.Attr.Name, e.Attr.Value, e.Text)
	}
	if p.Count != nil {
		fmt.Println("count", *p.Count)
	}

	// decoding again appends to slices and keeps other fields
	err = xml.Unmarshal([]byte(` + "`" + `<person><contact><email>c@x</email></contact><home zip="Z"/></person>` + "`" + `), &p)
	fmt.Println(err, p.Emails, p.Name, p.Home.Zip, p.Home.City == "")

	var d Doc
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<doc lang="fr">Hello <b>bold</b> &amp; <i>it</i> world</doc>` + "`" + `), &d))
	fmt.Printf("%v %q %q %q\n", d.XMLName, d.Lang, d.Body, d.Inner)
	fmt.Println(xml.Unmarshal([]byte("<doc>\r\nline1\rline2\r\n</doc>"), &d))
	fmt.Printf("%q %q\n", d.Body, d.Inner)
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<doc/>` + "`" + `), &d))
	fmt.Printf("%q %q\n", d.Body, d.Inner)

	var r Raw
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<r><a x="1">t</a><!--n1--><b/></r>` + "`" + `), &r))
	fmt.Printf("%q %q\n", r.Inner, r.Notes)

	var ns NS
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<root xmlns="urn:a" xmlns:b="urn:b"><item>A</item><b:item>B</b:item><name xmlns="urn:c">n</name></root>` + "`" + `), &ns))
	fmt.Printf("%v %q %q %v\n", ns.XMLName, ns.A, ns.B, ns.N)
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<root xmlns="urn:z"></root>` + "`" + `), &ns))
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<other/>` + "`" + `), &ns))

	var n Nums
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<n><i>-12</i><i8>12</i8><u8>255</u8><f>2.5e3</f><b>1</b><a>1</a><a>2</a><a></a></n>` + "`" + `), &n))
	fmt.Println(n)
	for _, bad := range []string{` + "`" + `<n><i8>300</i8></n>` + "`" + `, ` + "`" + `<n><u8>-1</u8></n>` + "`" + `, ` + "`" + `<n><i>x</i></n>` + "`" + `, ` + "`" + `<n><f>1.2.3</f></n>` + "`" + `, ` + "`" + `<n><b>maybe</b></n>` + "`" + `} {
		var m Nums
		fmt.Println(xml.Unmarshal([]byte(bad), &m))
	}

	var s string
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<s>just <x>skip</x>text</s>` + "`" + `), &s), s)
	var i int
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<i> 42 </i>` + "`" + `), &i), i)
	var ss []string
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<s>one</s>` + "`" + `), &ss), ss)
	var name xml.Name
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<p:tag xmlns:p="urn:p">ignored</p:tag>` + "`" + `), &name), name)
	var m map[string]int
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<m/>` + "`" + `), &m))

	var lv Person
	fmt.Println(xml.Unmarshal([]byte(` + "`" + `<person><level>medium</level></person>` + "`" + `), &lv))

	syntax := []string{
		` + "`" + `` + "`" + `,
		` + "`" + `   ` + "`" + `,
		` + "`" + `<a>` + "`" + `,
		` + "`" + `<a></b>` + "`" + `,
		` + "`" + `</a>` + "`" + `,
		` + "`" + `<a x=1></a>` + "`" + `,
		` + "`" + `<a x></a>` + "`" + `,
		` + "`" + `<a>&bogus;</a>` + "`" + `,
		` + "`" + `<a>&#xZZ;</a>` + "`" + `,
		` + "`" + `<a>&amp</a>` + "`" + `,
		` + "`" + `<a><!- x --></a>` + "`" + `,
		` + "`" + `<a><!-- x -- y --></a>` + "`" + `,
		` + "`" + `<a><![CDATA[x</a>` + "`" + `,
		` + "`" + `<a><![CDAT[x]]></a>` + "`" + `,
		` + "`" + `<a>]]></a>` + "`" + `,
		` + "`" + `<a b="<"></a>` + "`" + `,
		"<a>\xff</a>",
		"<a>\x01</a>",
		` + "`" + `<?xml version="2.0"?><a/>` + "`" + `,
		` + "`" + `<?xml version="1.0" encoding="latin1"?><a/>` + "`" + `,
		` + "`" + `<1a/>` + "`" + `,
		` + "`" + `<a/ >` + "`" + `,
		"<a>\n\n<b></c></a>",
		` + "`" + `<a:b:c/>` + "`" + `,
		` + "`" + `<a></a ` + "`" + `,
		` + "`" + `<a></a x>` + "`" + `,
	}
	for _, in := range syntax {
		var d Doc
		err := xml.Unmarshal([]byte(in), &d)
		fmt.Printf("%q: %v\n", in, err)
	}
	fmt.Println(strings.Repeat("=", 3))
}
`
