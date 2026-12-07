package httpapi

import (
	"context"
	"errors"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
)

func (h *Handler) getMCPTunnelSession(sessionID string) (*terminal.Session, bool) {
	if active, ok := h.sessions.Get(sessionID); ok {
		return active, true
	}
	h.mcpTunnelMu.Lock()
	sidecarID := h.mcpTunnelSessions[sessionID]
	h.mcpTunnelMu.Unlock()
	if sidecarID == "" {
		return nil, false
	}
	return h.sessions.Get(sidecarID)
}

func (h *Handler) ensureMCPTunnelSession(ctx context.Context, userID, sessionID, hostID string) (*terminal.Session, error) {
	if active, ok := h.getMCPTunnelSession(sessionID); ok {
		return active, nil
	}
	h.mcpTunnelMu.Lock()
	defer h.mcpTunnelMu.Unlock()
	if h.mcpTunnelSessions == nil {
		h.mcpTunnelSessions = make(map[string]string)
	}
	if sidecarID := h.mcpTunnelSessions[sessionID]; sidecarID != "" {
		if active, ok := h.sessions.Get(sidecarID); ok {
			return active, nil
		}
	}
	host, err := loadOwnedHostConfig(ctx, h.db, h.encryptionKey, userID, hostID)
	if err != nil {
		return nil, err
	}
	channel, channelErr := deviceChannelForHost(host, CapabilitySSHTunnel)
	if channelErr != nil || channel != "ssh" {
		return nil, errors.New("port forwarding requires an available SSH channel")
	}
	sidecarID := "tunnel-" + sessionID
	active, err := h.sessions.Start(ctx, sidecarID, host, terminal.Dimensions{Cols: 120, Rows: 36})
	if err != nil {
		return nil, err
	}
	h.mcpTunnelSessions[sessionID] = sidecarID
	return active, nil
}

func (h *Handler) closeMCPTunnelSession(sessionID string) {
	h.mcpTunnelMu.Lock()
	sidecarID := h.mcpTunnelSessions[sessionID]
	delete(h.mcpTunnelSessions, sessionID)
	h.mcpTunnelMu.Unlock()
	if sidecarID != "" {
		h.sessions.Close(sidecarID)
	}
}
