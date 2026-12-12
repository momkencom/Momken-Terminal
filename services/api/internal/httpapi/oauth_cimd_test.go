package httpapi

import "testing"

func TestChatGPTCIMDDetails(t *testing.T) {
	tests := []struct {
		name, clientID, wantRedirect string
		wantOK bool
	}{
		{"stable ChatGPT client", chatGPTStableClientID, "https://chatgpt.com/connector_platform_oauth_redirect", true},
		{"callback-specific ChatGPT client", "https://chatgpt.com/oauth/cb_123/client.json", "https://chatgpt.com/connector/oauth/cb_123", true},
		{"untrusted host", "https://evil.example/oauth/client.json", "", false},
		{"query string", "https://chatgpt.com/oauth/client.json?x=1", "", false},
		{"encoded callback id", "https://chatgpt.com/oauth/%2f/client.json", "", false},
		{"wrong path", "https://chatgpt.com/oauth/cb_123/other.json", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, gotRedirect, gotOK := chatGPTCIMDDetails(tt.clientID)
			if gotOK != tt.wantOK || gotRedirect != tt.wantRedirect {
				t.Fatalf("chatGPTCIMDDetails() = (%q, %v), want (%q, %v)", gotRedirect, gotOK, tt.wantRedirect, tt.wantOK)
			}
		})
	}
}
