package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/composepreview"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type composePreviewProjectInput struct{ Project string }
type composePreviewRenderInput struct {
	Project string
	FQNs    []string
}
type composePreviewRenderOutput struct {
	Project      string
	PreviewCount int
	Images       []string
	Output       string
}

type mcpAuth struct {
	tokenID                    string
	userID                     string
	scopes                     []string
	hostRestrictionsEnabled    bool
	allowedHosts               []string
	pathRestrictionsEnabled    bool
	allowedPaths               []string
	commandRestrictionsEnabled bool
	allowedCommands            []string
	requireApproval            bool
}
type mcpAuthContextKey struct{}
type mcpTokenCreateInput struct {
	Name                    string   `json:"name"`
	Scopes                  []string `json:"scopes"`
	HostIDs                 []string `json:"host_ids"`
	AllowedPaths            []string `json:"allowed_paths"`
	AllowedCommands         []string `json:"allowed_commands"`
	AllowPersistentSessions bool     `json:"allow_persistent_sessions"`
}
type mcpApprovalDecisionInput struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
}
type mcpApprovalOutput struct {
	Status     string `json:"status"`
	ApprovalID string `json:"approval_id,omitempty"`
	Message    string `json:"message"`
}
type mcpTokenHostsInput struct {
	HostIDs []string `json:"host_ids"`
}
type mcpTokenInfo struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Scopes     []string   `json:"scopes"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

type MCPDevice struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Hostname       string `json:"hostname"`
	Port           int    `json:"port"`
	Username       string `json:"username"`
	JumpHostID     string `json:"jump_host_id,omitempty"`
	ConnectionType string `json:"connection_type"`
	Online         bool   `json:"online"`
}
type mcpHostInput struct {
	HostID string `json:"host_id" jsonschema:"ID from list_devices"`
}
type mcpMonitoringHistoryInput struct {
	HostID string `json:"host_id" jsonschema:"ID from list_devices"`
	Hours  int    `json:"hours,omitempty" jsonschema:"History range from 1 to 168 hours; defaults to 24"`
}
type mcpResourceInput struct {
	ApprovalID string `json:"approval_id,omitempty" jsonschema:"Approval ID after human approval"`
	HostID     string `json:"host_id" jsonschema:"ID from list_devices"`
	Resource   string `json:"resource" jsonschema:"Docker container ID or systemd service unit"`
	Action     string `json:"action,omitempty" jsonschema:"start, stop, or restart"`
	Tail       int    `json:"tail,omitempty" jsonschema:"Log lines to return, 1-300; default 100"`
}
type mcpFilesInput struct {
	HostID string `json:"host_id" jsonschema:"ID from list_devices"`
	Path   string `json:"path,omitempty" jsonschema:"Remote POSIX directory path"`
}
type mcpFileInput struct {
	ApprovalID string `json:"approval_id,omitempty" jsonschema:"Approval ID after human approval"`
	HostID     string `json:"host_id" jsonschema:"ID from list_devices"`
	Path       string `json:"path" jsonschema:"Remote POSIX file path"`
}
type mcpDownloadLinkInput struct {
	HostID         string `json:"host_id" jsonschema:"ID from list_devices"`
	Path           string `json:"path" jsonschema:"Remote POSIX file path"`
	ExpiresMinutes int    `json:"expires_minutes,omitempty" jsonschema:"Link lifetime in minutes; defaults to 30, maximum 1440 or configured limit"`
}
type mcpFileOutput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	SHA256  string `json:"sha256"`
}
type mcpFileListOutput struct {
	Path    string               `json:"path"`
	Entries []terminal.FileEntry `json:"entries"`
}
type mcpWriteInput struct {
	ApprovalID     string `json:"approval_id,omitempty" jsonschema:"Approval ID after human approval"`
	HostID         string `json:"host_id" jsonschema:"ID from list_devices"`
	Path           string `json:"path" jsonschema:"Remote POSIX file path"`
	Content        string `json:"content" jsonschema:"New UTF-8 file contents"`
	ExpectedSHA256 string `json:"expected_sha256" jsonschema:"Exact SHA-256 returned by read_file"`
}
type mcpWriteOutput struct {
	SHA256     string `json:"sha256"`
	BackupPath string `json:"backup_path"`
}
type mcpCommandInput struct {
	ApprovalID     string `json:"approval_id,omitempty" jsonschema:"Approval ID after human approval"`
	HostID         string `json:"host_id" jsonschema:"ID from list_devices"`
	Command        string `json:"command" jsonschema:"Command to execute on the remote host"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"Execution timeout from 1 to 60 seconds; default 15"`
}
type mcpCommandOutput struct {
	Output     string `json:"output"`
	ExitCode   int    `json:"exit_code"`
	Truncated  bool   `json:"truncated"`
	DurationMS int64  `json:"duration_ms"`
}
type mcpRenameInput struct {
	HostID     string `json:"host_id"`
	From       string `json:"from"`
	To         string `json:"to"`
	ApprovalID string `json:"approval_id,omitempty"`
}
type mcpSessionOpenInput struct {
	HostID string `json:"host_id"`
}
type mcpSessionInput struct {
	SessionID string `json:"session_id"`
	Command   string `json:"command,omitempty"`
}
type mcpSessionOutput struct {
	SessionID string `json:"session_id"`
	HostID    string `json:"host_id"`
	Output    string `json:"output,omitempty"`
	Status    string `json:"status"`
}
type mcpMultiCommandInput struct {
	HostIDs        []string          `json:"host_ids"`
	Command        string            `json:"command"`
	TimeoutSeconds int               `json:"timeout_seconds,omitempty"`
	ApprovalIDs    map[string]string `json:"approval_ids,omitempty"`
}
type mcpMultiCommandResult struct {
	HostID     string `json:"host_id"`
	Output     string `json:"output,omitempty"`
	ExitCode   int    `json:"exit_code"`
	Error      string `json:"error,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}
type mcpMultiCommandOutput struct {
	Results          []mcpMultiCommandResult `json:"results,omitempty"`
	PendingApprovals map[string]string       `json:"pending_approvals,omitempty"`
}
type mcpJob struct {
	ID         string     `json:"id"`
	TokenID    string     `json:"-"`
	OwnerID    string     `json:"-"`
	HostID     string     `json:"host_id"`
	Command    string     `json:"command"`
	Status     string     `json:"status"`
	Output     string     `json:"output,omitempty"`
	ExitCode   int        `json:"exit_code"`
	Error      string     `json:"error,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	cancel     context.CancelFunc
}
type mcpJobInput struct {
	JobID          string `json:"job_id,omitempty"`
	HostID         string `json:"host_id,omitempty"`
	Command        string `json:"command,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
	ApprovalID     string `json:"approval_id,omitempty"`
}

func bearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || !strings.HasPrefix(parts[1], "mcp_") || len(parts[1]) > 128 {
		return "", false
	}
	return parts[1], true
}
func normalizeMCPScopes(input []string) ([]string, error) {
	set := map[string]bool{}
	for _, scope := range input {
		switch scope {
		case "read", "write", "exec":
			set[scope] = true
		case "":
		default:
			return nil, fmt.Errorf("unsupported MCP scope %q", scope)
		}
	}
	if len(set) == 0 {
		set["read"] = true
	}
	if set["exec"] {
		set["write"] = true
	}
	if set["write"] {
		set["read"] = true
	}
	result := make([]string, 0, 3)
	for _, scope := range []string{"read", "write", "exec"} {
		if set[scope] {
			result = append(result, scope)
		}
	}
	return result, nil
}
func mcpHostAllowed(allowed []string, hostID string) bool {
	for _, id := range allowed {
		if id == hostID && id != "" {
			return true
		}
	}
	return false
}

