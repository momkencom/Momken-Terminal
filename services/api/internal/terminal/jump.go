package terminal

import (
	"errors"
	"fmt"
)

const MaxJumpHosts = 3

// ValidateJumpChain expects jump hosts ordered from the first reachable bastion to the final proxy.
func ValidateJumpChain(target HostConfig) error {
	if len(target.JumpHosts) > MaxJumpHosts {
		return fmt.Errorf("SSH jump chain exceeds the maximum of %d hosts", MaxJumpHosts)
	}
	seen := map[string]struct{}{}
	if target.ID != "" {
		seen[target.ID] = struct{}{}
	}
	for i, host := range target.JumpHosts {
		if host.ID != "" {
			if _, ok := seen[host.ID]; ok {
				return errors.New("SSH jump chain contains a cycle or duplicate host")
			}
			seen[host.ID] = struct{}{}
		}
		if host.Hostname == "" || host.Username == "" || host.Port < 1 || host.Port > 65535 {
			return fmt.Errorf("SSH jump host %d has an invalid configuration", i+1)
		}
		if len(host.JumpHosts) > 0 {
			return errors.New("nested jump chains must be flattened before connecting")
		}
	}
	return nil
}
