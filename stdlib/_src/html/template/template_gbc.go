//go:build gbc

// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package template

import (
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	texttemplate "text/template"
	"unicode/utf8"

	"internal/tmpltree"
)

// Go's template.go over GBC's text/template (M81,
// docs/design/0080-html-template-expvar-suffixarray.md decisions 5 (B)
// and 6): a Template is one owned set, not a handle into a shared name
// space (the New method, Lookup and Templates are not provided). The set
// (the text/template set, the escaping status of its templates and the
// escaper) lives in an rwmutex: Execute and ExecuteTemplate escape the
// named template under the write lock the first time (Go: under the name
// space's mutex) and execute it under a read lock, so goroutines execute
// one set concurrently. Parse, Delims, Option and the ParseFiles family
// consume the template and return it, as GBC's text/template does.

// Template is a specialized Template from "text/template" that produces a safe
// HTML document fragment.
type Template struct {
	ns rwmutex[nameSpace]
}

// nameSpace is the data structure shared by all templates in an association
// (GBC: the set itself).
type nameSpace struct {
	text    *texttemplate.Template
	escaped bool
	// status: the templates escaping was attempted for (Go's escapeErr:
	// err nil for escapeOK)
	status []escStatus
	esc    escaper
}

// escStatus is the escaping result of the template name.
type escStatus struct {
	name string
	err  *Error
}

// escFuncs is the set's escaping functions, installed in the text/template
// set (tmpltree.Escaper; Go: Funcs(funcMap)).
type escFuncs struct{}

// Escapes reports whether name is one of the escaping functions.
func (x ref[escFuncs]) Escapes(name ref[string]) bool {
	return escFuncOf(name) != escNone
}

// Escape passes argument i of n of a call of the escaping function name.
func (x ref[escFuncs]) Escape(name ref[string], arg ref[any], i, n int, st mut[tmpltree.EscapeState]) {
	es := escState{out: take(st.Out), n: st.N, last: st.Last}
	escapeArg(escFuncOf(name), arg, i, n, mut(es))
	st.Out = take(es.out)
	st.N = es.n
	st.Last = es.last
}

// New allocates a new HTML template with the given name.
func New(name ref[string]) *Template {
	return &Template{ns: rwmutex(nameSpace{text: texttemplate.New(name), esc: makeEscaper(&"")})}
}

// Must is a helper that wraps a call to a function returning (*Template, error)
// and panics if the error is non-nil. It is intended for use in variable initializations
// such as
//
//	var t = template.Must(template.New("name").Parse("html"))
func Must(t *Template, err error) *Template {
	if err != nil {
		panic(err)
	}
	return t
}

// box returns the template moved into a new box.
func (t Template) box() *Template {
	b := &Template{}
	*b = t
	return b
}

// Name returns the name of the template.
func (t ref[Template]) Name() string {
	g := t.ns.RLock()
	return g.text.Name()
}

// Option sets options for the template. Options are described by
// strings, either a simple string or "key=value". There can be at
// most one equals sign in an option string. If the option string
// is unrecognized or otherwise invalid, Option panics.
//
// GBC: consumes the template and returns it.
func (t Template) Option(opt ...string) *Template {
	t.option(opt[:])
	return t.box()
}

func (t mut[Template]) option(opt view[string]) {
	g := t.ns.Lock()
	tt := take(g.text)
	g.text = tt.Option(clone(opt)...)
}

// Delims sets the action delimiters to the specified strings, to be used in
// subsequent calls to Parse, ParseFiles, or ParseGlob. GBC: consumes the
// template and returns it.
func (t Template) Delims(left, right ref[string]) *Template {
	t.delims(left, right)
	return t.box()
}

func (t mut[Template]) delims(left, right ref[string]) {
	g := t.ns.Lock()
	tt := take(g.text)
	g.text = tt.Delims(left, right)
}

// checkCanParse checks whether it is OK to parse templates.
// If not, it returns an error.
func (g ref[nameSpace]) checkCanParse() error {
	if g.escaped {
		return errors.New("html/template: cannot Parse after Execute")
	}
	return nil
}

// Parse parses text as a template body for t.
// Named template definitions ({{define ...}} or {{block ...}} statements) in text
// define additional templates associated with t and are removed from the
// definition of t itself.
//
// Templates can be redefined in successive calls to Parse,
// before the first use of [Template.Execute] on t or any associated template.
// A template definition with a body containing only white space and comments
// is considered empty and will not replace an existing template's body.
//
// GBC: consumes the template and returns it (nil on an error).
func (t Template) Parse(text ref[string]) (*Template, error) {
	if err := t.parse(text); err != nil {
		return nil, err
	}
	return t.box(), nil
}