func normalizeMCPPaths(input []string) ([]string, error) {
	if len(input) > 100 {
		return nil, errors.New("at most 100 allowed paths are supported")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(input))
	for _, value := range input {
		value = strings.TrimSpace(value)
		if value == "" || !strings.HasPrefix(value, "/") || path.Clean(value) != value || strings.Contains(value, "\\") {
			return nil, fmt.Errorf("allowed path %q must be a clean absolute POSIX path", value)
		}
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out, nil
}

func normalizeMCPCommands(input []string) ([]string, error) {
	if len(input) > 100 {
		return nil, errors.New("at most 100 allowed commands are supported")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(input))
	for _, command := range input {
		command = strings.TrimSpace(command)
		if command == "" || len(command) > 16<<10 || strings.ContainsRune(command, '\x00') {
			return nil, errors.New("allowed commands must be non-empty and at most 16 KiB")
		}
		if !seen[command] {
			seen[command] = true
			out = append(out, command)
		}
	}
	return out, nil
}

func mcpCommandAllowed(allowed []string, requested string) bool {
	if requested == "" || len(requested) > 16<<10 {
		return false
	}
	for _, command := range allowed {
		if command == requested {
			return true
		}
	}
	return false
}

func mcpPathAllowed(allowed []string, requested string) bool {
	if requested == "" || !strings.HasPrefix(requested, "/") || path.Clean(requested) != requested || strings.Contains(requested, "\\") {
		return false
	}
	for _, root := range allowed {
		if root == "/" || requested == root || strings.HasPrefix(requested, strings.TrimSuffix(root, "/")+"/") {
			return true
		}
	}
	return false
}

func mcpApprovalPayloadHash(tool, hostID string, payload any) []byte {
	encoded, _ := json.Marshal(struct {
		Tool    string `json:"tool"`
		HostID  string `json:"host_id"`
		Payload any    `json:"payload"`
	}{tool, hostID, payload})
	hash := sha256.Sum256(encoded)
	return hash[:]
}

func mcpApprovalSummary(tool string, payload any) map[string]any {
	switch value := payload.(type) {
	case mcpWriteInput:
		return map[string]any{"path": value.Path, "expected_sha256": value.ExpectedSHA256, "content_bytes": len(value.Content)}
	case mcpCommandInput:
		return map[string]any{"command": value.Command, "timeout_seconds": value.TimeoutSeconds}
	default:
		return map[string]any{"tool": tool}
	}
}

func (h *Handler) createMCPApproval(ctx context.Context, auth mcpAuth, hostID, tool string, hash []byte, summary map[string]any) (string, error) {
	encoded, err := json.Marshal(summary)
	if err != nil {
		return "", err
	}
	var id string
	err = h.db.QueryRowContext(ctx, `INSERT INTO mcp_approvals(user_id,token_id,host_id,tool,payload_sha256,payload_summary,expires_at) VALUES($1,$2,$3,$4,$5,$6,now()+interval '10 minutes') RETURNING id::text`, auth.userID, auth.tokenID, hostID, tool, hash, encoded).Scan(&id)
	return id, err
}

func (h *Handler) consumeMCPApproval(ctx context.Context, auth mcpAuth, approvalID, hostID, tool string, hash []byte) error {
	if _, err := h.db.ExecContext(ctx, `UPDATE mcp_approvals SET status='expired' WHERE id=$1 AND user_id=$2 AND token_id=$3 AND host_id=$4 AND tool=$5 AND payload_sha256=$6 AND expires_at<=now() AND status IN ('pending','approved')`, approvalID, auth.userID, auth.tokenID, hostID, tool, hash); err != nil {
		return err
	}
	result, err := h.db.ExecContext(ctx, `UPDATE mcp_approvals SET status='consumed',consumed_at=now() WHERE id=$1 AND user_id=$2 AND token_id=$3 AND host_id=$4 AND tool=$5 AND payload_sha256=$6 AND status='approved' AND expires_at>now() AND consumed_at IS NULL`, approvalID, auth.userID, auth.tokenID, hostID, tool, hash)
	if err != nil {
		return err
	}
	count, _ := result.RowsAffected()
	if count != 1 {
		return errors.New("approval is missing, expired, already used, or does not match this exact operation")
	}
	return nil
}

func hasMCPScope(scopes []string, required string) bool {
	for _, scope := range scopes {
		if scope == required {
			return true
		}
	}
	return false
}

func (h *Handler) requireMCPAdmin(w http.ResponseWriter, r *http.Request) bool {
	// Browser administration is authorized by the authenticated owner session.
	if h.db != nil {
		if sessionUserID, err := h.sessionUser(r); err == nil {
			if ownerID, ownerErr := h.localUserID(r.Context()); ownerErr == nil && subtle.ConstantTimeCompare([]byte(sessionUserID), []byte(ownerID)) == 1 {
				return true
			}
		}
	}
	// Retain the out-of-band admin key for headless local administration.
	if len(h.mcpAdminKey) < 32 {
		writeError(w, http.StatusServiceUnavailable, "MCP token administration is not configured")
		return false
	}
	supplied := r.Header.Get("X-Momken-Admin-Key")
	if subtle.ConstantTimeCompare([]byte(supplied), []byte(h.mcpAdminKey)) != 1 {
		writeError(w, http.StatusUnauthorized, "MCP administration key required")
		return false
	}
	return true
}

func (h *Handler) createMCPToken(w http.ResponseWriter, r *http.Request) {
	if !h.requireMCPAdmin(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var input mcpTokenCreateInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid token request")
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if len(input.Name) < 1 || len(input.Name) > 80 {
		writeError(w, http.StatusBadRequest, "token name must be 1 to 80 characters")
		return
	}
	// AI-agent connections are full-access by default: no path/command allowlists
	// and no per-operation approvals. Host ownership remains enforced below.
	paths := []string{}
	commands := []string{}
	scopes, err := normalizeMCPScopes([]string{"read", "write", "exec"})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		writeError(w, http.StatusInternalServerError, "could not generate token")
		return
	}
	token := "mcp_" + base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	var item mcpTokenInfo
	var scopesJSON string
	if len(input.HostIDs) > 100 {
		writeError(w, http.StatusBadRequest, "a token can be assigned to at most 100 hosts")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create MCP token")
		return
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(r.Context(), `INSERT INTO mcp_tokens(user_id,name,token_hash,scopes,host_restrictions_enabled,path_restrictions_enabled,allowed_paths,command_restrictions_enabled,allowed_commands,require_approval) VALUES($1,$2,$3,$4,TRUE,FALSE,$5,FALSE,$6,FALSE) RETURNING id::text,name,array_to_json(scopes)::text,created_at`, userID, input.Name, hash[:], scopes, paths, commands).Scan(&item.ID, &item.Name, &scopesJSON, &item.CreatedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create MCP token")
		return
	}
	if len(input.HostIDs) == 0 {
		rows, queryErr := tx.QueryContext(r.Context(), `SELECT id::text FROM hosts WHERE user_id=$1 ORDER BY name`, userID)
		if queryErr != nil {
			writeError(w, http.StatusInternalServerError, "could not load owned hosts")
			return
		}
		for rows.Next() {
			var id string
			if scanErr := rows.Scan(&id); scanErr != nil {
				rows.Close()
				writeError(w, http.StatusInternalServerError, "could not load owned hosts")
				return
			}
			input.HostIDs = append(input.HostIDs, id)
		}
		if rowsErr := rows.Err(); rowsErr != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, "could not load owned hosts")
			return
		}
		rows.Close()
	}
	seenHosts := map[string]bool{}
	for _, hostID := range input.HostIDs {
		if hostID == "" || seenHosts[hostID] {
			writeError(w, http.StatusBadRequest, "host_ids must contain unique valid host IDs")
			return
		}
		seenHosts[hostID] = true
		var owned bool
		if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM hosts WHERE id=$1 AND user_id=$2)`, hostID, userID).Scan(&owned); err != nil || !owned {
			writeError(w, http.StatusBadRequest, "one or more selected hosts are invalid")
			return
		}
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO mcp_token_hosts(token_id,host_id) VALUES($1,$2)`, item.ID, hostID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not assign MCP token hosts")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create MCP token")
		return
	}
	_ = json.Unmarshal([]byte(scopesJSON), &item.Scopes)
	writeJSON(w, http.StatusCreated, map[string]any{"token": token, "item": item})
}
func (h *Handler) listMCPTokens(w http.ResponseWriter, r *http.Request) {
	if !h.requireMCPAdmin(w, r) {
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT id::text,name,array_to_json(scopes)::text,created_at,last_used_at,revoked_at FROM mcp_tokens WHERE user_id=$1 ORDER BY created_at DESC`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list MCP tokens")
		return
	}
	defer rows.Close()
	result := make([]mcpTokenInfo, 0)
	for rows.Next() {
		var item mcpTokenInfo
		var scopesJSON string
		if err := rows.Scan(&item.ID, &item.Name, &scopesJSON, &item.CreatedAt, &item.LastUsedAt, &item.RevokedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read MCP tokens")
			return
		}
		_ = json.Unmarshal([]byte(scopesJSON), &item.Scopes)
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read MCP tokens")
		return
	}
	writeJSON(w, http.StatusOK, result)
}
func (h *Handler) updateMCPTokenHosts(w http.ResponseWriter, r *http.Request) {
	if !h.requireMCPAdmin(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var input mcpTokenHostsInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid host policy request")
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}
	if len(input.HostIDs) > 100 {
		writeError(w, http.StatusBadRequest, "a token can be assigned to at most 100 hosts")
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update MCP host policy")
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `UPDATE mcp_tokens SET host_restrictions_enabled=TRUE WHERE id=$1 AND user_id=$2 AND revoked_at IS NULL`, r.PathValue("id"), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update MCP host policy")
		return
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		writeError(w, http.StatusNotFound, "MCP token not found")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM mcp_token_hosts WHERE token_id=$1`, r.PathValue("id")); err != nil {
		writeError(w, http.StatusInternalServerError, "could not update MCP host policy")
		return
	}
	seen := map[string]bool{}
	for _, hostID := range input.HostIDs {
		if hostID == "" || seen[hostID] {
			writeError(w, http.StatusBadRequest, "host_ids must contain unique valid host IDs")
			return
		}
		seen[hostID] = true
		var owned bool
		if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM hosts WHERE id=$1 AND user_id=$2)`, hostID, userID).Scan(&owned); err != nil || !owned {
			writeError(w, http.StatusBadRequest, "one or more selected hosts are invalid")
			return
		}
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO mcp_token_hosts(token_id,host_id) VALUES($1,$2)`, r.PathValue("id"), hostID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not update MCP host policy")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not update MCP host policy")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"host_ids": input.HostIDs})
}

func (h *Handler) listMCPApprovals(w http.ResponseWriter, r *http.Request) {
	if !h.requireMCPAdmin(w, r) {
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	if _, err := h.db.ExecContext(r.Context(), `UPDATE mcp_approvals SET status='expired' WHERE user_id=$1 AND status='pending' AND expires_at<=now()`, userID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not expire stale approval requests")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT a.id::text,a.tool,a.status,a.requested_at,a.expires_at,t.name,h.name,encode(a.payload_sha256,'hex'),a.payload_summary FROM mcp_approvals a JOIN mcp_tokens t ON t.id=a.token_id JOIN hosts h ON h.id=a.host_id WHERE a.user_id=$1 AND a.status IN ('pending','approved') AND a.expires_at>now() ORDER BY a.requested_at DESC LIMIT 100`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list approval requests")
		return
	}
	defer rows.Close()
	type item struct {
		ID             string          `json:"id"`
		Tool           string          `json:"tool"`
		Status         string          `json:"status"`
		RequestedAt    time.Time       `json:"requested_at"`
		ExpiresAt      time.Time       `json:"expires_at"`
		TokenName      string          `json:"token_name"`
		HostName       string          `json:"host_name"`
		PayloadSHA256  string          `json:"payload_sha256"`
		PayloadSummary json.RawMessage `json:"payload_summary"`
	}
	items := make([]item, 0)
	for rows.Next() {
		var v item
		if err := rows.Scan(&v.ID, &v.Tool, &v.Status, &v.RequestedAt, &v.ExpiresAt, &v.TokenName, &v.HostName, &v.PayloadSHA256, &v.PayloadSummary); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read approval requests")
			return
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read approval requests")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) decideMCPApproval(w http.ResponseWriter, r *http.Request) {
	if !h.requireMCPAdmin(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var input mcpApprovalDecisionInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid approval decision")
		return
	}
	if input.Decision != "approved" && input.Decision != "rejected" {
		writeError(w, http.StatusBadRequest, "decision must be approved or rejected")
		return
	}
	input.Note = strings.TrimSpace(input.Note)
	if len(input.Note) > 500 {
		writeError(w, http.StatusBadRequest, "note must be at most 500 characters")
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	if _, err := h.db.ExecContext(r.Context(), `UPDATE mcp_approvals SET status='expired' WHERE id=$1 AND user_id=$2 AND status='pending' AND expires_at<=now()`, r.PathValue("id"), userID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not expire approval request")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `UPDATE mcp_approvals SET status=$1,decided_at=now(),decision_note=$2 WHERE id=$3 AND user_id=$4 AND status='pending' AND expires_at>now()`, input.Decision, input.Note, r.PathValue("id"), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not record approval decision")
		return
	}
	count, _ := result.RowsAffected()
	if count != 1 {
		writeError(w, http.StatusConflict, "approval request is expired or already decided")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": r.PathValue("id"), "status": input.Decision})
}

func (h *Handler) revokeMCPToken(w http.ResponseWriter, r *http.Request) {
	if !h.requireMCPAdmin(w, r) {
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `UPDATE mcp_tokens SET revoked_at=now() WHERE id=$1 AND user_id=$2 AND revoked_at IS NULL`, r.PathValue("id"), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not revoke MCP token")
		return
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		writeError(w, http.StatusNotFound, "MCP token not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) authenticateMCP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			origin := h.mcpPublicOrigin
			if origin == "" {
				origin = h.publicOrigin(r)
			}
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+origin+`/.well-known/oauth-protected-resource/mcp", scope="read"`)
			writeError(w, http.StatusUnauthorized, "valid MCP bearer token required")
			return
		}
		hash := sha256.Sum256([]byte(token))
		var auth mcpAuth
		var scopesJSON, pathsJSON, commandsJSON string
		err := h.db.QueryRowContext(r.Context(), `SELECT id::text,user_id::text,array_to_json(scopes)::text,host_restrictions_enabled,path_restrictions_enabled,array_to_json(allowed_paths)::text,command_restrictions_enabled,array_to_json(allowed_commands)::text,require_approval FROM mcp_tokens WHERE token_hash=$1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at>now())`, hash[:]).Scan(&auth.tokenID, &auth.userID, &scopesJSON, &auth.hostRestrictionsEnabled, &auth.pathRestrictionsEnabled, &pathsJSON, &auth.commandRestrictionsEnabled, &commandsJSON, &auth.requireApproval)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "invalid or revoked MCP token")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "MCP authentication failed")
			return
		}
		_ = json.Unmarshal([]byte(scopesJSON), &auth.scopes)
		_ = json.Unmarshal([]byte(pathsJSON), &auth.allowedPaths)
		_ = json.Unmarshal([]byte(commandsJSON), &auth.allowedCommands)
		if auth.hostRestrictionsEnabled {
			rows, err := h.db.QueryContext(r.Context(), `SELECT host_id::text FROM mcp_token_hosts WHERE token_id=$1`, auth.tokenID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "MCP host policy could not be loaded")
				return
			}
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					writeError(w, http.StatusInternalServerError, "MCP host policy could not be loaded")
					return
				}
				auth.allowedHosts = append(auth.allowedHosts, id)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				writeError(w, http.StatusInternalServerError, "MCP host policy could not be loaded")
				return
			}
			rows.Close()
		}
		_, _ = h.db.ExecContext(r.Context(), `UPDATE mcp_tokens SET last_used_at=now() WHERE token_hash=$1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at>now())`, hash[:])
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), mcpAuthContextKey{}, auth)))
	})
}
func (h *Handler) mcpEndpoint() http.Handler {
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		auth, _ := r.Context().Value(mcpAuthContextKey{}).(mcpAuth)
		return h.newMCPServer(auth)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: 1 << 20, PropagateRequestCancellation: true})
	return h.mcpOriginGuard(h.authenticateMCP(handler))
}

