package terminal

import "testing"

func TestValidateTunnelConfig(t *testing.T) {
	tests := []struct {
		name    string
		cfg     TunnelConfig
		wantErr bool
	}{
		{"local valid", TunnelConfig{Type: "local", ListenHost: "127.0.0.1", ListenPort: 8080, TargetHost: "127.0.0.1", TargetPort: 5432}, false},
		{"dynamic valid", TunnelConfig{Type: "dynamic", ListenHost: "127.0.0.1", ListenPort: 1080}, false},
		{"remote loopback", TunnelConfig{Type: "remote", ListenHost: "127.0.0.1", ListenPort: 9000, TargetHost: "127.0.0.1", TargetPort: 3000}, false},
		{"remote public requires approval", TunnelConfig{Type: "remote", ListenHost: "0.0.0.0", ListenPort: 9000, TargetHost: "127.0.0.1", TargetPort: 3000}, true},
		{"remote private bind requires approval", TunnelConfig{Type: "remote", ListenHost: "192.168.1.5", ListenPort: 9000, TargetHost: "127.0.0.1", TargetPort: 3000}, true},
		{"local must stay loopback", TunnelConfig{Type: "local", ListenHost: "0.0.0.0", ListenPort: 8080, TargetHost: "localhost", TargetPort: 80}, true},
		{"invalid port", TunnelConfig{Type: "local", ListenHost: "127.0.0.1", ListenPort: 65536, TargetHost: "localhost", TargetPort: 80}, true},
		{"missing target", TunnelConfig{Type: "local", ListenHost: "127.0.0.1", ListenPort: 8080, TargetPort: 80}, true},
		{"unsupported type", TunnelConfig{Type: "udp", ListenHost: "127.0.0.1", ListenPort: 8080}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateTunnelConfig(tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateTunnelConfig() error=%v wantErr=%v", err, tt.wantErr)
			}
		})
	}
}

func TestRemoteWildcardRequiresExplicitApproval(t *testing.T) {
	cfg := TunnelConfig{Type: "remote", ListenHost: "0.0.0.0", ListenPort: 9000, TargetHost: "localhost", TargetPort: 80, AllowPublicBind: true}
	if err := ValidateTunnelConfig(cfg); err != nil {
		t.Fatalf("explicitly approved public bind should validate: %v", err)
	}
}
