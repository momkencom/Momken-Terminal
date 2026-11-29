package hosts

import "testing"

func TestValidateHostInput(t *testing.T) {
	valid := HostInput{Name: "prod", Hostname: "10.0.0.1", Port: 22, Username: "deploy", AuthType: "private_key", Credential: "PRIVATE KEY"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid host rejected: %v", err)
	}
}

func TestValidateHostRejectsInvalidPort(t *testing.T) {
	input := HostInput{Name: "prod", Hostname: "10.0.0.1", Port: 70000, Username: "deploy", AuthType: "agent"}
	if err := input.Validate(); err == nil {
		t.Fatal("expected invalid port error")
	}
}

func TestValidateHostRequiresCredentialForPasswordAuth(t *testing.T) {
	input := HostInput{Name: "prod", Hostname: "10.0.0.1", Port: 22, Username: "deploy", AuthType: "password"}
	if err := input.Validate(); err == nil {
		t.Fatal("expected missing credential error")
	}
}
