// A method with an unnamed []byte parameter and two results, the
// shape of io.Reader's Read (golang.org/x/mod/sumdb/note's test
// errSigner): the translator's io.Reader/io.Writer check must not
// crash on the unnamed parameter.
package sign

import "errors"

// Signer signs messages.
type Signer interface {
	Sign(msg []byte) ([]byte, error)
}

// Refuser refuses to sign.
type Refuser struct{}

// Sign never signs.
func (*Refuser) Sign([]byte) ([]byte, error) {
	return nil, errors.New("refused")
}
