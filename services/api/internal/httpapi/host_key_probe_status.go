package httpapi

import "bytes"

func hostKeyProbeStatus(presented, trusted []byte) string {
	if len(trusted) == 0 {
		return "untrusted"
	}
	if bytes.Equal(presented, trusted) {
		return "trusted"
	}
	return "mismatch"
}