func (t mut[Template]) parse(text ref[string]) error {
	g := t.ns.Lock()
	if err := g.checkCanParse(); err != nil {
		return err
	}
	tt := take(g.text)
	nt, err := tt.Parse(text)
	if err != nil {
		return err
	}
	g.text = nt
	return nil
}

// ParseFiles creates a new Template and parses the template definitions from
// the named files. The returned template's name will have the (base) name and
// (parsed) contents of the first file. There must be at least one file.
// If an error occurs, parsing stops and the returned [*Template] is nil.
func ParseFiles(filenames ...string) (*Template, error) {
	t := Template{ns: rwmutex(nameSpace{esc: makeEscaper(&"")})}
	if err := t.parseFiles(false, filenames[:]); err != nil {
		return nil, err
	}
	return t.box(), nil
}

// ParseFiles parses the named files and associates the resulting templates with
// t. If an error occurs, parsing stops and the returned template is nil;
// otherwise it is t. There must be at least one file. GBC: consumes the
// template and returns it.
func (t Template) ParseFiles(filenames ...string) (*Template, error) {
	if err := t.parseFiles(true, filenames[:]); err != nil {
		return nil, err
	}
	return t.box(), nil
}

// parseFiles is the helper for the method and function. named: t has
// its name (Go's t != nil).
func (t mut[Template]) parseFiles(named bool, filenames view[string]) error {
	g := t.ns.Lock()
	if err := g.checkCanParse(); err != nil {
		return err
	}
	if len(filenames) == 0 {
		return errors.New("html/template: no files named in call to ParseFiles")
	}
	if named {
		tt := take(g.text)
		nt, err := tt.ParseFiles(clone(filenames)...)
		if err != nil {
			return err
		}
		g.text = nt
		return nil
	}
	nt, err := texttemplate.ParseFiles(clone(filenames)...)
	if err != nil {
		return err
	}
	g.text = nt
	return nil
}

// ParseGlob creates a new Template and parses the template definitions from
// the files identified by the pattern. The files are matched according to the
// semantics of filepath.Match, and the pattern must match at least one file.
// The returned template will have the (base) name and (parsed) contents of the
// first file matched by the pattern. ParseGlob is equivalent to calling
// ParseFiles with the list of files matched by the pattern.
func ParseGlob(pattern ref[string]) (*Template, error) {
	t := Template{ns: rwmutex(nameSpace{esc: makeEscaper(&"")})}
	if err := t.parseGlob(false, pattern); err != nil {
		return nil, err
	}
	return t.box(), nil
}

// ParseGlob parses the template definitions in the files identified by the
// pattern and associates the resulting templates with t. GBC: consumes the
// template and returns it (nil on an error).
func (t Template) ParseGlob(pattern ref[string]) (*Template, error) {
	if err := t.parseGlob(true, pattern); err != nil {
		return nil, err
	}
	return t.box(), nil
}

func (t mut[Template]) parseGlob(named bool, pattern ref[string]) error {
	{
		g := t.ns.RLock()
		if err := g.checkCanParse(); err != nil {
			return err
		}
	}
	filenames, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}
	if len(filenames) == 0 {
		return errors.New("html/template: pattern matches no files: " + backquote(pattern))
	}
	return t.parseFiles(named, filenames[:])
}

// backquote is fmt's %#q of a string.
func backquote(s ref[string]) string {
	if canBackquote(s) {
		return "`" + *s + "`"
	}
	return strconv.Quote(s)
}

// canBackquote is strconv.CanBackquote: s has no control characters
// other than tab, no backquote and no invalid UTF-8 or BOM.
func canBackquote(s ref[string]) bool {
	for i := 0; i < len(s); {
		rest := (*s)[i:]
		r, w := utf8.DecodeRuneInString(&rest)
		i += w
		if w > 1 {
			if r == '\uFEFF' {
				return false
			}
			continue
		}
		if r == utf8.RuneError {
			return false
		}
		if (r < ' ' && r != '\t') || r == '`' || r == 0x7F {
			return false
		}
	}
	return true
}

