package terminal

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"

	"golang.org/x/crypto/ssh"
)

func diagnosticKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return signer.PublicKey()
}

func TestHostKeyDiagnosticState(t *testing.T) {
	trusted := diagnosticKey(t)
	changed := diagnosticKey(t)
	cases := []struct {
		name      string
		pinned    []byte
		presented ssh.PublicKey
		want      string
	}{
		{name: "missing pin", presented: trusted, want: "untrusted"},
		{name: "matching pin", pinned: trusted.Marshal(), presented: trusted, want: "trusted"},
		{name: "changed key", pinned: trusted.Marshal(), presented: changed, want: "changed"},
		{name: "missing presented key", pinned: trusted.Marshal(), want: "unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HostKeyDiagnosticState(tc.pinned, tc.presented); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
