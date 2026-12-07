package httpapi

import (
	"encoding/base64"
	"errors"
)

var errMCPUploadTooLarge = errors.New("upload exceeds the 200 MiB MCP upload limit")

const (
	// maxAgentUploadBytes is the decoded file size accepted by Agent uploads.
	maxAgentUploadBytes = 200 << 20
	maxMCPUploadBytes   = maxAgentUploadBytes

	// Base64 expands 200 MiB to about 267 MiB. Leave room for JSON-RPC framing.
	maxMCPUploadRequestBodyBytes = 280 << 20
	maxAgentTaskPayloadBytes     = 280 << 20
)

var base64EncodedUploadLimit = base64.StdEncoding.EncodedLen(maxMCPUploadBytes)

func validateMCPUploadEncodedLength(length int) error {
	if length > base64EncodedUploadLimit {
		return errMCPUploadTooLarge
	}
	return nil
}
