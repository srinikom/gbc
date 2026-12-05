// gocompat
// Sentinel re-exports (docs/design/0043-translator-corpus-gaps.md
// decision 8): a package-level error initialized with another sentinel,
// of this package (also one declared later) or an imported one, keeps
// the source's identity.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

var ErrShort = ErrBase // its source is declared below

var ErrBase = errors.New("base")

var ErrEOF = io.EOF

var ErrMissing = fs.ErrNotExist

var ErrAgain = ErrShort // a re-export of a re-export

var ErrWrapped = fmt.Errorf("wrapped: %w", ErrShort)

func read(n int) error {
	switch n {
	case 0:
		return ErrEOF
	case 1:
		return fmt.Errorf("read %d: %w", n, ErrBase)
	case 2:
		return ErrMissing
	}
	return nil
}

func main() {
	fmt.Println(ErrShort == ErrBase, ErrAgain == ErrBase, ErrEOF == io.EOF, ErrMissing == fs.ErrNotExist, ErrMissing == os.ErrNotExist)
	fmt.Println(ErrShort, ErrAgain, ErrEOF, ErrMissing, ErrWrapped)
	for n := 0; n < 4; n++ {
		err := read(n)
		fmt.Println(n, err, err == io.EOF, errors.Is(err, ErrShort), errors.Is(err, os.ErrNotExist), errors.Is(err, ErrAgain))
	}
	fmt.Println(errors.Is(ErrWrapped, ErrBase), errors.Is(ErrWrapped, ErrAgain))
}
