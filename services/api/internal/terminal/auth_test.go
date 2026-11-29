package terminal

import (
	"testing"
)

func TestSSHAuthRejectsMissingCredentials(t *testing.T) {
	if _, _, err := sshAuth(HostConfig{AuthType: "password"}); err == nil {
		t.Fatal("expected missing password to be rejected")
	}
	if _, _, err := sshAuth(HostConfig{AuthType: "private_key"}); err == nil {
		t.Fatal("expected missing private key to be rejected")
	}
}

func TestSSHAuthRejectsUnsupportedMethod(t *testing.T) {
	if _, _, err := sshAuth(HostConfig{AuthType: "keyboard-interactive"}); err == nil {
		t.Fatal("expected unsupported authentication method to be rejected")
	}
}

func TestSSHAuthRequiresServerAgentSocket(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	if _, _, err := sshAuth(HostConfig{AuthType: "agent"}); err == nil {
		t.Fatal("expected missing SSH agent socket to be rejected")
	}
}
