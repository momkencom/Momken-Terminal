package hosts

import (
	"errors"
	"strings"
)

type HostInput struct {
	Name       string `json:"name"`
	Hostname   string `json:"hostname"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	AuthType   string `json:"auth_type"`
	KeyID      string `json:"key_id"`
	JumpHostID string `json:"jump_host_id"`
	Credential string `json:"credential"`
	Notes      string `json:"notes"`
}

func (in *HostInput) Validate() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Hostname = strings.TrimSpace(in.Hostname)
	in.Username = strings.TrimSpace(in.Username)
	in.JumpHostID = strings.TrimSpace(in.JumpHostID)
	if in.Name == "" || in.Hostname == "" || in.Username == "" {
		return errors.New("name, hostname and username are required")
	}
	if in.Port == 0 {
		in.Port = 22
	}
	if in.Port < 1 || in.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	switch in.AuthType {
	case "password", "private_key":
		if in.KeyID != "" {
			return errors.New("key_id is only valid for vault_key authentication")
		}
		if strings.TrimSpace(in.Credential) == "" {
			return errors.New("credential is required for this authentication method")
		}
	case "vault_key":
		if strings.TrimSpace(in.KeyID) == "" || in.Credential != "" {
			return errors.New("vault_key authentication requires key_id and does not accept inline credentials")
		}
	case "agent":
		if in.KeyID != "" {
			return errors.New("key_id is only valid for vault_key authentication")
		}
		if in.Credential != "" {
			return errors.New("agent authentication does not accept a credential")
		}
	default:
		return errors.New("auth_type must be password, private_key, vault_key or agent")
	}
	return nil
}

type Host struct {
	ID                        string   `json:"id"`
	Name                      string   `json:"name"`
	Hostname                  string   `json:"hostname"`
	Port                      int      `json:"port"`
	Username                  string   `json:"username"`
	AuthType                  string   `json:"auth_type"`
	KeyID                     string   `json:"key_id,omitempty"`
	JumpHostID                string   `json:"jump_host_id,omitempty"`
	Tags                      []string `json:"tags"`
	Notes                     string   `json:"notes"`
	CreatedAt                 string   `json:"created_at"`
	TrustedHostKeyFingerprint string   `json:"trusted_host_key_fingerprint,omitempty"`
	ConnectionType            string   `json:"connection_type"`
	AgentOnline               bool     `json:"agent_online"`
}
