package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
)

const maxEphemeralDownloadBytes = terminal.MaxRemoteDownload

type ephemeralDownloadRequest struct {
	Path           string `json:"path"`
	ExpiresMinutes int    `json:"expires_minutes"`
}

type ephemeralDownloadResponse struct {
	URL              string    `json:"url"`
	ExpiresAt        time.Time `json:"expires_at"`
	ExpiresInSeconds int64     `json:"expires_in_seconds"`
	MaxDownloads     int       `json:"max_downloads"`
}

func ephemeralDownloadTTL(requested int) (time.Duration, error) {
	defaultMinutes := 30
	if configured, err := strconv.Atoi(os.Getenv("EPHEMERAL_DOWNLOAD_TTL_MINUTES")); err == nil && configured >= 1 && configured <= 1440 {
		defaultMinutes = configured
	}
	minutes := requested
	if minutes == 0 {
		minutes = defaultMinutes
	}
	maxMinutes := 1440
	if configured, err := strconv.Atoi(os.Getenv("EPHEMERAL_DOWNLOAD_MAX_TTL_MINUTES")); err == nil && configured >= 1 && configured <= 10080 {
		maxMinutes = configured
	}
	if minutes < 1 || minutes > maxMinutes {
		return 0, fmt.Errorf("expires_minutes must be between 1 and %d", maxMinutes)
	}
	return time.Duration(minutes) * time.Minute, nil
}

func ephemeralDownloadToken() (string, string, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", "", err
	}
	token := hex.EncodeToString(random[:])
	hash := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(hash[:]), nil
}

func ephemeralDownloadDirectory() string {
	if configured := strings.TrimSpace(os.Getenv("EPHEMERAL_DOWNLOAD_DIR")); configured != "" {
		return configured
	}
	return filepath.Join(os.Getenv("HOME"), ".local", "share", "momken-terminal", "ephemeral-downloads")
}

func (h *Handler) createEphemeralDownload(w http.ResponseWriter, r *http.Request) {
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var input ephemeralDownloadRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || strings.TrimSpace(input.Path) == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}
	ttl, err := ephemeralDownloadTTL(input.ExpiresMinutes)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var data []byte
	var name string
	if h.isAgentHost(r.Context(), host.ID) {
		output, taskErr := h.runAgentFS(r.Context(), host, "fs_download", map[string]any{"path": input.Path, "max_bytes": maxAgentDownloadBytes})
		if taskErr != nil {
			writeError(w, http.StatusBadGateway, taskErr.Error())
			return
		}
		var result struct {
			ContentBase64 string `json:"content_base64"`
		}
		if err := decodeAgentFSOutput(output, &result); err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		decoded, err := base64.StdEncoding.DecodeString(result.ContentBase64)
		if err != nil {
			writeError(w, http.StatusBadGateway, "agent returned invalid file content")
			return
		}
		data, name = decoded, path.Base(input.Path)
	} else {
		data, name, err = h.sessions.DownloadFile(r.Context(), host, input.Path)
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	if len(data) == 0 { /* Empty files are valid downloads. */
	}
	if len(data) > maxEphemeralDownloadBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "file exceeds the temporary download limit")
		return
	}
	token, tokenHash, err := ephemeralDownloadToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create download token")
		return
	}
	dir := ephemeralDownloadDirectory()
	if err := os.MkdirAll(dir, 0700); err != nil {
		writeError(w, http.StatusInternalServerError, "temporary download storage is unavailable")
		return
	}
	filePath := filepath.Join(dir, tokenHash+".bin")
	if err := os.WriteFile(filePath, data, 0600); err != nil {
		writeError(w, http.StatusInternalServerError, "could not store temporary download")
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		_ = os.Remove(filePath)
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	expiresAt := time.Now().UTC().Add(ttl)
	_, err = h.db.ExecContext(r.Context(), `INSERT INTO ephemeral_download_links(token_hash,user_id,host_id,file_path,file_name,file_size,created_at,expires_at) VALUES($1,$2,$3,$4,$5,$6,now(),$7)`, tokenHash, userID, host.ID, filePath, name, len(data), expiresAt)
	if err != nil {
		_ = os.Remove(filePath)
		writeError(w, http.StatusInternalServerError, "could not register temporary download")
		return
	}
	writeJSON(w, http.StatusCreated, ephemeralDownloadResponse{URL: h.publicOrigin(r) + "/d/" + token, ExpiresAt: expiresAt, ExpiresInSeconds: int64(ttl.Seconds()), MaxDownloads: 1})
}

func (h *Handler) redeemEphemeralDownload(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if len(token) != 64 {
		http.NotFound(w, r)
		return
	}
	if _, err := hex.DecodeString(token); err != nil {
		http.NotFound(w, r)
		return
	}
	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])
	var filePath, fileName string
	var fileSize int64
	err := h.db.QueryRowContext(r.Context(), `UPDATE ephemeral_download_links SET consumed_at=now() WHERE token_hash=$1 AND consumed_at IS NULL AND expires_at>now() RETURNING file_path,file_name,file_size`, tokenHash).Scan(&filePath, &fileName, &fileSize)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "This download link has expired or was already used.", http.StatusGone)
		return
	}
	if err != nil {
		http.Error(w, "Download is temporarily unavailable.", http.StatusInternalServerError)
		return
	}
	defer os.Remove(filePath)
	file, err := os.Open(filePath)
	if err != nil {
		http.Error(w, "The temporary file is no longer available.", http.StatusGone)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileName}))
	w.Header().Set("Content-Length", strconv.FormatInt(fileSize, 10))
	w.Header().Set("Cache-Control", "no-store, private")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, io.LimitReader(file, maxEphemeralDownloadBytes+1))
}

func (h *Handler) cleanupEphemeralDownloads(ctx context.Context) {
	rows, err := h.db.QueryContext(ctx, `SELECT file_path FROM ephemeral_download_links WHERE expires_at<=now() OR consumed_at < now() - interval '5 minutes'`)
	if err != nil {
		return
	}
	paths := make([]string, 0)
	for rows.Next() {
		var filePath string
		if rows.Scan(&filePath) == nil {
			paths = append(paths, filePath)
		}
	}
	rows.Close()
	dir, _ := filepath.Abs(ephemeralDownloadDirectory())
	for _, filePath := range paths {
		abs, err := filepath.Abs(filePath)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(dir, abs)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			_ = os.Remove(abs)
		}
	}
	_, _ = h.db.ExecContext(ctx, `DELETE FROM ephemeral_download_links WHERE expires_at<=now() OR consumed_at < now() - interval '5 minutes'`)
}

func (h *Handler) ephemeralDownloadCleanupLoop() {
	ctx := context.Background()
	h.cleanupEphemeralDownloads(ctx)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		h.cleanupEphemeralDownloads(ctx)
	}
}