// ParseFS is like [ParseFiles] or [ParseGlob] but reads from the file system fs
// instead of the host operating system's file system.
// It accepts a list of glob patterns (see [path.Match]).
// (Note that most file names serve as glob patterns matching only themselves.)
func ParseFS(fsys ref[fs.FS], patterns ...string) (*Template, error) {
	t := Template{ns: rwmutex(nameSpace{esc: makeEscaper(&"")})}
	if err := t.parseFS(false, fsys, patterns[:]); err != nil {
		return nil, err
	}
	return t.box(), nil
}

// ParseFS is like [Template.ParseFiles] or [Template.ParseGlob] but reads from the file system fs
// instead of the host operating system's file system. GBC: consumes the
// template and returns it (nil on an error).
func (t Template) ParseFS(fsys ref[fs.FS], patterns ...string) (*Template, error) {
	if err := t.parseFS(true, fsys, patterns[:]); err != nil {
		return nil, err
	}
	return t.box(), nil
}

func (t mut[Template]) parseFS(named bool, fsys ref[fs.FS], patterns view[string]) error {
	g := t.ns.Lock()
	if err := g.checkCanParse(); err != nil {
		return err
	}
	if len(patterns) == 0 {
		return errors.New("html/template: no files named in call to ParseFiles")
	}
	if named {
		tt := take(g.text)
		nt, err := tt.ParseFS(fsys, clone(patterns)...)
		if err != nil {
			return err
		}
		g.text = nt
		return nil
	}
	nt, err := texttemplate.ParseFS(fsys, clone(patterns)...)
	if err != nil {
		return err
	}
	g.text = nt
	return nil
}

// Clone returns a duplicate of the template, including all associated
// templates. The actual representation is not copied, but the name space of
// associated templates is, so further calls to [Template.Parse] in the copy will add
// templates to the copy but not to the original. [Template.Clone] can be used to prepare
// common templates and use them with variant definitions for other templates
// by adding the variants after the clone is made.
//
// It returns an error if t has already been executed.
func (t ref[Template]) Clone() (*Template, error) {
	g := t.ns.Lock()
	if len(g.status) > 0 {
		name := g.text.Name()
		return nil, errors.New("html/template: cannot Clone " + strconv.Quote(&name) + " after it has executed")
	}
	tc, err := g.text.Clone()
	if err != nil {
		return nil, err
	}
	return &Template{ns: rwmutex(nameSpace{text: tc, esc: makeEscaper(&"")})}, nil
}

// DefinedTemplates returns a string listing the defined templates,
// prefixed by the string "; defined templates are: ". If there are none,
// it returns the empty string. Used to generate an error message.
func (t ref[Template]) DefinedTemplates() string {
	g := t.ns.RLock()
	return g.text.DefinedTemplates()
}

// inSet reports whether name is a template of the html/template set (Go's
// t.set[name] != nil): the set's name and the templates parsed into it,
// not the derived ones.
func (g ref[nameSpace]) inSet(name ref[string]) bool {
	if *name == g.text.Name() {
		return true
	}
	ar, _ := g.text.Root(name)
	return ar >= 0 && !g.esc.isDerived(name)
}

// statusOf returns the index of the status of the template name, -1 if
// escaping it was not attempted.
func (g ref[nameSpace]) statusOf(name ref[string]) int {
	for i := range g.status {
		if g.status[i].name == *name {
			return i
		}
	}
	return -1
}

// errorOf returns the escaping error of status i (a copy: Go returns the
// same error again).
func (g ref[nameSpace]) errorOf(i int) error {
	e := clone(g.status[i].err)
	return e
}

// escapeNamed escapes the template name of the set (Go's escapeTemplate
// plus its status updates), with the store lent to the escaper.
func (g mut[nameSpace]) escapeNamed(name ref[string]) error {
	arenas, named := g.text.TakeStore()
	g.esc.arenas = arenas
	g.esc.named = named
	g.esc.setName = g.text.Name()
	err := g.esc.escapeTemplate(name)
	g.text.PutStore(take(g.esc.arenas), take(g.esc.named))
	if err != nil {
		g.status = append(g.status, escStatus{name: clone(*name), err: clone(err)})
		return err
	}
	g.text.SetEscaper(escFuncs{})
	g.status = append(g.status, escStatus{name: clone(*name)})
	return nil
}

