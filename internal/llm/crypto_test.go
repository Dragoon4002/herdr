package llm

import (
	"bytes"
	"testing"
)

func TestPassphraseCipherRoundTrip(t *testing.T) {
	c := NewPassphraseCipher("correct horse")
	sealed, err := c.Seal([]byte("sk-secret"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("sk-secret")) {
		t.Fatal("plaintext leaked into ciphertext")
	}
	opened, err := c.Open(sealed)
	if err != nil || string(opened) != "sk-secret" {
		t.Fatalf("open = %q, %v", opened, err)
	}
}

func TestPassphraseCipherRejectsWrongPassphrase(t *testing.T) {
	sealed, _ := NewPassphraseCipher("a").Seal([]byte("x"))
	if _, err := NewPassphraseCipher("b").Open(sealed); err == nil {
		t.Fatal("want error with wrong passphrase")
	}
}
