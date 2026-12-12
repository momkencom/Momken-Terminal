package helper

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/privileged"
)

const (
	maxBrokerResponseBytes = 64 << 10
	maxBrokerConnections   = 8
	brokerIOTimeout        = 25 * time.Second
)

type BrokerOptions struct {
	SocketPath string
	AgentUID   uint32
	SocketGID  int
}

type brokerResponse struct {
	Output []byte `json:"output,omitempty"`
	Error  string `json:"error,omitempty"`
}

// ServeUnix exposes the existing signed-envelope executor over a local Unix
// socket. It never accepts shell commands; every request is passed to Execute.
// The caller must run as root and configure the exact unprivileged Agent UID.
func ServeUnix(ctx context.Context, options BrokerOptions, cfg Config, runner Runner) error {
	if os.Geteuid() != 0 {
		return errors.New("privileged broker must run as root")
	}
	if options.AgentUID == 0 || options.SocketGID < 0 || !filepath.IsAbs(options.SocketPath) || options.SocketPath == "/" {
		return errors.New("invalid privileged broker socket or Agent identity")
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	parent := filepath.Dir(options.SocketPath)
	parentInfo, err := os.Lstat(parent)
	if err != nil {
		return errors.New("broker socket parent must exist")
	}
	parentStat, parentOK := parentInfo.Sys().(*syscall.Stat_t)
	if !parentOK || parentStat.Uid != 0 || !parentInfo.IsDir() || parentInfo.Mode()&os.ModeSymlink != 0 || parentInfo.Mode().Perm()&0022 != 0 {
		return errors.New("broker socket parent must be an existing non-writable real directory")
	}
	if _, err := os.Lstat(options.SocketPath); err == nil || !errors.Is(err, os.ErrNotExist) {
		return errors.New("broker socket path already exists")
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: options.SocketPath, Net: "unix"})
	if err != nil {
		return fmt.Errorf("listen on privileged broker socket: %w", err)
	}
	defer func() {
		_ = listener.Close()
		_ = os.Remove(options.SocketPath)
	}()
	if err := os.Chmod(options.SocketPath, 0660); err != nil {
		return err
	}
	if err := os.Chown(options.SocketPath, 0, options.SocketGID); err != nil {
		return err
	}

	var workers sync.WaitGroup
	semaphore := make(chan struct{}, maxBrokerConnections)
	stop := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = listener.Close()
		case <-stop:
		}
	}()
	defer close(stop)
	for {
		conn, acceptErr := listener.AcceptUnix()
		if acceptErr != nil {
			if ctx.Err() != nil || errors.Is(acceptErr, net.ErrClosed) {
				workers.Wait()
				return nil
			}
			return fmt.Errorf("accept privileged broker connection: %w", acceptErr)
		}
		select {
		case semaphore <- struct{}{}:
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer func() { <-semaphore }()
				serveBrokerConnection(ctx, conn, options.AgentUID, cfg, runner)
			}()
		default:
			_ = writeBrokerResponse(conn, brokerResponse{Error: "privileged broker is busy"})
			_ = conn.Close()
		}
	}
}

func serveBrokerConnection(ctx context.Context, conn *net.UnixConn, allowedUID uint32, cfg Config, runner Runner) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(brokerIOTimeout))
	uid, err := unixPeerUID(conn)
	if err != nil || uid != allowedUID {
		_ = writeBrokerResponse(conn, brokerResponse{Error: "unauthorized local peer"})
		return
	}
	var header [4]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		_ = writeBrokerResponse(conn, brokerResponse{Error: "invalid request frame"})
		return
	}
	size := binary.BigEndian.Uint32(header[:])
	if size == 0 || size > privileged.MaxEnvelopeBytes {
		_ = writeBrokerResponse(conn, brokerResponse{Error: "request envelope is empty or too large"})
		return
	}
	envelope := make([]byte, size)
	if _, err := io.ReadFull(conn, envelope); err != nil {
		_ = writeBrokerResponse(conn, brokerResponse{Error: "incomplete request frame"})
		return
	}
	output, executeErr := Execute(ctx, envelope, cfg, runner)
	if executeErr != nil {
		_ = writeBrokerResponse(conn, brokerResponse{Error: executeErr.Error()})
		return
	}
	if len(output) > maxBrokerResponseBytes {
		_ = writeBrokerResponse(conn, brokerResponse{Error: "operation response exceeds size limit"})
		return
	}
	_ = writeBrokerResponse(conn, brokerResponse{Output: output})
}

func unixPeerUID(conn *net.UnixConn) (uint32, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var uid uint32
	var controlErr error
	if err := raw.Control(func(fd uintptr) {
		cred, err := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		if err != nil {
			controlErr = err
			return
		}
		uid = cred.Uid
	}); err != nil {
		return 0, err
	}
	return uid, controlErr
}

func writeBrokerResponse(w io.Writer, response brokerResponse) error {
	payload, err := json.Marshal(response)
	if err != nil {
		return err
	}
	if len(payload) > maxBrokerResponseBytes+1024 {
		return errors.New("broker response too large")
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(payload)))
	if err := writeAll(w, header[:]); err != nil {
		return err
	}
	return writeAll(w, payload)
}

func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}