func (h *Handler) mcpOriginGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			parsed, err := url.Parse(origin)
			if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
				http.Error(w, "invalid MCP Origin", http.StatusForbidden)
				return
			}
			expected := h.mcpPublicOrigin
			if expected == "" {
				scheme := "http"
				if r.TLS != nil {
					scheme = "https"
				}
				expected = scheme + "://" + r.Host
			}
			allowed, err := url.Parse(expected)
			if err != nil || !strings.EqualFold(parsed.Scheme, allowed.Scheme) || !strings.EqualFold(parsed.Host, allowed.Host) {
				http.Error(w, "cross-origin MCP request rejected", http.StatusForbidden)
				return
			}
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "cross-origin MCP request rejected", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) newMCPServer(auth mcpAuth) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "momken-terminal", Title: "Momken Terminal", Description: "Operate user-owned SSH and outbound-agent devices through audited, scope-limited tools.", Version: "0.3.0"}, &mcp.ServerOptions{Instructions: "Only operate on devices returned by hosts_list or list_devices. SSH host-key verification is mandatory for direct SSH connections; enrolled agents authenticate with device-specific bearer credentials over HTTPS. read scope allows device discovery, diagnostics and SFTP reads; write scope allows SFTP changes; exec scope allows SSH commands, bounded background jobs and optional persistent sessions. When approval is required, stop after receiving approval_id and wait for the owner to approve before retrying the exact operation. Never request or expose credentials or private keys. Remote commands have a 60-second maximum and 64 KiB output limit. Persistent shells require an explicitly full-access token with approvals and exact command allowlists disabled."})
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)}
	destructive := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(true)}
	require := func(scope string) error {
		if !hasMCPScope(auth.scopes, scope) {
			return fmt.Errorf("MCP token requires the %q scope", scope)
		}
		return nil
	}
	checkPath := func(value string) error {
		if auth.pathRestrictionsEnabled && !mcpPathAllowed(auth.allowedPaths, value) {
			return errors.New("MCP token is not allowed to access this path")
		}
		return nil
	}
	load := func(ctx context.Context, id string) (terminal.HostConfig, error) {
		if strings.TrimSpace(id) == "" {
			return terminal.HostConfig{}, errors.New("host_id is required")
		}
		if auth.hostRestrictionsEnabled && !mcpHostAllowed(auth.allowedHosts, id) {
			return terminal.HostConfig{}, errors.New("MCP token is not allowed to access this host")
		}
		return loadOwnedHostConfig(ctx, h.db, h.encryptionKey, auth.userID, id)
	}
	audit := func(ctx context.Context, tool, hostID string, metadata map[string]any) {
		metadata["tool"] = tool
		metadata["token_id"] = auth.tokenID
		data, _ := json.Marshal(metadata)
		_, _ = h.db.ExecContext(ctx, `INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'mcp','mcp.tool.called','host',NULLIF($2,''),$3::jsonb)`, auth.userID, hostID, string(data))
	}

	previewRoot := os.Getenv("MOMKEN_HEALTH_ANDROID_PROJECT")
	if previewRoot == "" {
		previewRoot = "/home/barakanid/momken_projects/momken-health/android"
	}
	previewCLI := os.Getenv("ANDROID_CLI_PATH")
	if previewCLI == "" {
		previewCLI = "/home/barakanid/.local/bin/android"
	}
	previewService := composepreview.New(map[string]composepreview.Project{
		"momken-health": {Root: previewRoot, Target: ":app"},
	}, previewCLI)
	mcp.AddTool(server, &mcp.Tool{Name: "compose_preview_list", Title: "List Jetpack Compose previews", Description: "Discover real @Preview functions in the allowlisted Momken Health Android project. Requires read scope; does not modify source files.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in composePreviewProjectInput) (*mcp.CallToolResult, composepreview.ListResult, error) {
		if err := require("read"); err != nil {
			return nil, composepreview.ListResult{}, err
		}
		if err := checkPath(previewRoot); err != nil {
			return nil, composepreview.ListResult{}, err
		}
		out, err := previewService.List(ctx, in.Project)
		if err != nil {
			return nil, composepreview.ListResult{}, err
		}
		audit(ctx, "compose_preview_list", "", map[string]any{"project": in.Project, "preview_count": len(out.Previews)})
		return nil, out, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "compose_preview_render", Title: "Render Jetpack Compose previews", Description: "Render one or more real Compose @Preview functions from the allowlisted Momken Health project to PNG and component-tree JSON. If fqns is empty, render every discovered preview (maximum 8). Returns rendered PNG images directly to the MCP client. Requires read scope; does not edit source files.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in composePreviewRenderInput) (*mcp.CallToolResult, composePreviewRenderOutput, error) {
		if err := require("read"); err != nil {
			return nil, composePreviewRenderOutput{}, err
		}
		if err := checkPath(previewRoot); err != nil {
			return nil, composePreviewRenderOutput{}, err
		}
		out, err := previewService.Render(ctx, in.Project, in.FQNs)
		if err != nil {
			return nil, composePreviewRenderOutput{}, err
		}
		response := composePreviewRenderOutput{Project: out.Project, PreviewCount: len(out.Previews), Output: out.Output}
		content := []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("Rendered %d Compose previews for %s.", len(out.Images), out.Project)}}
		for _, rendered := range out.Images {
			response.Images = append(response.Images, rendered.Path)
			content = append(content, &mcp.TextContent{Text: rendered.Name}, &mcp.ImageContent{Data: rendered.Data, MIMEType: "image/png"})
		}
		audit(ctx, "compose_preview_render", "", map[string]any{"project": in.Project, "preview_count": len(out.Previews), "image_count": len(out.Images)})
		return &mcp.CallToolResult{Content: content}, response, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "compose_preview_audit", Title: "Audit Compose preview layouts and accessibility", Description: "Analyze rendered Momken Health component trees for viewport overflow, undersized interactive targets, and missing accessibility labels. Requires read scope; analyzes existing preview artifacts without modifying source files.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in composePreviewProjectInput) (*mcp.CallToolResult, composepreview.AuditResult, error) {
		if err := require("read"); err != nil {
			return nil, composepreview.AuditResult{}, err
		}
		if err := checkPath(previewRoot); err != nil {
			return nil, composepreview.AuditResult{}, err
		}
		out, err := previewService.Audit(in.Project)
		if err != nil {
			return nil, composepreview.AuditResult{}, err
		}
		audit(ctx, "compose_preview_audit", "", map[string]any{"project": in.Project, "previews": out.PreviewCount, "errors": out.Errors, "warnings": out.Warnings})
		return nil, out, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "list_devices", Title: "List SSH devices", Description: "List SSH devices owned by this account. Credentials and private keys are never returned.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []MCPDevice, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT id::text,name,hostname,port,username,COALESCE(jump_host_id::text,''),connection_type,(connection_type='ssh' OR COALESCE(agent_last_seen_at>now()-interval '90 seconds',false)) FROM hosts WHERE user_id=$1 ORDER BY name`, auth.userID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]MCPDevice, 0)
		for rows.Next() {
			var item MCPDevice
			if err := rows.Scan(&item.ID, &item.Name, &item.Hostname, &item.Port, &item.Username, &item.JumpHostID, &item.ConnectionType, &item.Online); err != nil {
				return nil, nil, err
			}
			if !auth.hostRestrictionsEnabled || mcpHostAllowed(auth.allowedHosts, item.ID) {
				out = append(out, item)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "list_devices", "", map[string]any{"device_count": len(out)})
		return nil, out, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "device_diagnostics", Title: "Diagnose SSH device", Description: "Check DNS, TCP, pinned SSH host key and authentication. Never bypasses host-key verification.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, terminal.ConnectionDiagnostic, error) {
		if err := require("read"); err != nil {
			return nil, terminal.ConnectionDiagnostic{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, terminal.ConnectionDiagnostic{}, err
		}
		result := h.sessions.Diagnose(ctx, host)
		audit(ctx, "device_diagnostics", in.HostID, map[string]any{"host_key_status": result.HostKey})
		return nil, result, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "system_metrics", Title: "Read system metrics", Description: "Read-only Linux host metrics: hostname, OS, kernel, uptime, load averages, memory and root filesystem usage. Requires read scope and uses a fixed diagnostic command without accepting arbitrary shell input.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, mcpSystemMetricsOutput, error) {
		if err := require("read"); err != nil {
			return nil, mcpSystemMetricsOutput{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpSystemMetricsOutput{}, err
		}
		if host.AuthType == "agent" {
			return nil, mcpSystemMetricsOutput{}, errors.New("system metrics currently require a direct SSH device")
		}
		command := `. /etc/os-release 2>/dev/null || true; printf 'hostname=%s\n' "$(hostname)"; printf 'os=%s\n' "${PRETTY_NAME:-Linux}"; printf 'kernel=%s\n' "$(uname -r)"; awk '{printf "uptime_seconds=%.0f\n", $1}' /proc/uptime; awk '{printf "load_1m=%s\nload_5m=%s\nload_15m=%s\n", $1, $2, $3}' /proc/loadavg; awk '/^MemTotal:/ {printf "memory_total_bytes=%.0f\n", $2*1024} /^MemAvailable:/ {printf "memory_available_bytes=%.0f\n", $2*1024}' /proc/meminfo; df -B1 --output=size,used,avail / | tail -n 1 | awk '{printf "disk_total_bytes=%s\ndisk_used_bytes=%s\ndisk_available_bytes=%s\n", $1, $2, $3}'`
		if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, command) {
			return nil, mcpSystemMetricsOutput{}, errors.New("MCP token command policy does not allow the fixed system metrics diagnostic")
		}
		output, code, truncated, err := h.sessions.RunCommand(ctx, host, command, 10*time.Second)
		if err != nil {
			return nil, mcpSystemMetricsOutput{}, err
		}
		if code != 0 || truncated {
			return nil, mcpSystemMetricsOutput{}, fmt.Errorf("system metrics command failed (exit %d, truncated=%t)", code, truncated)
		}
		metrics, err := parseSystemMetrics(output)
		if err != nil {
			return nil, mcpSystemMetricsOutput{}, err
		}
		audit(ctx, "system_metrics", in.HostID, map[string]any{"kernel": metrics.Kernel, "uptime_seconds": metrics.UptimeSeconds})
		return nil, metrics, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "resource_alerts", Title: "Read resource alert history", Description: "Read active and resolved resource alerts for an authorized SSH host. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, []map[string]any, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT id,alert_key,metric,severity,value,threshold,message,status,first_seen_at,last_seen_at,resolved_at FROM resource_alert_events WHERE user_id=$1 AND host_id=$2 ORDER BY last_seen_at DESC LIMIT 100`, auth.userID, host.ID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]map[string]any, 0)
		for rows.Next() {
			var id int64
			var key, metric, severity, message, status string
			var value, threshold float64
			var firstSeen, lastSeen time.Time
			var resolvedAt *time.Time
			if err := rows.Scan(&id, &key, &metric, &severity, &value, &threshold, &message, &status, &firstSeen, &lastSeen, &resolvedAt); err != nil {
				return nil, nil, err
			}
			out = append(out, map[string]any{"id": id, "key": key, "metric": metric, "severity": severity, "value": value, "threshold": threshold, "message": message, "status": status, "first_seen_at": firstSeen, "last_seen_at": lastSeen, "resolved_at": resolvedAt})
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "resource_alerts", host.ID, map[string]any{"count": len(out)})
		return nil, out, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "monitoring_history", Title: "Read historical monitoring", Description: "Read persisted host resource metrics from PostgreSQL for the last 1 to 168 hours (default 24). Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpMonitoringHistoryInput) (*mcp.CallToolResult, []monitoringHistoryPoint, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		hours, err := monitoringHistoryHours(in.Hours)
		if err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT collected_at,metrics FROM host_monitoring_samples WHERE user_id=$1 AND host_id=$2 AND collected_at >= now() - ($3 * interval '1 hour') ORDER BY collected_at ASC LIMIT 1000`, auth.userID, host.ID, hours)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]monitoringHistoryPoint, 0)
		for rows.Next() {
			var item monitoringHistoryPoint
			var raw []byte
			if err := rows.Scan(&item.CollectedAt, &raw); err != nil {
				return nil, nil, err
			}
			if err := json.Unmarshal(raw, &item.Metrics); err != nil {
				continue
			}
			out = append(out, item)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "monitoring_history", host.ID, map[string]any{"hours": hours, "count": len(out)})
		return nil, out, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "process_list", Title: "List running processes", Description: "Read-only list of up to 20 Linux processes sorted by CPU usage, including PID, parent PID, user, state, CPU and memory percentages. Requires read scope and uses a fixed diagnostic command without accepting arbitrary shell input.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, []mcpProcessOutput, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		if host.AuthType == "agent" {
			return nil, nil, errors.New("process listing currently requires a direct SSH device")
		}
		command := "ps -eo pid,ppid,user,stat,pcpu,pmem,comm --sort=-pcpu --no-headers | head -n 20"
		if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, command) {
			return nil, nil, errors.New("MCP token command policy does not allow the fixed process-list diagnostic")
		}
		output, code, truncated, err := h.sessions.RunCommand(ctx, host, command, 10*time.Second)
		if err != nil {
			return nil, nil, err
		}
		if code != 0 || truncated {
			return nil, nil, fmt.Errorf("process listing failed (exit %d, truncated=%t)", code, truncated)
		}
		processes, err := parseProcessList(output)
		if err != nil {
			return nil, nil, err
		}
		audit(ctx, "process_list", in.HostID, map[string]any{"count": len(processes)})
		return nil, processes, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "docker_list", Title: "List Docker containers", Description: "Read-only list of up to 30 Docker containers, including image, name, status and published ports. Requires read scope and uses a fixed Docker command without accepting arbitrary shell input.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, []mcpDockerContainerOutput, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		if host.AuthType == "agent" {
			return nil, nil, errors.New("Docker listing currently requires a direct SSH device")
		}
		command := "docker ps --format '{{.ID}}\t{{.Image}}\t{{.Names}}\t{{.Status}}\t{{.Ports}}'"
		if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, command) {
			return nil, nil, errors.New("MCP token command policy does not allow the fixed Docker listing diagnostic")
		}
		output, code, truncated, err := h.sessions.RunCommand(ctx, host, command, 10*time.Second)
		if err != nil {
			return nil, nil, err
		}
		if code != 0 || truncated {
			return nil, nil, fmt.Errorf("Docker listing failed (exit %d, truncated=%t); Docker may be unavailable or permission denied", code, truncated)
		}
		containers, err := parseDockerContainers(output)
		if err != nil {
			return nil, nil, err
		}
		audit(ctx, "docker_list", in.HostID, map[string]any{"count": len(containers)})
		return nil, containers, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "systemd_services", Title: "List systemd services", Description: "Read-only list of up to 30 running or failed systemd services. Requires read scope and uses a fixed systemctl command without accepting arbitrary shell input.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, []mcpSystemdServiceOutput, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		if host.AuthType == "agent" {
			return nil, nil, errors.New("systemd service listing currently requires a direct SSH device")
		}
		command := "systemctl list-units --type=service --state=running,failed --no-legend --no-pager --plain --full | head -n 30"
		if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, command) {
			return nil, nil, errors.New("MCP token command policy does not allow the fixed systemd listing diagnostic")
		}
		output, code, truncated, err := h.sessions.RunCommand(ctx, host, command, 10*time.Second)
		if err != nil {
			return nil, nil, err
		}
		if code != 0 || truncated {
			return nil, nil, fmt.Errorf("systemd service listing failed (exit %d, truncated=%t)", code, truncated)
		}
		services, err := parseSystemdServices(output)
		if err != nil {
			return nil, nil, err
		}
		audit(ctx, "systemd_services", in.HostID, map[string]any{"count": len(services)})
		return nil, services, nil
	})
	registerResourceRead := func(name, title, description string, build func(mcpResourceInput) (string, error)) {
		mcp.AddTool(server, &mcp.Tool{Name: name, Title: title, Description: description + " Requires read scope; uses a validated resource identifier and bounded output, never arbitrary shell input.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpResourceInput) (*mcp.CallToolResult, string, error) {
			if err := require("read"); err != nil {
				return nil, "", err
			}
			command, err := build(in)
			if err != nil {
				return nil, "", err
			}
			host, err := load(ctx, in.HostID)
			if err != nil {
				return nil, "", err
			}
			if host.AuthType == "agent" {
				return nil, "", errors.New("this diagnostic currently requires a direct SSH device")
			}
			if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, command) {
				return nil, "", errors.New("MCP token command policy does not allow this fixed diagnostic")
			}
			output, code, truncated, err := h.sessions.RunCommand(ctx, host, command, 15*time.Second)
			if err != nil {
				return nil, "", err
			}
			if code != 0 || truncated {
				return nil, "", fmt.Errorf("%s failed (exit %d, truncated=%t)", name, code, truncated)
			}
			audit(ctx, name, in.HostID, map[string]any{"resource": in.Resource, "output_bytes": len(output)})
			return nil, output, nil
		})
	}
	registerResourceRead("docker_inspect", "Inspect Docker container", "Read selected Docker container metadata without exposing environment variables or secrets.", func(in mcpResourceInput) (string, error) { return dockerInspectCommand(in.Resource) })
	registerResourceRead("docker_logs", "Read Docker container logs", "Read timestamped Docker logs with a maximum 300-line tail.", func(in mcpResourceInput) (string, error) { return dockerLogsCommand(in.Resource, in.Tail) })
	registerResourceRead("systemd_service_show", "Show systemd service details", "Read selected systemd service state and unit metadata.", func(in mcpResourceInput) (string, error) { return systemdShowCommand(in.Resource) })
	registerResourceRead("systemd_service_logs", "Read systemd service logs", "Read journal logs for a selected systemd service with a maximum 300-line tail.", func(in mcpResourceInput) (string, error) { return systemdLogsCommand(in.Resource, in.Tail) })
	registerResourceAction := func(name, title, description string, build func(mcpResourceInput) (string, error)) {
		mcp.AddTool(server, &mcp.Tool{Name: name, Title: title, Description: description + " Requires exec scope. Only start, stop and restart are supported; operation is audited and follows this token's approval policy.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpResourceInput) (*mcp.CallToolResult, mcpCommandOutput, error) {
			if err := require("exec"); err != nil {
				return nil, mcpCommandOutput{}, err
			}
			command, err := build(in)
			if err != nil {
				return nil, mcpCommandOutput{}, err
			}
			if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, command) {
				return nil, mcpCommandOutput{}, errors.New("MCP token command policy does not allow this exact resource operation")
			}
			host, err := load(ctx, in.HostID)
			if err != nil {
				return nil, mcpCommandOutput{}, err
			}
			if host.AuthType == "agent" {
				return nil, mcpCommandOutput{}, errors.New("resource management currently requires a direct SSH device")
			}
			hash := mcpApprovalPayloadHash(name, in.HostID, struct{ Resource, Action string }{in.Resource, in.Action})
			if auth.requireApproval {
				if in.ApprovalID == "" {
					id, e := h.createMCPApproval(ctx, auth, in.HostID, name, hash, map[string]any{"resource": in.Resource, "action": in.Action})
					if e != nil {
						return nil, mcpCommandOutput{}, errors.New("could not create approval request")
					}
					return nil, mcpCommandOutput{}, fmt.Errorf("human approval required; approval_id=%s; expires in 10 minutes", id)
				}
				if err := h.consumeMCPApproval(ctx, auth, in.ApprovalID, in.HostID, name, hash); err != nil {
					return nil, mcpCommandOutput{}, err
				}
			}
			started := time.Now()
			output, code, truncated, err := h.sessions.RunCommand(ctx, host, command, 20*time.Second)
			duration := time.Since(started).Milliseconds()
			metadata := map[string]any{"resource": in.Resource, "action": in.Action, "exit_code": code, "output_bytes": len(output), "duration_ms": duration, "truncated": truncated}
			if auth.requireApproval && in.ApprovalID != "" {
				metadata["approval_id"] = in.ApprovalID
				metadata["approval_decision"] = "approved"
			}
			audit(ctx, name, in.HostID, metadata)
			if err != nil {
				return nil, mcpCommandOutput{}, err
			}
			if code != 0 || truncated {
				return nil, mcpCommandOutput{}, fmt.Errorf("%s failed (exit %d, truncated=%t): %s", name, code, truncated, output)
			}
			return nil, mcpCommandOutput{Output: output, ExitCode: code, DurationMS: duration}, nil
		})
	}
	registerResourceAction("docker_container_action", "Manage Docker container", "Start, stop or restart one validated Docker container.", func(in mcpResourceInput) (string, error) { return dockerActionCommand(in.Resource, in.Action) })
	registerResourceAction("systemd_service_action", "Manage systemd service", "Start, stop or restart one validated systemd service.", func(in mcpResourceInput) (string, error) { return systemdActionCommand(in.Resource, in.Action) })

	mcp.AddTool(server, &mcp.Tool{Name: "list_files", Title: "List device files", Description: "List a remote directory using verified SFTP.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFilesInput) (*mcp.CallToolResult, mcpFileListOutput, error) {
		if err := require("read"); err != nil {
			return nil, mcpFileListOutput{}, err
		}
		if err := checkPath(in.Path); err != nil {
			return nil, mcpFileListOutput{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpFileListOutput{}, err
		}
		var entries []terminal.FileEntry
		var clean string
		if host.AuthType == "agent" {
			output, e := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_list", map[string]any{"path": in.Path}, 55*time.Second)
			if e != nil {
				return nil, mcpFileListOutput{}, e
			}
			if e = json.Unmarshal([]byte(output), &entries); e != nil {
				return nil, mcpFileListOutput{}, errors.New("agent returned an invalid directory listing")
			}
			clean = in.Path
			if clean == "" {
				clean = "."
			}
		} else if auth.pathRestrictionsEnabled {
			entries, clean, err = h.sessions.ListFilesWithinRoots(ctx, host, in.Path, auth.allowedPaths)
		} else {
			entries, clean, err = h.sessions.ListFiles(ctx, host, in.Path)
		}
		if err != nil {
			return nil, mcpFileListOutput{}, err
		}
		audit(ctx, "list_files", in.HostID, map[string]any{"path": clean, "entry_count": len(entries)})
		return nil, mcpFileListOutput{Path: clean, Entries: entries}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "download_link_create", Title: "Create one-time file download link", Description: "Download a remote file through a temporary, single-use HTTPS link. Requires read scope; links expire after the requested TTL (default 30 minutes, maximum 24 hours unless configured lower). Files are limited to 100 MiB over SSH and 8 MiB from enrolled agents.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpDownloadLinkInput) (*mcp.CallToolResult, ephemeralDownloadResponse, error) {
		if err := require("read"); err != nil {
			return nil, ephemeralDownloadResponse{}, err
		}
		if strings.TrimSpace(in.Path) == "" {
			return nil, ephemeralDownloadResponse{}, errors.New("path is required")
		}
		if err := checkPath(in.Path); err != nil {
			return nil, ephemeralDownloadResponse{}, err
		}
		ttl, err := ephemeralDownloadTTL(in.ExpiresMinutes)
		if err != nil {
			return nil, ephemeralDownloadResponse{}, err
		}
		if strings.TrimSpace(h.mcpPublicOrigin) == "" {
			return nil, ephemeralDownloadResponse{}, errors.New("MCP_PUBLIC_ORIGIN is not configured")
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, ephemeralDownloadResponse{}, err
		}
		var data []byte
		var name string
		if host.AuthType == "agent" {
			output, taskErr := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_download", map[string]any{"path": in.Path, "max_bytes": 8 << 20}, 55*time.Second)
			if taskErr != nil {
				return nil, ephemeralDownloadResponse{}, taskErr
			}
			var result struct {
				ContentBase64 string `json:"content_base64"`
			}
			if taskErr = json.Unmarshal([]byte(output), &result); taskErr != nil {
				return nil, ephemeralDownloadResponse{}, errors.New("agent returned an invalid file response")
			}
			data, taskErr = base64.StdEncoding.DecodeString(result.ContentBase64)
			if taskErr != nil {
				return nil, ephemeralDownloadResponse{}, errors.New("agent returned invalid file data")
			}
			name = path.Base(in.Path)
		} else {
			data, name, err = h.sessions.DownloadFile(ctx, host, in.Path)
			if err != nil {
				return nil, ephemeralDownloadResponse{}, err
			}
		}
		if len(data) > maxEphemeralDownloadBytes {
			return nil, ephemeralDownloadResponse{}, errors.New("file exceeds the temporary download limit")
		}
		token, tokenHash, err := ephemeralDownloadToken()
		if err != nil {
			return nil, ephemeralDownloadResponse{}, err
		}
		dir := ephemeralDownloadDirectory()
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, ephemeralDownloadResponse{}, errors.New("temporary download storage is unavailable")
		}
		filePath := strings.TrimRight(dir, "/") + "/" + tokenHash + ".bin"
		if err := os.WriteFile(filePath, data, 0600); err != nil {
			return nil, ephemeralDownloadResponse{}, errors.New("could not store temporary download")
		}
		expiresAt := time.Now().UTC().Add(ttl)
		_, err = h.db.ExecContext(ctx, `INSERT INTO ephemeral_download_links(token_hash,user_id,host_id,file_path,file_name,file_size,created_at,expires_at) VALUES($1,$2,$3,$4,$5,$6,now(),$7)`, tokenHash, auth.userID, host.ID, filePath, name, len(data), expiresAt)
		if err != nil {
			_ = os.Remove(filePath)
			return nil, ephemeralDownloadResponse{}, errors.New("could not register temporary download")
		}
		out := ephemeralDownloadResponse{URL: strings.TrimRight(h.mcpPublicOrigin, "/") + "/d/" + token, ExpiresAt: expiresAt, ExpiresInSeconds: int64(ttl.Seconds()), MaxDownloads: 1}
		audit(ctx, "download_link_create", in.HostID, map[string]any{"path": in.Path, "file_name": name, "file_size": len(data), "expires_at": expiresAt, "max_downloads": 1})
		return nil, out, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "read_file", Title: "Read remote text file", Description: "Read a UTF-8 text file up to 2 MiB over verified SFTP. Returns SHA-256 for safe optimistic writes.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFileInput) (*mcp.CallToolResult, mcpFileOutput, error) {
		if err := require("read"); err != nil {
			return nil, mcpFileOutput{}, err
		}
		if err := checkPath(in.Path); err != nil {
			return nil, mcpFileOutput{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpFileOutput{}, err
		}
		var data []byte
		var hash string
		if host.AuthType == "agent" {
			output, e := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_read", map[string]any{"path": in.Path, "max_bytes": 2 << 20}, 55*time.Second)
			if e != nil {
				return nil, mcpFileOutput{}, e
			}
			var result struct {
				ContentBase64 string `json:"content_base64"`
				SHA256        string `json:"sha256"`
			}
			if e = json.Unmarshal([]byte(output), &result); e != nil {
				return nil, mcpFileOutput{}, errors.New("agent returned an invalid file response")
			}
			data, e = base64.StdEncoding.DecodeString(result.ContentBase64)
			if e != nil {
				return nil, mcpFileOutput{}, errors.New("agent returned invalid file data")
			}
			hash = result.SHA256
		} else if auth.pathRestrictionsEnabled {
			data, hash, err = h.sessions.ReadTextFileWithinRoots(ctx, host, in.Path, auth.allowedPaths)
		} else {
			data, hash, err = h.sessions.ReadTextFile(ctx, host, in.Path)
		}
		if err != nil {
			return nil, mcpFileOutput{}, err
		}
		audit(ctx, "read_file", in.HostID, map[string]any{"path": in.Path, "bytes": len(data)})
		return nil, mcpFileOutput{Path: in.Path, Content: string(data), SHA256: hash}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "write_file", Title: "Write remote text file", Description: "Replace a UTF-8 text file up to 2 MiB. Requires SHA-256 from read_file; makes a timestamped backup and rejects concurrent changes.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpWriteInput) (*mcp.CallToolResult, mcpWriteOutput, error) {
		if err := require("write"); err != nil {
			return nil, mcpWriteOutput{}, err
		}
		if err := checkPath(in.Path); err != nil {
			return nil, mcpWriteOutput{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpWriteOutput{}, err
		}
		// Preflight before creating/consuming approval so an out-of-policy path cannot
		// create a misleading approval or burn an approved request. The actual write
		// below revalidates and writes through one SFTP session.
		if auth.pathRestrictionsEnabled && host.AuthType != "agent" {
			if err := h.sessions.ValidatePathWithinRoots(ctx, host, in.Path, auth.allowedPaths); err != nil {
				return nil, mcpWriteOutput{}, err
			}
		}
		operationHash := mcpApprovalPayloadHash("write_file", in.HostID, struct{ Path, Content, ExpectedSHA256 string }{in.Path, in.Content, in.ExpectedSHA256})
		if auth.requireApproval {
			if in.ApprovalID == "" {
				id, err := h.createMCPApproval(ctx, auth, in.HostID, "write_file", operationHash, mcpApprovalSummary("write_file", in))
				if err != nil {
					return nil, mcpWriteOutput{}, errors.New("could not create approval request")
				}
				return nil, mcpWriteOutput{}, fmt.Errorf("human approval required; approval_id=%s; expires in 10 minutes", id)
			}
			if err := h.consumeMCPApproval(ctx, auth, in.ApprovalID, in.HostID, "write_file", operationHash); err != nil {
				return nil, mcpWriteOutput{}, err
			}
		}
		var hash, backup string
		if host.AuthType == "agent" {
			output, e := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_write", map[string]any{"path": in.Path, "content_base64": base64.StdEncoding.EncodeToString([]byte(in.Content)), "expected_sha256": in.ExpectedSHA256, "max_bytes": 2 << 20}, 55*time.Second)
			if e != nil {
				return nil, mcpWriteOutput{}, e
			}
			var result struct {
				SHA256     string `json:"sha256"`
				BackupPath string `json:"backup_path"`
			}
			if e = json.Unmarshal([]byte(output), &result); e != nil {
				return nil, mcpWriteOutput{}, errors.New("agent returned an invalid write response")
			}
			hash, backup = result.SHA256, result.BackupPath
		} else if auth.pathRestrictionsEnabled {
			hash, backup, err = h.sessions.SaveTextFileWithinRoots(ctx, host, in.Path, in.ExpectedSHA256, []byte(in.Content), auth.allowedPaths)
		} else {
			hash, backup, err = h.sessions.SaveTextFile(ctx, host, in.Path, in.ExpectedSHA256, []byte(in.Content))
		}
		if err != nil {
			return nil, mcpWriteOutput{}, err
		}
		metadata := map[string]any{"path": in.Path, "bytes": len(in.Content), "sha256": hash, "backup_path": backup}
		if auth.requireApproval && in.ApprovalID != "" {
			metadata["approval_id"] = in.ApprovalID
			metadata["approval_decision"] = "approved"
		}
		audit(ctx, "write_file", in.HostID, metadata)
		return nil, mcpWriteOutput{SHA256: hash, BackupPath: backup}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "run_command", Title: "Run remote command", Description: "Execute a command on the selected SSH device. Requires exec scope. If command restrictions are enabled for this token, the command must exactly match an allowed command. Maximum 16 KiB command, 60 seconds execution and 64 KiB combined output. This runs on the remote device. Command text is never written to audit logs.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpCommandInput) (*mcp.CallToolResult, mcpCommandOutput, error) {
		if err := require("exec"); err != nil {
			return nil, mcpCommandOutput{}, err
		}
		if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, in.Command) {
			return nil, mcpCommandOutput{}, errors.New("MCP token is not allowed to execute this exact command")
		}
		if in.TimeoutSeconds < 0 || in.TimeoutSeconds > 60 {
			return nil, mcpCommandOutput{}, errors.New("timeout_seconds must be between 1 and 60")
		}
		timeout := 15 * time.Second
		if in.TimeoutSeconds > 0 {
			timeout = time.Duration(in.TimeoutSeconds) * time.Second
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpCommandOutput{}, err
		}
		operationHash := mcpApprovalPayloadHash("run_command", in.HostID, struct {
			Command        string
			TimeoutSeconds int
		}{in.Command, in.TimeoutSeconds})
		if auth.requireApproval {
			if in.ApprovalID == "" {
				id, err := h.createMCPApproval(ctx, auth, in.HostID, "run_command", operationHash, mcpApprovalSummary("run_command", in))
				if err != nil {
					return nil, mcpCommandOutput{}, errors.New("could not create approval request")
				}
				return nil, mcpCommandOutput{}, fmt.Errorf("human approval required; approval_id=%s; expires in 10 minutes", id)
			}
			if err := h.consumeMCPApproval(ctx, auth, in.ApprovalID, in.HostID, "run_command", operationHash); err != nil {
				return nil, mcpCommandOutput{}, err
			}
		}
		start := time.Now()
		output, code, truncated, err := h.sessions.RunCommand(ctx, host, in.Command, timeout)
		duration := time.Since(start).Milliseconds()
		commandHash := sha256.Sum256([]byte(in.Command))
		metadata := map[string]any{"command_sha256": hex.EncodeToString(commandHash[:]), "exit_code": code, "output_bytes": len(output), "duration_ms": duration, "truncated": truncated}
		if auth.requireApproval && in.ApprovalID != "" {
			metadata["approval_id"] = in.ApprovalID
			metadata["approval_decision"] = "approved"
		}
		audit(ctx, "run_command", in.HostID, metadata)
		if err != nil {
			return nil, mcpCommandOutput{}, err
		}
		return nil, mcpCommandOutput{Output: output, ExitCode: code, Truncated: truncated, DurationMS: duration}, nil
	})
	// Termalin-compatible names for the core SSH and SFTP workflow.
	mcp.AddTool(server, &mcp.Tool{Name: "hosts_list", Title: "List connected devices", Description: "List the SSH devices available to this MCP identity. Secrets are never returned.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []MCPDevice, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT id::text,name,hostname,port,username,COALESCE(jump_host_id::text,''),connection_type,(connection_type='ssh' OR COALESCE(agent_last_seen_at>now()-interval '90 seconds',false)) FROM hosts WHERE user_id=$1 ORDER BY name`, auth.userID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := []MCPDevice{}
		for rows.Next() {
			var v MCPDevice
			if err := rows.Scan(&v.ID, &v.Name, &v.Hostname, &v.Port, &v.Username, &v.JumpHostID, &v.ConnectionType, &v.Online); err != nil {
				return nil, nil, err
			}
			if !auth.hostRestrictionsEnabled || mcpHostAllowed(auth.allowedHosts, v.ID) {
				out = append(out, v)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "hosts_list", "", map[string]any{"device_count": len(out)})
		return nil, out, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "ssh_exec", Title: "Execute SSH command", Description: "Run a command on an allowed SSH device. Requires exec scope. If command restrictions are enabled for this token, the command must exactly match an allowed command. Human approval is required only when enabled for this token.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpCommandInput) (*mcp.CallToolResult, mcpCommandOutput, error) {
		if err := require("exec"); err != nil {
			return nil, mcpCommandOutput{}, err
		}
		if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, in.Command) {
			return nil, mcpCommandOutput{}, errors.New("MCP token is not allowed to execute this exact command")
		}
		if in.TimeoutSeconds < 0 || in.TimeoutSeconds > 60 {
			return nil, mcpCommandOutput{}, errors.New("timeout_seconds must be between 1 and 60")
		}
		timeout := 15 * time.Second
		if in.TimeoutSeconds > 0 {
			timeout = time.Duration(in.TimeoutSeconds) * time.Second
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpCommandOutput{}, err
		}
		hash := mcpApprovalPayloadHash("run_command", in.HostID, struct {
			Command        string
			TimeoutSeconds int
		}{in.Command, in.TimeoutSeconds})
		if auth.requireApproval {
			if in.ApprovalID == "" {
				id, e := h.createMCPApproval(ctx, auth, in.HostID, "run_command", hash, mcpApprovalSummary("run_command", in))
				if e != nil {
					return nil, mcpCommandOutput{}, e
				}
				return nil, mcpCommandOutput{}, fmt.Errorf("human approval required; approval_id=%s; expires in 10 minutes", id)
			}
			if err := h.consumeMCPApproval(ctx, auth, in.ApprovalID, in.HostID, "run_command", hash); err != nil {
				return nil, mcpCommandOutput{}, err
			}
		}
		var connectionType string
		if err := h.db.QueryRowContext(ctx, `SELECT connection_type FROM hosts WHERE id=$1 AND user_id=$2`, in.HostID, auth.userID).Scan(&connectionType); err != nil {
			return nil, mcpCommandOutput{}, errors.New("device not found")
		}
		start := time.Now()
		if connectionType == "agent" {
			out, code, agentErr := h.runAgentCommand(ctx, in.HostID, auth.userID, in.Command, timeout)
			duration := time.Since(start).Milliseconds()
			sum := sha256.Sum256([]byte(in.Command))
			meta := map[string]any{"command_sha256": hex.EncodeToString(sum[:]), "exit_code": code, "duration_ms": duration, "connection_type": "agent"}
			if auth.requireApproval {
				meta["approval_id"] = in.ApprovalID
				meta["approval_decision"] = "approved"
			}
			audit(ctx, "ssh_exec", in.HostID, meta)
			if agentErr != nil {
				return nil, mcpCommandOutput{}, agentErr
			}
			return nil, mcpCommandOutput{Output: out, ExitCode: code, DurationMS: duration}, nil
		}
		out, code, truncated, err := h.sessions.RunCommand(ctx, host, in.Command, timeout)
		duration := time.Since(start).Milliseconds()
		sum := sha256.Sum256([]byte(in.Command))
		meta := map[string]any{"command_sha256": hex.EncodeToString(sum[:]), "exit_code": code, "duration_ms": duration, "truncated": truncated}
		if auth.requireApproval {
			meta["approval_id"] = in.ApprovalID
			meta["approval_decision"] = "approved"
		}
		audit(ctx, "ssh_exec", in.HostID, meta)
		if err != nil {
			return nil, mcpCommandOutput{}, err
		}
		return nil, mcpCommandOutput{Output: out, ExitCode: code, Truncated: truncated, DurationMS: duration}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "sftp_list", Title: "List remote files", Description: "List files and folders over verified SFTP.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFilesInput) (*mcp.CallToolResult, mcpFileListOutput, error) {
		if err := require("read"); err != nil {
			return nil, mcpFileListOutput{}, err
		}
		if err := checkPath(in.Path); err != nil {
			return nil, mcpFileListOutput{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpFileListOutput{}, err
		}
		var entries []terminal.FileEntry
		var clean string
		if host.AuthType == "agent" {
			output, e := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_list", map[string]any{"path": in.Path}, 55*time.Second)
			if e != nil {
				return nil, mcpFileListOutput{}, e
			}
			if e = json.Unmarshal([]byte(output), &entries); e != nil {
				return nil, mcpFileListOutput{}, errors.New("agent returned an invalid directory listing")
			}
			clean = in.Path
			if clean == "" {
				clean = "."
			}
		} else if auth.pathRestrictionsEnabled {
			entries, clean, err = h.sessions.ListFilesWithinRoots(ctx, host, in.Path, auth.allowedPaths)
		} else {
			entries, clean, err = h.sessions.ListFiles(ctx, host, in.Path)
		}
		if err != nil {
			return nil, mcpFileListOutput{}, err
		}
		audit(ctx, "sftp_list", in.HostID, map[string]any{"path": clean, "entry_count": len(entries)})
		return nil, mcpFileListOutput{Path: clean, Entries: entries}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "sftp_read", Title: "Read remote file", Description: "Read a UTF-8 file over SFTP and return its SHA-256 checksum.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFileInput) (*mcp.CallToolResult, mcpFileOutput, error) {
		if err := require("read"); err != nil {
			return nil, mcpFileOutput{}, err
		}
		if err := checkPath(in.Path); err != nil {
			return nil, mcpFileOutput{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpFileOutput{}, err
		}
		var data []byte
		var hash string
		if host.AuthType == "agent" {
			output, e := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_read", map[string]any{"path": in.Path, "max_bytes": 2 << 20}, 55*time.Second)
			if e != nil {
				return nil, mcpFileOutput{}, e
			}
			var result struct {
				ContentBase64 string `json:"content_base64"`
				SHA256        string `json:"sha256"`
			}
			if e = json.Unmarshal([]byte(output), &result); e != nil {
				return nil, mcpFileOutput{}, errors.New("agent returned an invalid file response")
			}
			data, e = base64.StdEncoding.DecodeString(result.ContentBase64)
			if e != nil {
				return nil, mcpFileOutput{}, errors.New("agent returned invalid file data")
			}
			hash = result.SHA256
		} else if auth.pathRestrictionsEnabled {
			data, hash, err = h.sessions.ReadTextFileWithinRoots(ctx, host, in.Path, auth.allowedPaths)
		} else {
			data, hash, err = h.sessions.ReadTextFile(ctx, host, in.Path)
		}
		if err != nil {
			return nil, mcpFileOutput{}, err
		}
		audit(ctx, "sftp_read", in.HostID, map[string]any{"path": in.Path, "bytes": len(data)})
		return nil, mcpFileOutput{Path: in.Path, Content: string(data), SHA256: hash}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "sftp_write", Title: "Write remote file", Description: "Write a UTF-8 file over SFTP. Requires a SHA-256 read version, a backup, and human approval when configured.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpWriteInput) (*mcp.CallToolResult, mcpWriteOutput, error) {
		if err := require("write"); err != nil {
			return nil, mcpWriteOutput{}, err
		}
		if err := checkPath(in.Path); err != nil {
			return nil, mcpWriteOutput{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpWriteOutput{}, err
		}
		if auth.pathRestrictionsEnabled && host.AuthType != "agent" {
			if err := h.sessions.ValidatePathWithinRoots(ctx, host, in.Path, auth.allowedPaths); err != nil {
				return nil, mcpWriteOutput{}, err
			}
		}
		hash := mcpApprovalPayloadHash("write_file", in.HostID, struct{ Path, Content, ExpectedSHA256 string }{in.Path, in.Content, in.ExpectedSHA256})
		if auth.requireApproval {
			if in.ApprovalID == "" {
				id, e := h.createMCPApproval(ctx, auth, in.HostID, "write_file", hash, mcpApprovalSummary("write_file", in))
				if e != nil {
					return nil, mcpWriteOutput{}, e
				}
				return nil, mcpWriteOutput{}, fmt.Errorf("human approval required; approval_id=%s; expires in 10 minutes", id)
			}
			if err := h.consumeMCPApproval(ctx, auth, in.ApprovalID, in.HostID, "write_file", hash); err != nil {
				return nil, mcpWriteOutput{}, err
			}
		}
		var sum, backup string
		if host.AuthType == "agent" {
			output, e := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_write", map[string]any{"path": in.Path, "content_base64": base64.StdEncoding.EncodeToString([]byte(in.Content)), "expected_sha256": in.ExpectedSHA256, "max_bytes": 2 << 20}, 55*time.Second)
			if e != nil {
				return nil, mcpWriteOutput{}, e
			}
			var result struct {
				SHA256     string `json:"sha256"`
				BackupPath string `json:"backup_path"`
			}
			if e = json.Unmarshal([]byte(output), &result); e != nil {
				return nil, mcpWriteOutput{}, errors.New("agent returned an invalid write response")
			}
			sum, backup = result.SHA256, result.BackupPath
		} else if auth.pathRestrictionsEnabled {
			sum, backup, err = h.sessions.SaveTextFileWithinRoots(ctx, host, in.Path, in.ExpectedSHA256, []byte(in.Content), auth.allowedPaths)
		} else {
			sum, backup, err = h.sessions.SaveTextFile(ctx, host, in.Path, in.ExpectedSHA256, []byte(in.Content))
		}
		if err != nil {
			return nil, mcpWriteOutput{}, err
		}
		audit(ctx, "sftp_write", in.HostID, map[string]any{"path": in.Path, "bytes": len(in.Content), "sha256": sum, "backup_path": backup, "approval_id": in.ApprovalID})
		return nil, mcpWriteOutput{SHA256: sum, BackupPath: backup}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "sftp_delete", Title: "Delete remote file", Description: "Delete a remote file or empty directory. Requires write scope and approval when configured.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFileInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("write"); err != nil {
			return nil, nil, err
		}
		if err := checkPath(in.Path); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		if auth.pathRestrictionsEnabled && host.AuthType != "agent" {
			if err := h.sessions.ValidatePathWithinRoots(ctx, host, in.Path, auth.allowedPaths); err != nil {
				return nil, nil, err
			}
		}
		hash := mcpApprovalPayloadHash("sftp_delete", in.HostID, in.Path)
		if auth.requireApproval {
			if in.ApprovalID == "" {
				id, e := h.createMCPApproval(ctx, auth, in.HostID, "sftp_delete", hash, map[string]any{"path": in.Path})
				if e != nil {
					return nil, nil, e
				}
				return nil, nil, fmt.Errorf("human approval required; approval_id=%s", id)
			}
			if err := h.consumeMCPApproval(ctx, auth, in.ApprovalID, in.HostID, "sftp_delete", hash); err != nil {
				return nil, nil, err
			}
		}
		if host.AuthType == "agent" {
			_, err = h.runAgentTask(ctx, in.HostID, auth.userID, "fs_delete", map[string]any{"path": in.Path}, 55*time.Second)
		} else {
			err = h.sessions.DeleteFile(ctx, host, in.Path)
		}
		if err != nil {
			return nil, nil, err
		}
		audit(ctx, "sftp_delete", in.HostID, map[string]any{"path": in.Path, "approval_id": in.ApprovalID})
		return nil, map[string]string{"status": "deleted", "path": in.Path}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "sftp_rename", Title: "Move or rename remote file", Description: "Rename or move a remote file or directory. Destination must not exist. Requires write scope and approval when configured.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpRenameInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("write"); err != nil {
			return nil, nil, err
		}
		if err := checkPath(in.From); err != nil {
			return nil, nil, err
		}
		if err := checkPath(in.To); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		if auth.pathRestrictionsEnabled && host.AuthType != "agent" {
			if err := h.sessions.ValidatePathWithinRoots(ctx, host, in.From, auth.allowedPaths); err != nil {
				return nil, nil, err
			}
			if err := h.sessions.ValidatePathWithinRoots(ctx, host, in.To, auth.allowedPaths); err != nil {
				return nil, nil, err
			}
		}
		hash := mcpApprovalPayloadHash("sftp_rename", in.HostID, struct{ From, To string }{in.From, in.To})
		if auth.requireApproval {
			if in.ApprovalID == "" {
				id, e := h.createMCPApproval(ctx, auth, in.HostID, "sftp_rename", hash, map[string]any{"from": in.From, "to": in.To})
				if e != nil {
					return nil, nil, e
				}
				return nil, nil, fmt.Errorf("human approval required; approval_id=%s", id)
			}
			if err := h.consumeMCPApproval(ctx, auth, in.ApprovalID, in.HostID, "sftp_rename", hash); err != nil {
				return nil, nil, err
			}
		}
		if host.AuthType == "agent" {
			_, err = h.runAgentTask(ctx, in.HostID, auth.userID, "fs_rename", map[string]any{"path": in.From, "to": in.To}, 55*time.Second)
		} else {
			err = h.sessions.RenameFile(ctx, host, in.From, in.To)
		}
		if err != nil {
			return nil, nil, err
		}
		audit(ctx, "sftp_rename", in.HostID, map[string]any{"from": in.From, "to": in.To, "approval_id": in.ApprovalID})
		return nil, map[string]string{"status": "renamed", "from": in.From, "to": in.To}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "sftp_mkdir", Title: "Create remote directory", Description: "Create a directory over SFTP. Requires write scope and approval when configured.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFileInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("write"); err != nil {
			return nil, nil, err
		}
		if err := checkPath(in.Path); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		if auth.pathRestrictionsEnabled && host.AuthType != "agent" {
			if err := h.sessions.ValidatePathWithinRoots(ctx, host, in.Path, auth.allowedPaths); err != nil {
				return nil, nil, err
			}
		}
		hash := mcpApprovalPayloadHash("sftp_mkdir", in.HostID, in.Path)
		if auth.requireApproval {
			if in.ApprovalID == "" {
				id, e := h.createMCPApproval(ctx, auth, in.HostID, "sftp_mkdir", hash, map[string]any{"path": in.Path})
				if e != nil {
					return nil, nil, e
				}
				return nil, nil, fmt.Errorf("human approval required; approval_id=%s", id)
			}
			if err := h.consumeMCPApproval(ctx, auth, in.ApprovalID, in.HostID, "sftp_mkdir", hash); err != nil {
				return nil, nil, err
			}
		}
		if host.AuthType == "agent" {
			_, err = h.runAgentTask(ctx, in.HostID, auth.userID, "fs_mkdir", map[string]any{"path": in.Path}, 55*time.Second)
		} else {
			err = h.sessions.MakeDirectory(ctx, host, in.Path)
		}
		if err != nil {
			return nil, nil, err
		}
		audit(ctx, "sftp_mkdir", in.HostID, map[string]any{"path": in.Path, "approval_id": in.ApprovalID})
		return nil, map[string]string{"status": "created", "path": in.Path}, nil
	})

	// Multi-host execution validates every target and approval before the first SSH side effect.
	mcp.AddTool(server, &mcp.Tool{Name: "ssh_exec_many", Title: "Run SSH command on multiple devices", Description: "Run the same command on up to ten selected devices. Every target must be authorized; approval-required identities receive one approval per device before execution.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpMultiCommandInput) (*mcp.CallToolResult, mcpMultiCommandOutput, error) {
		if err := require("exec"); err != nil {
			return nil, mcpMultiCommandOutput{}, err
		}
		if len(in.HostIDs) == 0 || len(in.HostIDs) > 10 {
			return nil, mcpMultiCommandOutput{}, errors.New("host_ids must contain between 1 and 10 devices")
		}
		if in.Command == "" || len(in.Command) > 16<<10 || strings.ContainsRune(in.Command, '\x00') {
			return nil, mcpMultiCommandOutput{}, errors.New("command must be non-empty and at most 16 KiB")
		}
		if in.TimeoutSeconds < 0 || in.TimeoutSeconds > 60 {
			return nil, mcpMultiCommandOutput{}, errors.New("timeout_seconds must be between 1 and 60")
		}
		timeout := 15 * time.Second
		if in.TimeoutSeconds > 0 {
			timeout = time.Duration(in.TimeoutSeconds) * time.Second
		}
		seen := map[string]bool{}
		hosts := make([]terminal.HostConfig, 0, len(in.HostIDs))
		hashes := map[string][]byte{}
		for _, id := range in.HostIDs {
			if seen[id] {
				return nil, mcpMultiCommandOutput{}, errors.New("host_ids must be unique")
			}
			seen[id] = true
			if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, in.Command) {
				return nil, mcpMultiCommandOutput{}, errors.New("MCP token is not allowed to execute this exact command")
			}
			host, err := load(ctx, id)
			if err != nil {
				return nil, mcpMultiCommandOutput{}, err
			}
			hosts = append(hosts, host)
			hashes[id] = mcpApprovalPayloadHash("run_command", id, struct {
				Command        string
				TimeoutSeconds int
			}{in.Command, in.TimeoutSeconds})
		}
		pending := map[string]string{}
		if auth.requireApproval {
			for _, id := range in.HostIDs {
				approvalID := in.ApprovalIDs[id]
				if approvalID == "" {
					newID, err := h.createMCPApproval(ctx, auth, id, "run_command", hashes[id], map[string]any{"command": in.Command, "timeout_seconds": in.TimeoutSeconds, "batch": true})
					if err != nil {
						return nil, mcpMultiCommandOutput{}, err
					}
					pending[id] = newID
				}
			}
			if len(pending) > 0 {
				return nil, mcpMultiCommandOutput{PendingApprovals: pending}, nil
			}
			for _, id := range in.HostIDs {
				if err := h.consumeMCPApproval(ctx, auth, in.ApprovalIDs[id], id, "run_command", hashes[id]); err != nil {
					return nil, mcpMultiCommandOutput{}, err
				}
			}
		}
		result := mcpMultiCommandOutput{Results: make([]mcpMultiCommandResult, 0, len(hosts))}
		for i, host := range hosts {
			start := time.Now()
			out, code, _, err := h.sessions.RunCommand(ctx, host, in.Command, timeout)
			item := mcpMultiCommandResult{HostID: in.HostIDs[i], Output: out, ExitCode: code, DurationMS: time.Since(start).Milliseconds()}
			if err != nil {
				item.Error = err.Error()
			}
			result.Results = append(result.Results, item)
			sum := sha256.Sum256([]byte(in.Command))
			audit(ctx, "ssh_exec_many", host.ID, map[string]any{"command_sha256": hex.EncodeToString(sum[:]), "exit_code": code, "duration_ms": item.DurationMS, "batch_size": len(hosts)})
		}
		return nil, result, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "job_start", Title: "Start remote background job", Description: "Start a bounded remote command job that continues after the MCP request returns. Maximum runtime is 60 seconds. Approval is required when configured.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpJobInput) (*mcp.CallToolResult, map[string]any, error) {
		if err := require("exec"); err != nil {
			return nil, nil, err
		}
		if in.Command == "" || len(in.Command) > 16<<10 || strings.ContainsRune(in.Command, '\x00') {
			return nil, nil, errors.New("command must be non-empty and at most 16 KiB")
		}
		if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, in.Command) {
			return nil, nil, errors.New("MCP token is not allowed to execute this exact command")
		}
		if in.TimeoutSeconds < 0 || in.TimeoutSeconds > 60 {
			return nil, nil, errors.New("timeout_seconds must be between 1 and 60")
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		timeout := 60 * time.Second
		if in.TimeoutSeconds > 0 {
			timeout = time.Duration(in.TimeoutSeconds) * time.Second
		}
		hash := mcpApprovalPayloadHash("run_command", in.HostID, struct {
			Command        string
			TimeoutSeconds int
		}{in.Command, in.TimeoutSeconds})
		if auth.requireApproval {
			if in.ApprovalID == "" {
				id, e := h.createMCPApproval(ctx, auth, in.HostID, "run_command", hash, map[string]any{"command": in.Command, "timeout_seconds": in.TimeoutSeconds, "job": true})
				if e != nil {
					return nil, nil, e
				}
				return nil, map[string]any{"status": "approval_required", "approval_id": id}, nil
			}
			if err := h.consumeMCPApproval(ctx, auth, in.ApprovalID, in.HostID, "run_command", hash); err != nil {
				return nil, nil, err
			}
		}
		raw := make([]byte, 16)
		if _, err := rand.Read(raw); err != nil {
			return nil, nil, err
		}
		id := hex.EncodeToString(raw)
		jobCtx, cancel := context.WithTimeout(context.Background(), timeout)
		job := &mcpJob{ID: id, TokenID: auth.tokenID, OwnerID: auth.userID, HostID: in.HostID, Command: in.Command, Status: "running", StartedAt: time.Now(), cancel: cancel}
		h.mcpJobMu.Lock()
		active := 0
		for _, j := range h.mcpJobs {
			if j.TokenID == auth.tokenID && j.Status == "running" {
				active++
			}
		}
		if active >= 10 {
			h.mcpJobMu.Unlock()
			cancel()
			return nil, nil, errors.New("at most ten active jobs per MCP identity")
		}
		if err := h.persistRemoteJob(ctx, job); err != nil {
			h.mcpJobMu.Unlock()
			cancel()
			return nil, nil, fmt.Errorf("could not persist job: %w", err)
		}
		h.mcpJobs[id] = job
		h.mcpJobMu.Unlock()
		go func() {
			out, code, _, runErr := h.sessions.RunCommand(jobCtx, host, in.Command, timeout)
			finished := time.Now()
			h.mcpJobMu.Lock()
			defer h.mcpJobMu.Unlock()
			job.Output = boundJobText(out, maxJobOutputBytes)
			job.ExitCode = code
			if runErr != nil {
				job.Error = runErr.Error()
				if errors.Is(runErr, context.Canceled) {
					job.Status = "stopped"
				} else {
					job.Status = "failed"
				}
			} else {
				job.Status = "finished"
			}
			job.FinishedAt = &finished
			cancel()
			_ = h.persistRemoteJob(context.Background(), job)
		}()
		audit(ctx, "job_start", in.HostID, map[string]any{"job_id": id, "timeout_seconds": int(timeout.Seconds())})
		return nil, map[string]any{"job_id": id, "status": "running"}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "job_status", Title: "Get remote job status", Description: "Read the status, exit code and bounded output of a job started by this MCP identity.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpJobInput) (*mcp.CallToolResult, *mcpJob, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		job, err := h.loadRemoteJob(ctx, in.JobID, auth.userID, auth.tokenID)
		if err != nil {
			return nil, nil, errors.New("job not found for this MCP identity")
		}
		return nil, job, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "job_stop", Title: "Stop remote job", Description: "Cancel a running remote job started by this MCP identity.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpJobInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("exec"); err != nil {
			return nil, nil, err
		}
		job, err := h.loadRemoteJob(ctx, in.JobID, auth.userID, auth.tokenID)
		if err != nil {
			return nil, nil, errors.New("job not found for this MCP identity")
		}
		if job.Status != "running" {
			return nil, nil, errors.New("job is not running")
		}
		h.mcpJobMu.Lock()
		active := h.mcpJobs[in.JobID]
		if active == nil || active.cancel == nil {
			h.mcpJobMu.Unlock()
			return nil, nil, errors.New("job is no longer running in this API process")
		}
		active.cancel()
		active.Status = "stopping"
		h.mcpJobMu.Unlock()
		stopping, err := h.markRemoteJobStopping(ctx, job.ID)
		if err != nil {
			return nil, nil, fmt.Errorf("could not persist stop request: %w", err)
		}
		if !stopping {
			return nil, nil, errors.New("job has already finished")
		}
		audit(ctx, "job_stop", job.HostID, map[string]any{"job_id": job.ID})
		return nil, map[string]string{"status": "stopping", "job_id": job.ID}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "job_list", Title: "List remote jobs", Description: "List recent background jobs started by this MCP identity.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []mcpJob, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		out, err := h.listRemoteJobs(ctx, auth.userID, auth.tokenID, 20)
		if err != nil {
			return nil, nil, fmt.Errorf("could not read job history: %w", err)
		}
		return nil, out, nil
	})

	// Persistent sessions are intentionally available only to full-access MCP identities:
	// they cannot bypass an exact command allowlist or the approval gate.
	mcp.AddTool(server, &mcp.Tool{Name: "session_open", Title: "Open persistent SSH session", Description: "Open a persistent SSH shell. Requires exec scope, unrestricted command policy and approval disabled for this token.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSessionOpenInput) (*mcp.CallToolResult, mcpSessionOutput, error) {
		if err := require("exec"); err != nil {
			return nil, mcpSessionOutput{}, err
		}
		if auth.requireApproval || auth.commandRestrictionsEnabled {
			return nil, mcpSessionOutput{}, errors.New("persistent shell requires approval disabled and no command allowlist; use ssh_exec otherwise")
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpSessionOutput{}, err
		}
		raw := make([]byte, 16)
		if _, err := rand.Read(raw); err != nil {
			return nil, mcpSessionOutput{}, err
		}
		id := hex.EncodeToString(raw)
		session, err := h.sessions.Start(ctx, id, host, terminal.Dimensions{Rows: 40, Cols: 120})
		if err != nil {
			return nil, mcpSessionOutput{}, err
		}
		h.mcpSessionMu.Lock()
		h.mcpSessionOwners[id] = auth.tokenID
		h.mcpSessionMu.Unlock()
		audit(ctx, "session_open", in.HostID, map[string]any{"session_id": id})
		return nil, mcpSessionOutput{SessionID: session.ID(), HostID: in.HostID, Status: "connected"}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "session_exec", Title: "Execute in persistent session", Description: "Send a command to an open persistent shell and collect its output. Only the token that opened the session may use it.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSessionInput) (*mcp.CallToolResult, mcpSessionOutput, error) {
		if err := require("exec"); err != nil {
			return nil, mcpSessionOutput{}, err
		}
		if in.Command == "" || len(in.Command) > 16<<10 || strings.ContainsRune(in.Command, '\x00') {
			return nil, mcpSessionOutput{}, errors.New("command must be non-empty and at most 16 KiB")
		}
		h.mcpSessionMu.Lock()
		owner := h.mcpSessionOwners[in.SessionID]
		h.mcpSessionMu.Unlock()
		if owner == "" || owner != auth.tokenID {
			return nil, mcpSessionOutput{}, errors.New("SSH session not found for this MCP identity")
		}
		session, ok := h.sessions.Get(in.SessionID)
		if !ok {
			return nil, mcpSessionOutput{}, errors.New("SSH session is closed")
		}
		if err := session.WriteInput([]byte(in.Command + "\n")); err != nil {
			return nil, mcpSessionOutput{}, err
		}
		var out strings.Builder
		timer := time.NewTimer(1200 * time.Millisecond)
		defer timer.Stop()
		for {
			select {
			case b, open := <-session.Output():
				if !open {
					return nil, mcpSessionOutput{}, errors.New("SSH session closed")
				}
				out.Write(b)
				if timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(350 * time.Millisecond)
			case <-timer.C:
				audit(ctx, "session_exec", "", map[string]any{"session_id": in.SessionID, "output_bytes": out.Len()})
				return nil, mcpSessionOutput{SessionID: in.SessionID, Output: out.String(), Status: "completed"}, nil
			case <-session.Done():
				return nil, mcpSessionOutput{}, errors.New("SSH session ended")
			case <-ctx.Done():
				return nil, mcpSessionOutput{}, ctx.Err()
			}
		}
	})
	mcp.AddTool(server, &mcp.Tool{Name: "session_close", Title: "Close persistent SSH session", Description: "Close a persistent SSH shell opened by this MCP identity.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSessionInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("exec"); err != nil {
			return nil, nil, err
		}
		h.mcpSessionMu.Lock()
		owner := h.mcpSessionOwners[in.SessionID]
		if owner == auth.tokenID {
			delete(h.mcpSessionOwners, in.SessionID)
		}
		h.mcpSessionMu.Unlock()
		if owner != auth.tokenID {
			return nil, nil, errors.New("SSH session not found for this MCP identity")
		}
		h.sessions.Close(in.SessionID)
		audit(ctx, "session_close", "", map[string]any{"session_id": in.SessionID})
		return nil, map[string]string{"status": "closed"}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "session_list", Title: "List persistent SSH sessions", Description: "List persistent sessions opened by this MCP identity.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []mcpSessionOutput, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		h.mcpSessionMu.Lock()
		out := []mcpSessionOutput{}
		for id, owner := range h.mcpSessionOwners {
			if owner == auth.tokenID {
				if _, ok := h.sessions.Get(id); ok {
					out = append(out, mcpSessionOutput{SessionID: id, Status: "connected"})
				}
			}
		}
		h.mcpSessionMu.Unlock()
		return nil, out, nil
	})
	return server
}
func boolPtr(value bool) *bool { return &value }
