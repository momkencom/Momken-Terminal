package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/hosts"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
)

type Handler struct {
	db            *sql.DB
	encryptionKey []byte
	userEmail     string
}

func New() http.Handler { return NewWithDB(nil, nil, "") }

func NewWithDB(db *sql.DB, encryptionKey []byte, userEmail string) http.Handler {
	h := &Handler{db: db, encryptionKey: encryptionKey, userEmail: userEmail}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /api/v1", h.info)
	if db != nil {
		mux.HandleFunc("GET /api/v1/hosts", h.listHosts)
		mux.HandleFunc("POST /api/v1/hosts", h.createHost)
	}
	return securityHeaders(mux)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "momken-terminal-api"})
}

func (h *Handler) info(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name": "Momken Terminal API", "version": "0.1.0",
		"modules": []string{"hosts", "sessions", "files", "keys", "tunnels", "databases", "monitoring", "recordings", "mcp"},
	})
}

func (h *Handler) localUserID(ctx context.Context) (string, error) {
	var id string
	err := h.db.QueryRowContext(ctx, "SELECT id::text FROM users WHERE email = $1", h.userEmail).Scan(&id)
	return id, err
}

func (h *Handler) listHosts(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT id::text, name, hostname, port, username, auth_type, COALESCE(array_to_json(tags)::text, '[]'), notes, created_at::text FROM hosts WHERE user_id = $1 ORDER BY name`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load hosts")
		return
	}
	defer rows.Close()
	result := make([]hosts.Host, 0)
	for rows.Next() {
		var item hosts.Host
		var tagsJSON string
		if err := rows.Scan(&item.ID, &item.Name, &item.Hostname, &item.Port, &item.Username, &item.AuthType, &tagsJSON, &item.Notes, &item.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read hosts")
			return
		}
		_ = json.Unmarshal([]byte(tagsJSON), &item.Tags)
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read hosts")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) createHost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input hosts.HostInput
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid host payload")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}
	if err := input.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}

	var encrypted []byte
	if input.Credential != "" {
		sealed, err := secretbox.Encrypt(h.encryptionKey, input.Credential)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "credential encryption failed")
			return
		}
		encrypted = []byte(sealed)
	}
	var item hosts.Host
	var tagsJSON string
	err = h.db.QueryRowContext(r.Context(), `
		INSERT INTO hosts (user_id, name, hostname, port, username, auth_type, credential_ciphertext, notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id::text, name, hostname, port, username, auth_type, COALESCE(array_to_json(tags)::text, '[]'), notes, created_at::text
	`, userID, input.Name, input.Hostname, input.Port, input.Username, input.AuthType, encrypted, strings.TrimSpace(input.Notes)).
		Scan(&item.ID, &item.Name, &item.Hostname, &item.Port, &item.Username, &item.AuthType, &tagsJSON, &item.Notes, &item.CreatedAt)
	if err != nil {
		log.Printf("create host failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not save host")
		return
	}
	_ = json.Unmarshal([]byte(tagsJSON), &item.Tags)
	writeJSON(w, http.StatusCreated, item)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