// escape escapes all associated templates.
func (t ref[Template]) escape() error {
	g := t.ns.Lock()
	g.escaped = true
	name := g.text.Name()
	if i := g.statusOf(&name); i >= 0 {
		if g.status[i].err != nil {
			return g.errorOf(i)
		}
		return nil
	}
	if _, root := g.text.Root(&name); root < 0 {
		return errors.New("template: " + strconv.Quote(&name) + " is an incomplete or empty template")
	}
	return g.escapeNamed(&name)
}

// Execute applies a parsed template to the specified data object,
// writing the output to wr.
// If an error occurs executing the template or writing its output,
// execution stops, but partial results may already have been written to
// the output writer.
// A template may be executed safely in parallel, although if parallel
// executions share a Writer the output may be interleaved.
func (t ref[Template]) Execute(wr ref[io.Writer], data ref[any]) error {
	if err := t.escape(); err != nil {
		return err
	}
	g := t.ns.RLock()
	return g.text.Execute(wr, data)
}

// ExecuteTemplate applies the template associated with t that has the given
// name to the specified data object and writes the output to wr.
// If an error occurs executing the template or writing its output,
// execution stops, but partial results may already have been written to
// the output writer.
// A template may be executed safely in parallel, although if parallel
// executions share a Writer the output may be interleaved.
func (t ref[Template]) ExecuteTemplate(wr ref[io.Writer], name ref[string], data ref[any]) error {
	if err := t.lookupAndEscapeTemplate(name); err != nil {
		return err
	}
	g := t.ns.RLock()
	return g.text.ExecuteTemplate(wr, name, data)
}

// lookupAndEscapeTemplate guarantees that the template with the given name
// is escaped, or returns an error if it cannot be. It returns the named
// template.
func (t ref[Template]) lookupAndEscapeTemplate(name ref[string]) error {
	g := t.ns.Lock()
	g.escaped = true
	if !g.inSet(name) {
		return errors.New("html/template: " + strconv.Quote(name) + " is undefined")
	}
	i := g.statusOf(name)
	if i >= 0 && g.status[i].err != nil {
		return g.errorOf(i)
	}
	if _, root := g.text.Root(name); root < 0 {
		return errors.New("html/template: " + strconv.Quote(name) + " is an incomplete template")
	}
	if i < 0 {
		return g.escapeNamed(name)
	}
	return nil
}

// FuncMap is the type of the map defining the mapping from names to
// functions (Go: text/template's FuncMap). GBC: Funcs is not provided.
type FuncMap map[string]any

// Funcs adds the elements of the argument map to the template's function map.
//
//gbc:unsupported "html/template's Funcs is not provided by GBC: the executor cannot call function values yet (docs/design/0080-html-template-expvar-suffixarray.md decision 8); compute the values before Execute and pass them in the data"
func (t Template) Funcs(funcMap FuncMap) *Template {
	panic("html/template: Funcs is not provided by GBC")
}

// New allocates a new HTML template associated with the given one
// and with the same delimiters.
//
//gbc:unsupported "the New method of html/template.Template is not provided by GBC (one owned set, 0080 decision 5 (B): templates of a set are not separate handles); parse every definition into the set with Parse or ParseFiles, and execute one with ExecuteTemplate"
func (t ref[Template]) New(name ref[string]) *Template {
	panic("html/template: the New method is not provided by GBC")
}

// Lookup returns the template with the given name that is associated with t,
// or nil if there is no such template.
//
//gbc:unsupported "html/template's Lookup is not provided by GBC (one owned set, 0080 decision 5 (B): templates of a set are not separate handles); execute a template of the set with ExecuteTemplate, or list them with DefinedTemplates"
func (t ref[Template]) Lookup(name ref[string]) *Template {
	panic("html/template: Lookup is not provided by GBC")
}

// Templates returns a slice of the templates associated with t, including t
// itself.
//
//gbc:unsupported "html/template's Templates is not provided by GBC (one owned set, 0080 decision 5 (B): templates of a set are not separate handles); list them with DefinedTemplates and execute one with ExecuteTemplate"
func (t ref[Template]) Templates() []*Template {
	panic("html/template: Templates is not provided by GBC")
}

// AddParseTree creates a new template with the name and parse tree
// and associates it with t.
//
//gbc:unsupported "html/template's AddParseTree is not provided by GBC: text/template/parse's trees are not (0080 decision 7); parse the template's text with Parse"
func (t Template) AddParseTree(name ref[string], tree any) (*Template, error) {
	panic("html/template: AddParseTree is not provided by GBC")
}
