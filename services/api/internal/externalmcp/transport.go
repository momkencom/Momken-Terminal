package externalmcp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/safehttp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewStreamableTransport builds an MCP Streamable HTTP transport on top of
// the DNS-pinned, HTTPS-only outbound client. The caller owns the resulting
// MCP session lifecycle and must apply its per-user tool allowlist before
// invoking any discovered tool.
func NewStreamableTransport(ctx context.Context, endpoint string, resolver safehttp.Resolver) (*mcp.StreamableClientTransport, error) {
	if strings.TrimSpace(endpoint) == "" {
		return nil, errors.New("MCP endpoint is required")
	}
	httpClient, err := safehttp.NewClient(ctx, endpoint, resolver)
	if err != nil {
		return nil, err
	}
	return &mcp.StreamableClientTransport{
		Endpoint:   endpoint,
		HTTPClient: httpClient,
		MaxRetries: 2,
	}, nil
}

// NewMCPClient returns a client with no sampling or elicitation handlers.
// External servers therefore cannot use those capabilities to request host
// data or user interaction from this integration.
func NewMCPClient() *mcp.Client {
	return mcp.NewClient(&mcp.Implementation{
		Name:    "momken-terminal",
		Version: "0.1.0",
	}, &mcp.ClientOptions{
		Capabilities: &mcp.ClientCapabilities{},
	})
}

// HTTPClientFromTransport is intentionally narrow and exists for package tests
// and diagnostics; callers should not replace its transport or TLS settings.
func HTTPClientFromTransport(transport *mcp.StreamableClientTransport) *http.Client {
	if transport == nil {
		return nil
	}
	return transport.HTTPClient
}
