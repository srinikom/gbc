// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package json

// JSON value parser state machine, adapted from Go's encoding/json
// (scanner.go): the step function pointer is a state number dispatched
// by step, and the error is kept as a message and an offset.

import "strconv"

// Valid reports whether data is a valid JSON encoding.
func Valid(data []byte) bool {
	var scan scanner
	return checkValid(data, &scan) == nil
}

// checkValid verifies that data is valid JSON-encoded data.
// checkValid returns nil or a SyntaxError.
func checkValid(data []byte, scan *scanner) error {
	scan.reset()
	for _, c := range data {
		scan.bytes++
		if scan.step(c) == scanError {
			return scan.syntaxError()
		}
	}
	if scan.eof() == scanError {
		return scan.syntaxError()
	}
	return nil
}

// A SyntaxError is a description of a JSON syntax error.
// [Unmarshal] will return a SyntaxError if the JSON can't be parsed.
type SyntaxError struct {
	msg    string // description of error
	Offset int64  // error occurred after reading Offset bytes
}

func (e *SyntaxError) Error() string { return e.msg }

// A scanner is a JSON scanning state machine.
// Callers call scan.reset and then pass bytes in one at a time
// by calling scan.step(c) for each byte.
// The return value, referred to as an opcode, tells the
// caller about significant parsing events like beginning
// and ending literals, objects, and arrays, so that the
// caller can follow along if it wishes.
// The return value scanEnd indicates that a single top-level
// JSON value has been completed, *before* the byte that
// just got passed in.  (The indication must be delayed in order
// to recognize the end of numbers: is 123 a whole value or
// the beginning of 12345e+6?).
type scanner struct {
	// The state of the machine: the transition step calls next.
	state int

	// Reached end of top-level value.
	endTop bool

	// Stack of what we're in the middle of - array values, object keys, object values.
	parseState []int

	// Error that happened, if any.
	failed bool
	errMsg string
	errOff int64

	// total bytes consumed, updated by decoder.Decode (and deliberately
	// not set to zero by scan.reset)
	bytes int64
}

// setErr records a syntax error at the current offset.
func (s *scanner) setErr(msg string) {
	s.failed = true
	s.errMsg = msg
	s.errOff = s.bytes
}

func (s *scanner) syntaxError() error {
	return &SyntaxError{s.errMsg, s.errOff}
}

// These values are returned by the state transition functions
// assigned to scanner.state and the method scanner.eof.
// They give details about the current state of the scan that
// callers might be interested to know about.
// It is okay to ignore the return value of any particular
// call to scanner.state: if one call returns scanError,
// every subsequent call will return scanError too.
const (
	// Continue.
	scanContinue     = iota // uninteresting byte
	scanBeginLiteral        // end implied by next result != scanContinue
	scanBeginObject         // begin object
	scanObjectKey           // just finished object key (string)
	scanObjectValue         // just finished non-last object value
	scanEndObject           // end object (implies scanObjectValue if possible)
	scanBeginArray          // begin array
	scanArrayValue          // just finished array value
	scanEndArray            // end array (implies scanArrayValue if possible)
	scanSkipSpace           // space byte; can skip; known to be last "continue" result

	// Stop.
	scanEnd   // top-level value ended *before* this byte; known to be first "stop" result
	scanError // hit an error, scanner.err.
)

// These values are stored in the parseState stack.
// They give the current state of a composite value
// being scanned. If the parser is inside a nested value
// the parseState describes the nested state, outermost at entry 0.
const (
	parseObjectKey   = iota // parsing object key (before colon)
	parseObjectValue        // parsing object value (after colon)
	parseArrayValue         // parsing array value
)

// This limits the max nesting depth to prevent stack overflow.
// This is permitted by https://tools.ietf.org/html/rfc7159#section-9
const maxNestingDepth = 10000

// The states (Go's state functions).
const (
	sBeginValueOrEmpty = iota
	sBeginValue
	sBeginStringOrEmpty
	sBeginString
	sEndValue
	sEndTop
	sInString
	sInStringEsc
	sInStringEscU
	sInStringEscU1
	sInStringEscU12
	sInStringEscU123
	sNeg
	s1
	s0
	sDot
	sDot0
	sE
	sESign
	sE0
	sT
	sTr
	sTru
	sF
	sFa
	sFal
	sFals
	sN
	sNu
	sNul
	sError
)

