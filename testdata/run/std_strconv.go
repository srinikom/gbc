// strconv and errors.Is on NumError (docs/design/0014-stdlib.md); see TestStdDifferentialStrconv.
package main

import (
	"errors"
	"fmt"
	"strconv"
)

func main() {
	n, err := strconv.Atoi(&"42")
	fmt.Println(n, err)
	n, err = strconv.Atoi(&"4x2")
	fmt.Println(n, err, errors.Is(&err, &strconv.ErrSyntax))
	i, err := strconv.ParseInt(&"-0x_1F", 0, 64)
	fmt.Println(i, err)
	i, err = strconv.ParseInt(&"300", 10, 8)
	fmt.Println(i, err, errors.Is(&err, &strconv.ErrRange))
	u, err := strconv.ParseUint(&"7", 1, 64)
	fmt.Println(u, err)
	f, err := strconv.ParseFloat(&"1_000.5e-1", 64)
	fmt.Println(f, err)
	f, err = strconv.ParseFloat(&"1e400", 64)
	fmt.Println(f, err)
	f, err = strconv.ParseFloat(&"0x1.8p1", 64)
	fmt.Println(f, err, strconv.FormatFloat(3.0, 'b', -1, 64), strconv.FormatFloat(1e21, 'f', -1, 64), strconv.FormatFloat(0.000012345, 'g', -1, 64), strconv.FormatFloat(1.5, 'e', 3, 64), strconv.FormatFloat(0.1, 'f', -1, 32))
	fmt.Println(strconv.Itoa(-1234), strconv.FormatInt(-255, 16), strconv.FormatUint(1<<64-1, 2), strconv.Quote(&"hi\n\xff"), strconv.QuoteRune('☺'))
	s, err := strconv.Unquote(&`"a\tb☺\x41"`)
	fmt.Println(s, err)
	b, err := strconv.ParseBool(&"maybe")
	fmt.Println(b, err)
	var ne error = &strconv.NumError{Func: "X", Num: "y", Err: strconv.ErrRange}
	fmt.Println(ne)
}
