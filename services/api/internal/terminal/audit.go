package terminal

// InputAuditMetadata deliberately records only input size. Terminal input may
// contain passwords, tokens, private data, or interactive command arguments.
func InputAuditMetadata(data []byte) map[string]int {
	return map[string]int{"input_bytes": len(data)}
}
