package mailer

import (
	"errors"
	"net"
	"strconv"
	"strings"
	"testing"
)

func TestConfigIsDisabledWhenSMTPHostIsAbsent(t *testing.T) {
	t.Setenv("SMTP_HOST", "")
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("SMTP_USERNAME", "")
	t.Setenv("SMTP_PASSWORD", "")
	t.Setenv("SMTP_FROM", "")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.Enabled() {
		t.Fatal("SMTP should be disabled when SMTP_HOST is absent")
	}
}

func TestConfigValidatesPortSenderAndPairedCredentials(t *testing.T) {
	t.Setenv("SMTP_HOST", "mail.example.test")
	t.Setenv("SMTP_PORT", "")
	t.Setenv("SMTP_FROM", "noreply@example.test")
	t.Setenv("SMTP_USERNAME", "mailer")
	t.Setenv("SMTP_PASSWORD", "secret")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.Port != 587 || !config.Enabled() {
		t.Fatalf("default SMTP config = %#v", config)
	}

	t.Setenv("SMTP_PORT", "70000")
	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("out-of-range SMTP port was accepted")
	}
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("SMTP_PASSWORD", "")
	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("partial SMTP credentials were accepted")
	}
	t.Setenv("SMTP_USERNAME", "")
	t.Setenv("SMTP_FROM", "not-an-email")
	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("invalid SMTP sender was accepted")
	}
}

func TestSendFailsSafelyWhenSMTPServerIsUnavailable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().(*net.TCPAddr)
	_ = listener.Close()
	t.Setenv("SMTP_HOST", "127.0.0.1")
	t.Setenv("SMTP_PORT", strconv.Itoa(address.Port))
	t.Setenv("SMTP_FROM", "noreply@example.test")
	t.Setenv("SMTP_USERNAME", "private-user")
	t.Setenv("SMTP_PASSWORD", "private-password")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	err = Send(config, "user@example.test", "test", "body")
	if err == nil {
		t.Fatal("send unexpectedly succeeded without an SMTP server")
	}
	if errors.Is(err, ErrNotConfigured) {
		t.Fatalf("configured SMTP returned disabled error: %v", err)
	}
	if strings.Contains(err.Error(), "private-password") || strings.Contains(err.Error(), "private-user") {
		t.Fatalf("SMTP error leaked credentials: %v", err)
	}
}

func TestSendRejectsUnconfiguredSMTP(t *testing.T) {
	if err := Send(Config{}, "user@example.test", "test", "body"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("unconfigured SMTP error = %v, want ErrNotConfigured", err)
	}
}
