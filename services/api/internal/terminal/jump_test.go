package terminal

import "testing"

func jump(id string) HostConfig {
	return HostConfig{ID: id, Hostname: id + ".example.test", Port: 22, Username: "operator", AuthType: "password", Credential: "test", TrustedHostKey: []byte("pinned")}
}

func TestValidateJumpChain(t *testing.T) {
	tests := []struct {
		name    string
		target  HostConfig
		wantErr bool
	}{
		{"direct connection", HostConfig{ID: "target"}, false},
		{"one bastion", HostConfig{ID: "target", JumpHosts: []HostConfig{jump("bastion")}}, false},
		{"three hops", HostConfig{ID: "target", JumpHosts: []HostConfig{jump("one"), jump("two"), jump("three")}}, false},
		{"too many hops", HostConfig{ID: "target", JumpHosts: []HostConfig{jump("one"), jump("two"), jump("three"), jump("four")}}, true},
		{"duplicate hop", HostConfig{ID: "target", JumpHosts: []HostConfig{jump("one"), jump("one")}}, true},
		{"target cannot jump to itself", HostConfig{ID: "target", JumpHosts: []HostConfig{jump("target")}}, true},
		{"incomplete hop", HostConfig{ID: "target", JumpHosts: []HostConfig{{ID: "one", Hostname: "", Port: 22, Username: "ops"}}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateJumpChain(tt.target)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateJumpChain() error=%v wantErr=%v", err, tt.wantErr)
			}
		})
	}
}
