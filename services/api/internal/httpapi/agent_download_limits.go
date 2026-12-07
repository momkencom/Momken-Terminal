package httpapi

const (
	maxAgentDownloadBytes int64 = 200 << 20
	// Base64 expands 200 MiB to about 267 MiB; leave room for JSON framing.
	maxAgentResultRequestBodyBytes int64 = 280 << 20
	maxAgentResultOutputBytes      int   = 280 << 20
	maxAgentDownloadTimeoutSeconds       = 300
)