// step executes the transition of the current state on byte c.
func (s *scanner) step(c byte) int {
	switch s.state {
	case sBeginValueOrEmpty:
		return s.stateBeginValueOrEmpty(c)
	case sBeginValue:
		return s.stateBeginValue(c)
	case sBeginStringOrEmpty:
		return s.stateBeginStringOrEmpty(c)
	case sBeginString:
		return s.stateBeginString(c)
	case sEndValue:
		return s.stateEndValue(c)
	case sEndTop:
		return s.stateEndTop(c)
	case sInString:
		return s.stateInString(c)
	case sInStringEsc:
		return s.stateInStringEsc(c)
	case sInStringEscU:
		return s.stateInStringEscU(c)
	case sInStringEscU1:
		return s.stateInStringEscU1(c)
	case sInStringEscU12:
		return s.stateInStringEscU12(c)
	case sInStringEscU123:
		return s.stateInStringEscU123(c)
	case sNeg:
		return s.stateNeg(c)
	case s1:
		return s.state1(c)
	case s0:
		return s.state0(c)
	case sDot:
		return s.stateDot(c)
	case sDot0:
		return s.stateDot0(c)
	case sE:
		return s.stateE(c)
	case sESign:
		return s.stateESign(c)
	case sE0:
		return s.stateE0(c)
	case sT:
		return s.stateT(c)
	case sTr:
		return s.stateTr(c)
	case sTru:
		return s.stateTru(c)
	case sF:
		return s.stateF(c)
	case sFa:
		return s.stateFa(c)
	case sFal:
		return s.stateFal(c)
	case sFals:
		return s.stateFals(c)
	case sN:
		return s.stateN(c)
	case sNu:
		return s.stateNu(c)
	case sNul:
		return s.stateNul(c)
	case sError:
		return s.stateError(c)
	}
	panic("json: invalid scanner state")
}

// reset prepares the scanner for use.
// It must be called before calling s.step.
func (s *scanner) reset() {
	s.state = sBeginValue
	s.parseState = s.parseState[0:0]
	s.failed = false
	s.errMsg = ""
	s.endTop = false
}

// eof tells the scanner that the end of input has been reached.
// It returns a scan status just as s.step does.
func (s *scanner) eof() int {
	if s.failed {
		return scanError
	}
	if s.endTop {
		return scanEnd
	}
	s.step(' ')
	if s.endTop {
		return scanEnd
	}
	if !s.failed {
		s.setErr("unexpected end of JSON input")
	}
	return scanError
}

// pushParseState pushes a new parse state newParseState onto the parse stack.
// an error state is returned if maxNestingDepth was exceeded, otherwise successState is returned.
func (s *scanner) pushParseState(c byte, newParseState int, successState int) int {
	s.parseState = append(s.parseState, newParseState)
	if len(s.parseState) <= maxNestingDepth {
		return successState
	}
	return s.error(c, "exceeded max depth")
}

// popParseState pops a parse state (already obtained) off the stack
// and updates the state accordingly.
func (s *scanner) popParseState() {
	n := len(s.parseState) - 1
	s.parseState = s.parseState[0:n]
	if n == 0 {
		s.state = sEndTop
		s.endTop = true
	} else {
		s.state = sEndValue
	}
}

func isSpace(c byte) bool {
	return c <= ' ' && (c == ' ' || c == '\t' || c == '\r' || c == '\n')
}

// stateBeginValueOrEmpty is the state after reading `[`.
func (s *scanner) stateBeginValueOrEmpty(c byte) int {
	if isSpace(c) {
		return scanSkipSpace
	}
	if c == ']' {
		return s.stateEndValue(c)
	}
	return s.stateBeginValue(c)
}

// stateBeginValue is the state at the beginning of the input.
func (s *scanner) stateBeginValue(c byte) int {
	if isSpace(c) {
		return scanSkipSpace
	}
	switch c {
	case '{':
		s.state = sBeginStringOrEmpty
		return s.pushParseState(c, parseObjectKey, scanBeginObject)
	case '[':
		s.state = sBeginValueOrEmpty
		return s.pushParseState(c, parseArrayValue, scanBeginArray)
	case '"':
		s.state = sInString
		return scanBeginLiteral
	case '-':
		s.state = sNeg
		return scanBeginLiteral
	case '0': // beginning of 0.123
		s.state = s0
		return scanBeginLiteral
	case 't': // beginning of true
		s.state = sT
		return scanBeginLiteral
	case 'f': // beginning of false
		s.state = sF
		return scanBeginLiteral
	case 'n': // beginning of null
		s.state = sN
		return scanBeginLiteral
	}
	if '1' <= c && c <= '9' { // beginning of 1234.5
		s.state = s1
		return scanBeginLiteral
	}
	return s.error(c, "looking for beginning of value")
}

// stateBeginStringOrEmpty is the state after reading `{`.
func (s *scanner) stateBeginStringOrEmpty(c byte) int {
	if isSpace(c) {
		return scanSkipSpace
	}
	if c == '}' {
		n := len(s.parseState)
		s.parseState[n-1] = parseObjectValue
		return s.stateEndValue(c)
	}
	return s.stateBeginString(c)
}

