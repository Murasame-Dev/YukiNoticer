package crypto

import (
	"strings"
	"testing"
)

func TestCipherEncryptDecryptAndPlaintextCompat(t *testing.T) {
	c, err := NewCipher("my-super-secret-master-key")
	if err != nil {
		t.Fatal(err)
	}
	if !c.Enabled() {
		t.Fatal("expected cipher enabled")
	}

	enc, err := c.Encrypt("token-12345")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, "enc:v1:") {
		t.Fatalf("expected enc:v1: prefix, got %q", enc)
	}
	// Double-encrypting must be idempotent
	enc2, err := c.Encrypt(enc)
	if err != nil || enc2 != enc {
		t.Fatalf("expected idempotent encrypt, got %q err=%v", enc2, err)
	}

	dec, err := c.Decrypt(enc)
	if err != nil || dec != "token-12345" {
		t.Fatalf("decrypt mismatch: got %q err=%v", dec, err)
	}

	// Legacy plaintext passes through transparently
	plain, err := c.Decrypt("legacy-plain-secret")
	if err != nil || plain != "legacy-plain-secret" {
		t.Fatalf("plaintext passthrough failed: got %q err=%v", plain, err)
	}

	// No-op cipher leaves plaintext untouched
	noop, err := NewCipher("")
	if err != nil || noop.Enabled() {
		t.Fatal("expected noop cipher")
	}
	out, err := noop.Encrypt("abc")
	if err != nil || out != "abc" {
		t.Fatalf("noop encrypt mismatch: %q %v", out, err)
	}
	if _, err := noop.Decrypt(enc); err == nil {
		t.Fatal("expected error decrypting enc:v1: without master key")
	}
}
