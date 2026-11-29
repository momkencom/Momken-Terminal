package sshconfig

import (
	"strings"
	"testing"
)

func TestParseAliasesAndProxyJump(t *testing.T) {
	input := `Host *
  User ubuntu
  Port 22
Host prod-api
  HostName 10.20.0.8
  Port 2222
  IdentityFile ~/.ssh/prod_ed25519
  ProxyJump bastion
Host bastion
  HostName bastion.example.com
  User ops
`
	entries, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d entries", len(entries))
	}
	if entries[0].Alias != "prod-api" || entries[0].Hostname != "10.20.0.8" || entries[0].Port != 2222 || entries[0].Username != "ubuntu" || entries[0].IdentityFile != "~/.ssh/prod_ed25519" || len(entries[0].ProxyJump) != 1 || entries[0].ProxyJump[0] != "bastion" {
		t.Fatalf("unexpected target: %#v", entries[0])
	}
	if entries[1].Hostname != "bastion.example.com" || entries[1].Username != "ops" {
		t.Fatalf("unexpected bastion: %#v", entries[1])
	}
}

func TestParseRejectsUnsafeAndUnsupportedDirectives(t *testing.T) {
	for _, input := range []string{"Host x\n ProxyCommand nc %h %p", "Host x\n Include ~/.ssh/other", "Host *.example.com\n HostName x"} {
		if _, err := Parse(input); err == nil {
			t.Errorf("expected rejection for %q", input)
		}
	}
}

func TestParseIgnoresCommentsAndSupportsQuotedValues(t *testing.T) {
	entries, err := Parse("# header\nHost app\n HostName \"app.internal\" # target\n User \"deploy user\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Hostname != "app.internal" || entries[0].Username != "deploy user" {
		t.Fatalf("unexpected parse: %#v", entries)
	}
}

func TestRenderRoundTripsSafeConfig(t *testing.T) {
	input := []Entry{{Alias: "bastion", Hostname: "bastion.example.com", Port: 22, Username: "ops"}, {Alias: "app", Hostname: "10.0.0.8", Port: 2222, Username: "ubuntu", ProxyJump: []string{"bastion"}}}
	rendered, err := Render(input)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(rendered)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed) != 2 || parsed[1].ProxyJump[0] != "bastion" || parsed[1].Port != 2222 {
		t.Fatalf("round trip mismatch: %#v", parsed)
	}
}

func TestParseSupportsMultiHopProxyJumpAliases(t *testing.T) {
	input := "Host outer\n HostName outer.example\n User ops\nHost inner\n HostName 10.0.0.1\n User ops\nHost app\n HostName 10.0.0.2\n User ubuntu\n ProxyJump outer,inner\n"
	entries, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(entries[2].ProxyJump); got != 2 || entries[2].ProxyJump[0] != "outer" || entries[2].ProxyJump[1] != "inner" {
		t.Fatalf("unexpected chain: %#v", entries[2].ProxyJump)
	}
}

func TestParseRejectsCyclesAndUnknownJumpAliases(t *testing.T) {
	cases := []string{
		"Host a\n HostName a.example\n User ops\n ProxyJump b\nHost b\n HostName b.example\n User ops\n ProxyJump a\n",
		"Host a\n HostName a.example\n User ops\n ProxyJump missing\n",
	}
	for _, input := range cases {
		if _, err := Parse(input); err == nil {
			t.Errorf("expected invalid chain rejection for %q", input)
		}
	}
}

func TestParseEnforcesConfigSizeLimit(t *testing.T) {
	input := strings.Repeat("#", MaxConfigBytes+1)
	if _, err := Parse(input); err == nil {
		t.Fatal("expected oversized config to be rejected")
	}
}

func TestParsePreservesQuotedIdentityFilePath(t *testing.T) {
	entries, err := Parse("Host backup\n HostName backup.example\n User ops\n IdentityFile \"~/.ssh/backup key\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if entries[0].IdentityFile != "~/.ssh/backup key" {
		t.Fatalf("IdentityFile=%q", entries[0].IdentityFile)
	}
}
