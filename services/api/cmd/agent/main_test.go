package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestExecuteTaskJobExecUsesInjectedEnvironment(t *testing.T) {
	payload := []byte(`{"command":"printf %s \"$API_TOKEN\"","environment":{"API_TOKEN":"agent-test-secret"}}`)
	got := executeTask(config{}, command{ID: "job-secret", Kind: "job_exec", Payload: payload, TimeoutSeconds: 5})
	if got.Error != "" || got.ExitCode != 0 || got.Output != "agent-test-secret" {
		t.Fatalf("Agent job did not receive its injected environment: %+v", got)
	}
}

func TestMergeEnvironmentReplacesExistingVariable(t *testing.T) {
	got := strings.Join(mergeEnvironment([]string{"PATH=/bin", "TOKEN=old", "HOME=/tmp"}, map[string]string{"TOKEN": "new", "DB_URL": "sqlite:test"}), "\n")
	if strings.Contains(got, "TOKEN=old") || !strings.Contains(got, "TOKEN=new") || !strings.Contains(got, "DB_URL=sqlite:test") {
		t.Fatalf("environment merge did not replace injected variables: %q", got)
	}
}

func TestExecuteWithEnvironmentStopsWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan result, 1)
	go func() {
		done <- executeWithEnvironmentContext(ctx, command{ID: "cancel-job", TimeoutSeconds: 30}, "sleep 20", map[string]string{"TOKEN": "temporary-secret"})
	}()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case got := <-done:
		if got.Error != "command cancelled" {
			t.Fatalf("expected cancellation result, got %+v", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("command did not stop after cancellation")
	}
}

func TestExecuteAgentJobPollsServerAndKillsCommand(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/agent/v1/tasks/job-cancel" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-device-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"cancelled":true}`)
	}))
	defer server.Close()
	payload := []byte(`{"command":"sleep 20","environment":{"API_TOKEN":"temporary-secret"}}`)
	started := time.Now()
	got := executeAgentJob(config{ServerURL: server.URL, DeviceToken: "test-device-token"}, command{ID: "job-cancel", Kind: "job_exec", Payload: payload, TimeoutSeconds: 30})
	if time.Since(started) > 3*time.Second {
		t.Fatalf("Agent did not stop promptly after server cancellation: %s", time.Since(started))
	}
	if got.Error != "command cancelled" {
		t.Fatalf("expected cancellation result, got %+v", got)
	}
}

func TestExecutePrivilegedTaskForwardsOpaqueEnvelopeToBroker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broker.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	want := []byte(`{"signature":"opaque"}`)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var header [4]byte
		if _, err := io.ReadFull(conn, header[:]); err != nil {
			return
		}
		payload := make([]byte, binary.BigEndian.Uint32(header[:]))
		if _, err := io.ReadFull(conn, payload); err != nil || string(payload) != string(want) {
			return
		}
		body, _ := json.Marshal(map[string][]byte{"output": []byte(`{"status":"ok"}`)})
		binary.BigEndian.PutUint32(header[:], uint32(len(body)))
		_, _ = conn.Write(header[:])
		_, _ = conn.Write(body)
	}()
	payload, _ := json.Marshal(struct {
		Envelope []byte `json:"envelope"`
	}{Envelope: want})
	got := executeTask(config{PrivilegedBrokerSocket: path}, command{ID: "priv-1", Kind: "privileged_operation", Payload: payload})
	if got.Error != "" || got.ExitCode != 0 || got.Output != `{"status":"ok"}` {
		t.Fatalf("unexpected privileged task result: %+v", got)
	}
}

func TestExecutePrivilegedTaskRequiresConfiguredSocket(t *testing.T) {
	payload := []byte(`{"envelope":"c2lnbmVk"}`)
	got := executeTask(config{}, command{ID: "priv-2", Kind: "privileged_operation", Payload: payload})
	if got.Error == "" || got.ExitCode == 0 {
		t.Fatalf("task without broker socket unexpectedly succeeded: %+v", got)
	}
}
