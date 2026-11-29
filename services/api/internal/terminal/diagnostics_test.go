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

func TestDiagnosticChainOrdersEveryHopBeforeTarget(t *testing.T) {
	target := HostConfig{ID: "target", Hostname: "private.internal", Port: 22, Username: "root", JumpHosts: []HostConfig{
		{ID: "outer", Hostname: "bastion.example", Port: 2222, Username: "ops"},
		{ID: "inner", Hostname: "10.0.0.5", Port: 22, Username: "ops"},
	}}
	chain, err := DiagnosticChain(target)
	if err != nil {
		t.Fatalf("DiagnosticChain() error=%v", err)
	}
	want := []string{"outer", "inner", "target"}
	if len(chain) != len(want) {
		t.Fatalf("got %d hops, want %d", len(chain), len(want))
	}
	for i, id := range want {
		if chain[i].ID != id {
			t.Fatalf("hop %d = %q, want %q", i, chain[i].ID, id)
		}
	}
}

func TestDiagnosticChainRejectsInvalidChain(t *testing.T) {
	_, err := DiagnosticChain(HostConfig{ID: "target", Hostname: "target.internal", Port: 22, Username: "root", JumpHosts: []HostConfig{{ID: "target", Hostname: "loop.internal", Port: 22, Username: "ops"}}})
	if err == nil {
		t.Fatal("expected cycle to be rejected")
	}
}

func TestDiagnosticChainIncludesDirectTarget(t *testing.T) {
	target := HostConfig{ID: "target", Hostname: "server.example", Port: 22, Username: "root"}
	chain, err := DiagnosticChain(target)
	if err != nil {
		t.Fatalf("DiagnosticChain() error=%v", err)
	}
	if len(chain) != 1 || chain[0].ID != "target" {
		t.Fatalf("unexpected direct chain: %#v", chain)
	}
}
