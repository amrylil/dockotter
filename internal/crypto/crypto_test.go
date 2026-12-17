package crypto

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func testKey() []byte {
	return bytes.Repeat([]byte{0x42}, 32)
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := testKey()
	cases := []string{
		"",
		"super-secret-value",
		"MULTILINE\nVALUE=with spaces & symbols !@#$%^&*()\n",
		"unicode-🔑-rahasia",
	}

	for _, plain := range cases {
		enc1, err := Encrypt(plain, key)
		if err != nil {
			t.Fatalf("Encrypt(%q) failed: %v", plain, err)
		}
		enc2, err := Encrypt(plain, key)
		if err != nil {
			t.Fatalf("Encrypt(%q) second call failed: %v", plain, err)
		}
		if enc1 == enc2 {
			t.Fatalf("expected unique ciphertext per nonce, got identical output for %q", plain)
		}

		dec, err := Decrypt(enc1, key)
		if err != nil {
			t.Fatalf("Decrypt failed: %v", err)
		}
		if dec != plain {
			t.Fatalf("round-trip mismatch: got %q, want %q", dec, plain)
		}
	}
}

func TestDecryptFailures(t *testing.T) {
	key := testKey()
	wrongKey := bytes.Repeat([]byte{0x24}, 32)

	enc, err := Encrypt("secret-token", key)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	if _, err := Decrypt(enc, wrongKey); err == nil {
		t.Fatal("expected error with wrong key")
	}

	raw, _ := base64.StdEncoding.DecodeString(enc)
	raw[len(raw)-1] ^= 0xff
	tampered := base64.StdEncoding.EncodeToString(raw)
	if _, err := Decrypt(tampered, key); err == nil {
		t.Fatal("expected error with tampered ciphertext")
	}

	if _, err := Decrypt("!!!not-base64!!!", key); err == nil {
		t.Fatal("expected error with invalid base64")
	}

	short := base64.StdEncoding.EncodeToString([]byte("short"))
	if _, err := Decrypt(short, key); err == nil {
		t.Fatal("expected error with truncated ciphertext")
	}

	if _, err := Encrypt("test", []byte("too-short")); err == nil {
		t.Fatal("expected error for invalid encrypt key length")
	}
	if _, err := Decrypt(enc, []byte("too-short")); err == nil {
		t.Fatal("expected error for invalid decrypt key length")
	}
}

func TestMaskSecret(t *testing.T) {
	if got := MaskSecret(""); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
	if got := MaskSecret("abc"); got != "********" {
		t.Fatalf("expected ******** for short secret, got %q", got)
	}
	if got := MaskSecret("ghp_1234567890xyz"); got != "gh****yz" {
		t.Fatalf("unexpected masked secret: got %q", got)
	}
}
