package httpapi

import (
	"context"
	"net/url"
	"strings"
)

const chatGPTStableClientID = "https://chatgpt.com/oauth/client.json"

// chatGPTCIMDDetails recognizes only ChatGPT's published client metadata URLs.
// Redirect URIs are derived from the trusted client URL, never accepted from
// an arbitrary remote document or caller-supplied host.
func chatGPTCIMDDetails(clientID string) (name, redirectURI string, ok bool) {
	if clientID == chatGPTStableClientID {
		return "ChatGPT", "https://chatgpt.com/connector_platform_oauth_redirect", true
	}

	u, err := url.Parse(clientID)
	if err != nil || u.Scheme != "https" || u.Host != "chatgpt.com" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.EscapedPath() != u.Path {
		return "", "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "oauth" || parts[2] != "client.json" {
		return "", "", false
	}
	callbackID := parts[1]
	if callbackID == "" {
		return "", "", false
	}
	for _, ch := range callbackID {
		if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '-' || ch == '_') {
			return "", "", false
		}
	}
	return "ChatGPT", "https://chatgpt.com/connector/oauth/" + callbackID, true
}

func (h *Handler) ensureChatGPTCIMDClient(ctx context.Context, clientID string) error {
	name, redirectURI, ok := chatGPTCIMDDetails(clientID)
	if !ok {
		return nil
	}
	_, err := h.db.ExecContext(ctx,
		`INSERT INTO oauth_clients(client_id,client_name,redirect_uris)
		 VALUES($1,$2,$3) ON CONFLICT (client_id) DO NOTHING`,
		clientID, name, []string{redirectURI},
	)
	return err
}