// stateBeginString is the state after reading `{"key": value,`.
func (s *scanner) stateBeginString(c byte) int {
	if isSpace(c) {
		return scanSkipSpace
	}
	if c == '"' {
		s.state = sInString
		return scanBeginLiteral
	}
	return s.error(c, "looking for beginning of object key string")
}

// stateEndValue is the state after completing a value,
// such as after reading `{}` or `true` or `["x"`.
func (s *scanner) stateEndValue(c byte) int {
	n := len(s.parseState)
	if n == 0 {
		// Completed top-level before the current byte.
		s.state = sEndTop
		s.endTop = true
		return s.stateEndTop(c)
	}
	if isSpace(c) {
		s.state = sEndValue
		return scanSkipSpace
	}
	ps := s.parseState[n-1]
	switch ps {
	case parseObjectKey:
		if c == ':' {
			s.parseState[n-1] = parseObjectValue
			s.state = sBeginValue
			return scanObjectKey
		}
		return s.error(c, "after object key")
	case parseObjectValue:
		if c == ',' {
			s.parseState[n-1] = parseObjectKey
			s.state = sBeginString
			return scanObjectValue
		}
		if c == '}' {
			s.popParseState()
			return scanEndObject
		}
		return s.error(c, "after object key:value pair")
	case parseArrayValue:
		if c == ',' {
			s.state = sBeginValue
			return scanArrayValue
		}
		if c == ']' {
			s.popParseState()
			return scanEndArray
		}
		return s.error(c, "after array element")
	}
	return s.error(c, "")
}

// stateEndTop is the state after finishing the top-level value,
// such as after reading `{}` or `[1,2,3]`.
// Only space characters should be seen now.
func (s *scanner) stateEndTop(c byte) int {
	if !isSpace(c) {
		// Complain about non-space byte on next call.
		s.error(c, "after top-level value")
	}
	return scanEnd
}

// stateInString is the state after reading `"`.
func (s *scanner) stateInString(c byte) int {
	if c == '"' {
		s.state = sEndValue
		return scanContinue
	}
	if c == '\\' {
		s.state = sInStringEsc
		return scanContinue
	}
	if c < 0x20 {
		return s.error(c, "in string literal")
	}
	return scanContinue
}

// stateInStringEsc is the state after reading `"\` during a quoted string.
func (s *scanner) stateInStringEsc(c byte) int {
	switch c {
	case 'b', 'f', 'n', 'r', 't', '\\', '/', '"':
		s.state = sInString
		return scanContinue
	case 'u':
		s.state = sInStringEscU
		return scanContinue
	}
	return s.error(c, "in string escape code")
}

// stateInStringEscU is the state after reading `"\u` during a quoted string.
func (s *scanner) stateInStringEscU(c byte) int {
	if '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F' {
		s.state = sInStringEscU1
		return scanContinue
	}
	// numbers
	return s.error(c, "in \\u hexadecimal character escape")
}

// stateInStringEscU1 is the state after reading `"\u1` during a quoted string.
func (s *scanner) stateInStringEscU1(c byte) int {
	if '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F' {
		s.state = sInStringEscU12
		return scanContinue
	}
	// numbers
	return s.error(c, "in \\u hexadecimal character escape")
}

// stateInStringEscU12 is the state after reading `"\u12` during a quoted string.
func (s *scanner) stateInStringEscU12(c byte) int {
	if '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F' {
		s.state = sInStringEscU123
		return scanContinue
	}
	// numbers
	return s.error(c, "in \\u hexadecimal character escape")
}

// stateInStringEscU123 is the state after reading `"\u123` during a quoted string.
func (s *scanner) stateInStringEscU123(c byte) int {
	if '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F' {
		s.state = sInString
		return scanContinue
	}
	// numbers
	return s.error(c, "in \\u hexadecimal character escape")
}

// stateNeg is the state after reading `-` during a number.
func (s *scanner) stateNeg(c byte) int {
	if c == '0' {
		s.state = s0
		return scanContinue
	}
	if '1' <= c && c <= '9' {
		s.state = s1
		return scanContinue
	}
	return s.error(c, "in numeric literal")
}

// state1 is the state after reading a non-zero integer during a number,
// such as after reading `1` or `100` but not `0`.
func (s *scanner) state1(c byte) int {
	if '0' <= c && c <= '9' {
		s.state = s1
		return scanContinue
	}
	return s.state0(c)
}

// state0 is the state after reading `0` during a number.
func (s *scanner) state0(c byte) int {
	if c == '.' {
		s.state = sDot
		return scanContinue
	}
	if c == 'e' || c == 'E' {
		s.state = sE
		return scanContinue
	}
	return s.stateEndValue(c)
}

