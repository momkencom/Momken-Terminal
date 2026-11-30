package httpapi

import "testing"

func TestParseDockerContainersParsesTabularRows(t *testing.T) {
	input := "ID\tIMAGE\tNAMES\tSTATUS\tPORTS\nabc123\tpostgres:16\tmomken-terminal-postgres\tUp 2 hours\t127.0.0.1:5432->5432/tcp\ndef456\tcaddy:2\tmomken-terminal-caddy\tUp 2 hours\t80/tcp, 443/tcp\n"
	got, err := parseDockerContainers(input)
	if err != nil {
		t.Fatalf("parseDockerContainers() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d containers, want 2", len(got))
	}
	if got[0].ID != "abc123" || got[0].Image != "postgres:16" || got[0].Name != "momken-terminal-postgres" || got[0].Status != "Up 2 hours" || got[0].Ports != "127.0.0.1:5432->5432/tcp" {
		t.Fatalf("unexpected container: %+v", got[0])
	}
}

func TestParseDockerContainersRejectsMalformedRows(t *testing.T) {
	if _, err := parseDockerContainers("bad\trow\n"); err == nil {
		t.Fatal("expected malformed row to fail")
	}
}
