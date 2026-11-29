package hosts

import "testing"

func TestVaultKeyHostRequiresKeyIDAndNoInlineCredential(t *testing.T) {
	input := HostInput{Name: "prod", Hostname: "example.test", Port: 22, Username: "ubuntu", AuthType: "vault_key"}
	if err := input.Validate(); err == nil {
		t.Fatal("expected missing key_id to be rejected")
	}
	input.KeyID = "2a0e3f6b-8d5a-4df0-9b31-45c7a8e9d012"
	if err := input.Validate(); err != nil {
		t.Fatalf("valid vault key host rejected: %v", err)
	}
	input.Credential = "unexpected"
	if err := input.Validate(); err == nil {
		t.Fatal("vault key host must not accept inline private key material")
	}
}

func TestOtherAuthMethodsRejectVaultKeyID(t *testing.T) {
	input := HostInput{Name: "prod", Hostname: "example.test", Port: 22, Username: "ubuntu", AuthType: "agent", KeyID: "2a0e3f6b-8d5a-4df0-9b31-45c7a8e9d012"}
	if err := input.Validate(); err == nil {
		t.Fatal("agent auth must not accept vault key id")
	}
}
