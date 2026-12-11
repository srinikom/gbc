// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package template

import (
	"fmt"
	"reflect"
)

// GBC (M81, docs/design/0080-html-template-expvar-suffixarray.md decision
// 7): Go's funcMap (escape.go) maps the escaper names to functions of
// ...any that text/template calls through reflect. GBC's executor passes
// a call's arguments one at a time (internal/tmpltree's Escaper), each
// borrowed for the call: escapeArg formats them as Go's stringify,
// evalArgs and jsValEscaper do, and the escaping functions themselves
// take the stringified text and its content type.

// filterFailsafe is an innocuous word that is emitted in place of unsafe values
// by sanitizer functions. It is not a keyword in any programming language,
// contains no special characters, is not empty, and when it appears in output
// it is distinct enough that a developer can find the source of the problem
// via a search engine.
const filterFailsafe = "ZgotmplZ"

// escFunc is one of the functions of Go's funcMap.
type escFunc int

const (
	escNone escFunc = iota
	escAttr
	escComment
	escCSS
	escCSSValue
	escHTMLName
	escHTML
	escJSRegexp
	escJSStr
	escJSTmplLit
	escJSVal
	escNospace
	escRCDATA
	escSrcset
	escURL
	escURLFilter
	escURLNorm
	escEvalArgs
)

// escFuncOf returns the function of Go's funcMap named name (escNone
// for none).
func escFuncOf(name string) escFunc {
	switch name {
	case "_html_template_attrescaper":
		return escAttr
	case "_html_template_commentescaper":
		return escComment
	case "_html_template_cssescaper":
		return escCSS
	case "_html_template_cssvaluefilter":
		return escCSSValue
	case "_html_template_htmlnamefilter":
		return escHTMLName
	case "_html_template_htmlescaper":
		return escHTML
	case "_html_template_jsregexpescaper":
		return escJSRegexp
	case "_html_template_jsstrescaper":
		return escJSStr
	case "_html_template_jstmpllitescaper":
		return escJSTmplLit
	case "_html_template_jsvalescaper":
		return escJSVal
	case "_html_template_nospaceescaper":
		return escNospace
	case "_html_template_rcdataescaper":
		return escRCDATA
	case "_html_template_srcsetescaper":
		return escSrcset
	case "_html_template_urlescaper":
		return escURL
	case "_html_template_urlfilter":
		return escURLFilter
	case "_html_template_urlnormalizer":
		return escURLNorm
	case "_eval_args_":
		return escEvalArgs
	}
	return escNone
}

// escapeString applies the escaping function f to the stringified
// arguments s of content type t.
func escapeString(f escFunc, s string, t contentType) string {
	switch f {
	case escAttr:
		return attrEscaper(s, t)
	case escComment:
		return commentEscaper(s, t)
	case escCSS:
		return cssEscaper(s, t)
	case escCSSValue:
		return cssValueFilter(s, t)
	case escHTMLName:
		return htmlNameFilter(s, t)
	case escHTML:
		return htmlEscaper(s, t)
	case escJSRegexp:
		return jsRegexpEscaper(s, t)
	case escJSStr:
		return jsStrEscaper(s, t)
	case escJSTmplLit:
		return jsTmplLitEscaper(s, t)
	case escJSVal:
		return jsValEscaperString(s)
	case escNospace:
		return htmlNospaceEscaper(s, t)
	case escRCDATA:
		return rcdataEscaper(s, t)
	case escSrcset:
		return srcsetFilterAndEscaper(s, t)
	case escURL:
		return urlEscaper(s, t)
	case escURLFilter:
		return urlFilter(s, t)
	case escURLNorm:
		return urlNormalizer(s, t)
	}
	return s
}

// escState is the state of one call while its arguments are passed.
type escState struct {
	out  string // the text so far; the call's result after the last argument
	n    int    // the operands of Go's fmt.Sprint formatted so far
	last bool   // the previous operand was a string (fmt.Sprint's spacing)
}

// escapeArg passes argument a, i of n (n > 0), of a call of f, with
// st zero before the first argument; after the last argument st.out is
// what Go's f(args...) returns.
//
//gbc:param a=ref
func escapeArg(f escFunc, a any, i, n int, st *escState) {
	switch {
	case f == escComment:
		// Go's commentEscaper does not look at its arguments
		st.out = commentEscaper("", contentTypePlain)
		return
	case n == 1 && f == escEvalArgs:
		if s, ok := a.(string); ok {
			st.out = s
			return
		}
		sprintArg(indirectToStringerOrError(a), st)
		return
	case n == 1 && f == escJSVal:
		st.out = jsValEscaper1(a)
		return
	case n == 1:
		s, t := stringify1(a)
		st.out = escapeString(f, s, t)
		return
	case f == escEvalArgs:
		sprintArg(indirectToStringerOrError(a), st)
	case f == escJSVal:
		sprintArg(indirectToJSONMarshaler(a), st)
	case a != nil:
		// Go's stringify skips untyped nil arguments (issue 25875)
		sprintArg(indirectToStringerOrError(a), st)
	}
	if i == n-1 && f != escEvalArgs {
		st.out = escapeString(f, st.out, contentTypePlain)
	}
}

// sprintArg appends operand v of fmt.Sprint to st.out, with Go's
// spacing: a space between two operands when neither is a string.
func sprintArg(v reflect.Value, st *escState) {
	isString := v.IsValid() && v.Kind() == reflect.String
	if st.n > 0 && !isString && !st.last {
		st.out += " "
	}
	if v.IsValid() {
		st.out += fmt.Sprint(v.Interface())
	} else {
		st.out += "<nil>"
	}
	st.n++
	st.last = isString
}

// delimEnds maps each delim to a string of characters that terminate it.
var delimEnds = [...]string{
	delimDoubleQuote: `"`,
	delimSingleQuote: "'",
	// Determined empirically by running the below in various browsers.
	// var div = document.createElement("DIV");
	// for (var i = 0; i < 0x10000; ++i) {
	//   div.innerHTML = "<span title=x" + String.fromCharCode(i) + "-bar>";
	//   if (div.getElementsByTagName("SPAN")[0].title.indexOf("bar") < 0)
	//     document.write("<p>U+" + i.toString(16));
	// }
	delimSpaceOrTagEnd: " \t\n\f\r>",
}