// stateDot is the state after reading the integer and decimal point in a number,
// such as after reading `1.`.
func (s *scanner) stateDot(c byte) int {
	if '0' <= c && c <= '9' {
		s.state = sDot0
		return scanContinue
	}
	return s.error(c, "after decimal point in numeric literal")
}

// stateDot0 is the state after reading the integer, decimal point, and subsequent
// digits of a number, such as after reading `3.14`.
func (s *scanner) stateDot0(c byte) int {
	if '0' <= c && c <= '9' {
		return scanContinue
	}
	if c == 'e' || c == 'E' {
		s.state = sE
		return scanContinue
	}
	return s.stateEndValue(c)
}

// stateE is the state after reading the mantissa and e in a number,
// such as after reading `314e` or `0.314e`.
func (s *scanner) stateE(c byte) int {
	if c == '+' || c == '-' {
		s.state = sESign
		return scanContinue
	}
	return s.stateESign(c)
}

// stateESign is the state after reading the mantissa, e, and sign in a number,
// such as after reading `314e-` or `0.314e+`.
func (s *scanner) stateESign(c byte) int {
	if '0' <= c && c <= '9' {
		s.state = sE0
		return scanContinue
	}
	return s.error(c, "in exponent of numeric literal")
}

// stateE0 is the state after reading the mantissa, e, optional sign,
// and at least one digit of the exponent in a number,
// such as after reading `314e-2` or `0.314e+1` or `3.14e0`.
func (s *scanner) stateE0(c byte) int {
	if '0' <= c && c <= '9' {
		return scanContinue
	}
	return s.stateEndValue(c)
}

// stateT is the state after reading `t`.
func (s *scanner) stateT(c byte) int {
	if c == 'r' {
		s.state = sTr
		return scanContinue
	}
	return s.error(c, "in literal true (expecting 'r')")
}

// stateTr is the state after reading `tr`.
func (s *scanner) stateTr(c byte) int {
	if c == 'u' {
		s.state = sTru
		return scanContinue
	}
	return s.error(c, "in literal true (expecting 'u')")
}

// stateTru is the state after reading `tru`.
func (s *scanner) stateTru(c byte) int {
	if c == 'e' {
		s.state = sEndValue
		return scanContinue
	}
	return s.error(c, "in literal true (expecting 'e')")
}

// stateF is the state after reading `f`.
func (s *scanner) stateF(c byte) int {
	if c == 'a' {
		s.state = sFa
		return scanContinue
	}
	return s.error(c, "in literal false (expecting 'a')")
}

// stateFa is the state after reading `fa`.
func (s *scanner) stateFa(c byte) int {
	if c == 'l' {
		s.state = sFal
		return scanContinue
	}
	return s.error(c, "in literal false (expecting 'l')")
}

// stateFal is the state after reading `fal`.
func (s *scanner) stateFal(c byte) int {
	if c == 's' {
		s.state = sFals
		return scanContinue
	}
	return s.error(c, "in literal false (expecting 's')")
}

// stateFals is the state after reading `fals`.
func (s *scanner) stateFals(c byte) int {
	if c == 'e' {
		s.state = sEndValue
		return scanContinue
	}
	return s.error(c, "in literal false (expecting 'e')")
}

// stateN is the state after reading `n`.
func (s *scanner) stateN(c byte) int {
	if c == 'u' {
		s.state = sNu
		return scanContinue
	}
	return s.error(c, "in literal null (expecting 'u')")
}

// stateNu is the state after reading `nu`.
func (s *scanner) stateNu(c byte) int {
	if c == 'l' {
		s.state = sNul
		return scanContinue
	}
	return s.error(c, "in literal null (expecting 'l')")
}

// stateNul is the state after reading `nul`.
func (s *scanner) stateNul(c byte) int {
	if c == 'l' {
		s.state = sEndValue
		return scanContinue
	}
	return s.error(c, "in literal null (expecting 'l')")
}

// stateError is the state after reaching a syntax error,
// such as after reading `[1}` or `5.1.2`.
func (s *scanner) stateError(c byte) int {
	return scanError
}

// error records an error and switches to the error state.
func (s *scanner) error(c byte, context string) int {
	s.state = sError
	s.setErr("invalid character " + quoteChar(c) + " " + context)
	return scanError
}

// quoteChar formats c as a quoted character literal.
func quoteChar(c byte) string {
	// special cases - different from quoted strings
	if c == '\'' {
		return `'\''`
	}
	if c == '"' {
		return `'"'`
	}

	// use quoted string with different quotation marks
	s := strconv.Quote(string(c))
	return "'" + s[1:len(s)-1] + "'"
}
