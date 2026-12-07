package httpapi

import (
	"net/http"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/mailer"
)

func (h *Handler) emailSettings(w http.ResponseWriter, _ *http.Request) {
	config, err := mailer.ConfigFromEnv()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SMTP configuration is invalid")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": config.Enabled(),
		"host":       config.Host,
		"port":       config.Port,
		"from":       config.From,
		"tls":        "required",
	})
}

func (h *Handler) sendTestEmail(w http.ResponseWriter, r *http.Request) {
	config, err := mailer.ConfigFromEnv()
	if err != nil || !config.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "SMTP is not configured")
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not identify account")
		return
	}
	var email string
	if err := h.db.QueryRowContext(r.Context(), "SELECT email FROM users WHERE id=$1", userID).Scan(&email); err != nil {
		writeError(w, http.StatusInternalServerError, "could not load account email")
		return
	}
	if err := mailer.Send(config, email, "Momken Terminal SMTP test", "Your Momken Terminal SMTP configuration is working."); err != nil {
		writeError(w, http.StatusBadGateway, "could not deliver test email")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": true, "to": email})
}
