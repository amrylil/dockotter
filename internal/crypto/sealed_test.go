package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func TestSealAndOpen(t *testing.T) {
	plain := []byte("the whole panel")
	sealed, err := Seal(plain, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, plain) {
		t.Fatal("the plaintext is readable")
	}
	if got, err := Open(sealed, "correct horse battery"); err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("open: %q %v", got, err)
	}

	if _, err := Open(sealed, "correct horse batterx"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong password: %v", err)
	}
	for name, i := range map[string]int{"salt": len(sealedHeader), "ciphertext": len(sealed) - 1} {
		changed := bytes.Clone(sealed)
		changed[i] ^= 1
		if _, err := Open(changed, "correct horse battery"); !errors.Is(err, ErrWrongPassword) {
			t.Errorf("changed %s: %v", name, err)
		}
	}
	for _, n := range []int{len(sealedHeader), len(sealedHeader) + sealedSaltSize + 3} {
		if _, err := Open(sealed[:n], "correct horse battery"); !errors.Is(err, ErrWrongPassword) {
			t.Errorf("cut to %d bytes: %v", n, err)
		}
	}
	if _, err := Open([]byte("SQLite format 3"), "x"); !errors.Is(err, ErrNotSealed) {
		t.Errorf("another file: %v", err)
	}
}
