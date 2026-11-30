package httpapi

import "testing"

func TestParseProcessListParsesBoundedProcessRows(t *testing.T) {
	input := "  PID  PPID USER     STAT %CPU %MEM COMMAND\n 1234     1 root     S     2.5  1.2 nginx\n 5678  1234 www-data Sl    0.1  0.4 next-server\n"
	got, err := parseProcessList(input)
	if err != nil {
		t.Fatalf("parseProcessList() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d processes, want 2", len(got))
	}
	if got[0].PID != 1234 || got[0].PPID != 1 || got[0].User != "root" || got[0].State != "S" || got[0].CPUPercent != 2.5 || got[0].MemoryPercent != 1.2 || got[0].Command != "nginx" {
		t.Fatalf("unexpected first process: %+v", got[0])
	}
}

func TestParseProcessListRejectsMalformedRows(t *testing.T) {
	if _, err := parseProcessList("1234 root S nope 1.0 nginx\n"); err == nil {
		t.Fatal("expected malformed process row to fail")
	}
	if _, err := parseProcessList("1234 1 root S 2.0 1.0 nginx\n"); err != nil {
		t.Fatalf("headerless valid row should parse: %v", err)
	}
}

func TestParseProcessListPreservesCommandsContainingSpaces(t *testing.T) {
	input := "1919008 1897944 root Sl 11.9 6.6 next-server (v1\n"
	got, err := parseProcessList(input)
	if err != nil {
		t.Fatalf("parseProcessList() error = %v", err)
	}
	if len(got) != 1 || got[0].Command != "next-server (v1" {
		t.Fatalf("command with spaces was not preserved: %+v", got)
	}
}
