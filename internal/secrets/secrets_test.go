package secrets

import (
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "keys", "secret.key")
	b, err := LoadOrCreate(p)
	if err != nil {
		t.Fatal(err)
	}
	s, err := b.Seal("app-password")
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := LoadOrCreate(p) // same key from disk
	got, err := b2.Open(s)
	if err != nil || got != "app-password" {
		t.Fatalf("got %q %v", got, err)
	}
}
