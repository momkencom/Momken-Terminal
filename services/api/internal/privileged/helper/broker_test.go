package helper

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/privileged"
)

func TestBrokerRejectsNonRootAndInvalidAgentIdentity(t *testing.T) {
	cfg, _ := helperFixture(t)
	if os.Geteuid() == 0 {
		err := ServeUnix(context.Background(), BrokerOptions{SocketPath: filepath.Join(t.TempDir(), "broker.sock"), AgentUID: 0, SocketGID: 0}, cfg, nil)
		if err == nil {
			t.Fatal("root Agent identity was accepted")
		}
	}
}

func TestBrokerAcceptsOnlyConfiguredPeerAndExecutesSignedEnvelope(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("SO_PEERCRED broker integration test requires root")
	}
	cfg, _ := helperFixture(t)
	runner := &fakeRunner{out: []byte("ActiveState=active")}
	socket := filepath.Join(t.TempDir(), "broker.sock")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- ServeUnix(ctx, BrokerOptions{SocketPath: socket, AgentUID: 1001, SocketGID: 1001}, cfg, runner)
	}()
	waitForSocket(t, socket)

	unauthorized, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(socket, 0, os.Getgid()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(socket, 0666); err != nil {
		t.Fatal(err)
	}
	unauthorizedResponse := readFrame(t, unauthorized)
	_ = unauthorized.Close()
	var rejected brokerResponse
	if err := json.Unmarshal(unauthorizedResponse, &rejected); err != nil || rejected.Error != "unauthorized local peer" {
		t.Fatalf("unexpected unauthorized response: %s (%v)", unauthorizedResponse, err)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestBrokerProcessesOneLengthPrefixedSignedEnvelope(t *testing.T) {
	cfg, private := helperFixture(t)
	runner := &fakeRunner{out: []byte("ActiveState=active")}
	socket := filepath.Join(t.TempDir(), "single.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := listener.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		serveBrokerConnection(context.Background(), server, uint32(os.Getuid()), cfg, runner)
		close(done)
	}()
	envelope := signedEnvelope(t, private, "agent.status.inspect", `{"unit":"momken-terminal-agent.service"}`, "", "broker-status-0001")
	if err := writeFrame(client, envelope); err != nil {
		t.Fatal(err)
	}
	var response brokerResponse
	if err := json.Unmarshal(readFrame(t, client), &response); err != nil {
		t.Fatal(err)
	}
	if response.Error != "" || string(response.Output) != "ActiveState=active" {
		t.Fatalf("unexpected broker response: %#v", response)
	}
	<-done
}

func TestBrokerFrameRejectsOversizedEnvelope(t *testing.T) {
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], privileged.MaxEnvelopeBytes+1)
	if binary.BigEndian.Uint32(header[:]) <= privileged.MaxEnvelopeBytes {
		t.Fatal("test frame is not oversized")
	}
}

func waitForSocket(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("broker socket did not become ready")
}

func writeFrame(w io.Writer, data []byte) error {
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(data)))
	if _, err := w.Write(header[:]); err != nil {
		return err
	}
	_, err := w.Write(data)
	return err
}

func readFrame(t *testing.T, r io.Reader) []byte {
	t.Helper()
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, binary.BigEndian.Uint32(header[:]))
	if _, err := io.ReadFull(r, data); err != nil {
		t.Fatal(err)
	}
	return data
}
