package main

import (
	"strings"
	"testing"
)

func TestExecuteReturnsOutputAndExitCode(t *testing.T) {
	got := execute(command{ID: "job-1", Command: "printf hello; exit 7", TimeoutSeconds: 5})
	if got.ID != "job-1" || got.Output != "hello" || got.ExitCode != 7 || got.Error != "" {
		t.Fatalf("unexpected command result: %+v", got)
	}
}

func TestExecuteRejectsInvalidCommands(t *testing.T) {
	for _, value := range []string{"", "echo bad\x00cmd", strings.Repeat("x", 16*1024+1)} {
		got := execute(command{ID: "bad", Command: value, TimeoutSeconds: 5})
		if got.Error == "" {
			t.Fatalf("invalid command accepted: %q", value[:min(len(value), 20)])
		}
	}
}

func TestExecuteBoundsOutput(t *testing.T) {
	got := execute(command{ID: "large", Command: "head -c 90000 /dev/zero | tr '\\000' x", TimeoutSeconds: 5})
	if len(got.Output) > 64*1024 {
		t.Fatalf("output was not bounded: %d", len(got.Output))
	}
}

func TestAgentFilesystemRootFollowsProcessPrivileges(t *testing.T) {
	if got := agentFilesystemRoot(0, "/root"); got != "/" {
		t.Fatalf("root agent filesystem root = %q, want /", got)
	}
	if got := agentFilesystemRoot(1001, "/home/operator"); got != "/home/operator" {
		t.Fatalf("unprivileged agent filesystem root = %q, want home directory", got)
	}
}

func TestAgentUploadLimitIs200MiB(t *testing.T) {
	if maxAgentUploadBytes != 200<<20 {
		t.Fatalf("agent upload limit = %d bytes; want 200 MiB", maxAgentUploadBytes)
	}
}

func TestAgentDownloadLimitIs200MiB(t *testing.T) {
	if maxAgentDownloadBytes != 200<<20 {
		t.Fatalf("agent download limit = %d bytes; want 200 MiB", maxAgentDownloadBytes)
	}
}
