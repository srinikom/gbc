package sign

import "testing"

type echo struct{}

func (echo) Sign(msg []byte) ([]byte, error) { return msg, nil }

func TestSign(t *testing.T) {
	if _, err := (&Refuser{}).Sign([]byte("m")); err == nil {
		t.Error("Refuser signed")
	}
	if b, err := (echo{}).Sign([]byte("m")); err != nil || string(b) != "m" {
		t.Errorf("echo: %s", string(b))
	}
}
