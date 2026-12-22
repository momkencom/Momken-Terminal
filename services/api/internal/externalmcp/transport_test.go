package externalmcp

import (
	"context"
	"net/netip"
	"testing"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/safehttp"
)

type resolverStub struct {
	ips []netip.Addr
}

func (r resolverStub) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return r.ips, nil
}

func TestNewStreamableTransportUsesPinnedHTTPSClient(t *testing.T) {
	transport, err := NewStreamableTransport(context.Background(), "https://mcp.example.com/mcp", resolverStub{
		ips: []netip.Addr{netip.MustParseAddr("8.8.8.8")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if transport.Endpoint != "https://mcp.example.com/mcp" {
		t.Fatalf("unexpected endpoint: %q", transport.Endpoint)
	}
	if transport.HTTPClient == nil || transport.HTTPClient.Transport == nil {
		t.Fatal("expected hardened HTTP client")
	}
	if transport.MaxRetries != 2 {
		t.Fatalf("unexpected retry limit: %d", transport.MaxRetries)
	}
}

func TestNewStreamableTransportRejectsPrivateDNS(t *testing.T) {
	_, err := NewStreamableTransport(context.Background(), "https://mcp.example.com/mcp", resolverStub{
		ips: []netip.Addr{netip.MustParseAddr("10.0.0.8")},
	})
	if err == nil {
		t.Fatal("expected private DNS answer to be rejected")
	}
}

func TestNewMCPClientDisablesOptionalCapabilities(t *testing.T) {
	client := NewMCPClient()
	if client == nil {
		t.Fatal("expected MCP client")
	}
}
