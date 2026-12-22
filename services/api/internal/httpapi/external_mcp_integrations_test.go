package httpapi

import "testing"

func TestValidateExternalMCPEndpoint(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "public HTTPS endpoint", input: "https://mcp.example.com/v1", wantErr: false},
		{name: "HTTPS explicit default port", input: "https://mcp.example.com:443/mcp", wantErr: false},
		{name: "HTTP rejected", input: "http://mcp.example.com/mcp", wantErr: true},
		{name: "IPv4 literal rejected", input: "https://8.8.8.8/mcp", wantErr: true},
		{name: "IPv6 literal rejected", input: "https://[2001:4860:4860::8888]/mcp", wantErr: true},
		{name: "localhost rejected", input: "https://localhost/mcp", wantErr: true},
		{name: "local suffix rejected", input: "https://service.local/mcp", wantErr: true},
		{name: "metadata hostname rejected", input: "https://metadata.google.internal/mcp", wantErr: true},
		{name: "nonstandard port rejected", input: "https://mcp.example.com:8443/mcp", wantErr: true},
		{name: "userinfo rejected", input: "https://user:pass@mcp.example.com/mcp", wantErr: true},
		{name: "query rejected", input: "https://mcp.example.com/mcp?token=secret", wantErr: true},
		{name: "fragment rejected", input: "https://mcp.example.com/mcp#token", wantErr: true},
		{name: "relative URL rejected", input: "/mcp", wantErr: true},
		{name: "empty URL rejected", input: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateExternalMCPEndpoint(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateExternalMCPEndpoint(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if err == nil && got == "" {
				t.Fatal("expected normalized endpoint")
			}
		})
	}
}
