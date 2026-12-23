package safehttp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Resolver interface {
	LookupNetIP(context.Context, string, string) ([]netip.Addr, error)
}

type systemResolver struct{}

func (systemResolver) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, network, host)
}

var deniedPrefixes = mustPrefixes(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
	"169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24",
	"192.31.196.0/24", "192.52.193.0/24", "192.88.99.0/24", "192.168.0.0/16",
	"192.175.48.0/24", "198.18.0.0/15", "198.51.100.0/24",
	"203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
	"::/128", "::1/128", "::ffff:0:0/96", "64:ff9b:1::/48",
	"100::/64", "2001::/23", "2001:db8::/32", "2002::/16",
	"fc00::/7", "fe80::/10", "ff00::/8",
)

func mustPrefixes(values ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(values))
	for _, value := range values {
		out = append(out, netip.MustParsePrefix(value))
	}
	return out
}

func PublicAddress(ip netip.Addr) bool {
	if !ip.IsValid() {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	for _, prefix := range deniedPrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

// NewClient validates the URL, resolves its hostname once, rejects mixed or
// non-public DNS answers, and pins all connections to that validated address
// set. TLS still verifies the original hostname. Redirects and proxy env vars
// are deliberately disabled.
func NewClient(ctx context.Context, rawURL string, resolver Resolver) (*http.Client, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u == nil || !strings.EqualFold(u.Scheme, "https") ||
		u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("endpoint must be an absolute HTTPS URL without credentials, query, or fragment")
	}
	if port := u.Port(); port != "" && port != "443" {
		return nil, errors.New("endpoint must use HTTPS port 443")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" || net.ParseIP(host) != nil || strings.Contains(host, "%") ||
		host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, errors.New("endpoint must use a public DNS hostname")
	}
	if resolver == nil {
		resolver = systemResolver{}
	}
	ips, err := resolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("resolve endpoint hostname: %w", err)
	}
	if len(ips) == 0 || len(ips) > 32 {
		return nil, errors.New("endpoint hostname returned an invalid number of addresses")
	}
	pinned := make(map[netip.Addr]struct{}, len(ips))
	for _, ip := range ips {
		ip = ip.Unmap()
		if !PublicAddress(ip) {
			return nil, fmt.Errorf("endpoint hostname resolved to a non-public address")
		}
		pinned[ip] = struct{}{}
	}
	if len(pinned) == 0 {
		return nil, errors.New("endpoint hostname has no usable addresses")
	}

	addresses := make([]netip.Addr, 0, len(pinned))
	for ip := range pinned {
		addresses = append(addresses, ip)
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          10,
		MaxIdleConnsPerHost:   2,
		MaxConnsPerHost:       4,
	}
	transport.DialContext = func(dialCtx context.Context, network, address string) (net.Conn, error) {
		hostPart, portPart, splitErr := net.SplitHostPort(address)
		if splitErr != nil || !strings.EqualFold(strings.TrimSuffix(hostPart, "."), host) || portPart != strconv.Itoa(443) {
			return nil, errors.New("outbound dial target does not match validated MCP endpoint")
		}
		var lastErr error
		for _, ip := range addresses {
			conn, dialErr := dialer.DialContext(dialCtx, network, net.JoinHostPort(ip.String(), "443"))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, fmt.Errorf("connect to validated endpoint addresses: %w", lastErr)
	}
	return &http.Client{
		Transport: boundedRoundTripper{base: transport, maxBodyBytes: 4 << 20},
		Timeout:   30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}


const maxOutboundResponseBytes = 4 << 20

var errOutboundResponseTooLarge = errors.New("outbound response exceeds the configured size limit")

type boundedRoundTripper struct {
	base         http.RoundTripper
	maxBodyBytes int64
}

func (t boundedRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := t.base.RoundTrip(request)
	if err != nil || response == nil || response.Body == nil {
		return response, err
	}
	limit := t.maxBodyBytes
	if limit <= 0 {
		limit = maxOutboundResponseBytes
	}
	response.Body = &boundedResponseBody{ReadCloser: response.Body, limit: limit}
	return response, nil
}

type boundedResponseBody struct {
	io.ReadCloser
	limit int64
	read  int64
}

func (b *boundedResponseBody) Read(p []byte) (int, error) {
	if b.read > b.limit {
		return 0, errOutboundResponseTooLarge
	}
	remaining := b.limit + 1 - b.read
	if int64(len(p)) > remaining {
		p = p[:remaining]
	}
	n, err := b.ReadCloser.Read(p)
	b.read += int64(n)
	if b.read > b.limit {
		return n, errOutboundResponseTooLarge
	}
	return n, err
}
