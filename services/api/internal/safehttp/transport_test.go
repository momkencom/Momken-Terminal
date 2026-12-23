package safehttp

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

type fakeResolver struct {
	ips []netip.Addr
	err error
}

func (f fakeResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return f.ips, f.err
}

func TestPublicAddress(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"8.8.8.8", true},
		{"2606:4700:4700::1111", true},
		{"10.0.0.1", false},
		{"100.64.0.1", false},
		{"127.0.0.1", false},
		{"169.254.169.254", false},
		{"192.0.2.1", false},
		{"192.31.196.1", false},
		{"192.52.193.1", false},
		{"192.175.48.1", false},
		{"198.18.0.1", false},
		{"224.0.0.1", false},
		{"::1", false},
		{"fc00::1", false},
		{"fe80::1", false},
		{"2001:db8::1", false},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			if got := PublicAddress(netip.MustParseAddr(tt.value)); got != tt.want {
				t.Fatalf("PublicAddress(%s) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestNewClientValidatesAndPinsDNSAnswers(t *testing.T) {
	public := netip.MustParseAddr("8.8.8.8")
	client, err := NewClient(context.Background(), "https://mcp.example.com/mcp", fakeResolver{ips: []netip.Addr{public}})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	if client.Timeout == 0 || client.Transport == nil {
		t.Fatal("expected bounded client with custom transport")
	}
	wrapper, ok := client.Transport.(boundedRoundTripper)
	if !ok {
		t.Fatal("expected response-size limiting transport wrapper")
	}
	transport, ok := wrapper.base.(*http.Transport)
	if !ok {
		t.Fatal("expected pinned HTTP transport")
	}
	if transport.Proxy != nil {
		t.Fatal("proxy environment must not be used")
	}
	if transport.TLSClientConfig == nil || transport.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatal("outbound transport must require TLS 1.2 or newer")
	}
	if err := client.CheckRedirect(nil, nil); err != http.ErrUseLastResponse {
		t.Fatalf("redirects must be rejected, got %v", err)
	}
}

func TestNewClientRejectsUnsafeDNSAnswers(t *testing.T) {
	tests := []struct {
		name string
		ips  []netip.Addr
		err  error
	}{
		{name: "private answer", ips: []netip.Addr{netip.MustParseAddr("10.0.0.1")}},
		{name: "mixed public and private", ips: []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("192.168.1.1")}},
		{name: "empty answer"},
		{name: "resolver failure", err: errors.New("dns unavailable")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewClient(context.Background(), "https://mcp.example.com/mcp", fakeResolver{ips: tt.ips, err: tt.err})
			if err == nil {
				t.Fatal("expected unsafe DNS result to be rejected")
			}
		})
	}
}

func TestNewClientRejectsUnsafeURLs(t *testing.T) {
	for _, raw := range []string{
		"http://mcp.example.com/mcp",
		"https://127.0.0.1/mcp",
		"https://localhost/mcp",
		"https://mcp.example.com:8443/mcp",
		"https://user:pass@mcp.example.com/mcp",
		"https://mcp.example.com/mcp?token=x",
	} {
		t.Run(raw, func(t *testing.T) {
			_, err := NewClient(context.Background(), raw, fakeResolver{ips: []netip.Addr{netip.MustParseAddr("8.8.8.8")}})
			if err == nil {
				t.Fatal("expected URL to be rejected")
			}
		})
	}
}


func TestBoundedResponseBodyRejectsOversizedPayload(t *testing.T) {
	body := &boundedResponseBody{
		ReadCloser: io.NopCloser(strings.NewReader("12345")),
		limit:      4,
	}
	buffer := make([]byte, 8)
	_, err := body.Read(buffer)
	if !errors.Is(err, errOutboundResponseTooLarge) {
		t.Fatalf("expected oversized response error, got %v", err)
	}
}

func TestBoundedResponseBodyAllowsPayloadAtLimit(t *testing.T) {
	body := &boundedResponseBody{
		ReadCloser: io.NopCloser(strings.NewReader("1234")),
		limit:      4,
	}
	got, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("reading payload at limit: %v", err)
	}
	if string(got) != "1234" {
		t.Fatalf("payload = %q, want %q", got, "1234")
	}
}
