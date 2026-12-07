package httpapi

import "testing"

func TestAgentDownloadTransportSupports200MiB(t *testing.T) {
	if maxAgentDownloadBytes != 200<<20 {
		t.Fatalf("agent download limit = %d bytes; want 200 MiB", maxAgentDownloadBytes)
	}
	if maxAgentResultRequestBodyBytes < 268<<20 {
		t.Fatalf("agent result request limit = %d bytes; want enough for 200 MiB base64", maxAgentResultRequestBodyBytes)
	}
	if maxAgentResultOutputBytes < 268<<20 {
		t.Fatalf("agent result output limit = %d bytes; want enough for 200 MiB base64", maxAgentResultOutputBytes)
	}
}
