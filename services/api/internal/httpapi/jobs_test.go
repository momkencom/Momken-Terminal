package httpapi

import "testing"

func TestValidateWebJobInput(t *testing.T) {
	cases := []struct {
		name, host, command string
		timeout             int
		wantErr             bool
	}{
		{"valid", "host-1", "uptime", 15, false},
		{"missing host", "", "uptime", 15, true},
		{"empty command", "host-1", "  ", 15, true},
		{"oversized command", "host-1", string(make([]byte, (16<<10)+1)), 15, true},
		{"timeout too high", "host-1", "uptime", 61, true},
		{"negative timeout", "host-1", "uptime", -1, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateWebJobInput(tc.host, tc.command, tc.timeout)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateWebJobInput() error = %v, wantErr %t", err, tc.wantErr)
			}
		})
	}
}
