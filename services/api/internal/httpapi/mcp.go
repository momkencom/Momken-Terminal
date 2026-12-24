package httpapi

import (
	"bytes"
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
	"sort"
	"strings"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/agentprotocol"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/composepreview"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/hosts"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/keyvault"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/localmcp"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/sshconfig"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/crypto/ssh"
)

type externalMCPIntegrationInput struct {
	IntegrationID string `json:"integration_id" jsonschema:"ID returned by external_mcp_integrations_list"`
}

type externalMCPIntegrationRecord struct {
	ID              string     `json:"id"`
	ProviderKey     string     `json:"provider_key"`
	DisplayName     string     `json:"display_name"`
	EndpointURL     string     `json:"endpoint_url"`
	Transport       string     `json:"transport"`
	AuthMode        string     `json:"auth_mode"`
	State           string     `json:"state"`
	LastHandshakeAt *time.Time `json:"last_handshake_at,omitempty"`
	LastErrorCode   string     `json:"last_error_code,omitempty"`
}

type externalMCPToolRecord struct {
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"input_schema"`
	Enabled      bool            `json:"enabled"`
	DiscoveredAt time.Time       `json:"discovered_at"`
}

type externalMCPToolPolicyInput struct {
	IntegrationID string `json:"integration_id" jsonschema:"ID returned by external_mcp_integrations_list"`
	ToolName      string `json:"tool_name" jsonschema:"Exact tool name returned by external_mcp_integration_tools_list"`
	Enabled       bool   `json:"enabled"`
}

type localMCPServerListInput struct{}
type localMCPServerToolsInput struct {
	ServerID string `json:"server_id" jsonschema:"ID returned by local_mcp_servers_list"`
}

type localMCPToolCallInput struct {
	ServerID   string         `json:"server_id" jsonschema:"ID returned by local_mcp_servers_list"`
	ToolName   string         `json:"tool_name" jsonschema:"Exact backend tool name from local_mcp_server_tools_list"`
	Arguments  map[string]any `json:"arguments,omitempty" jsonschema:"Arguments matching the discovered backend tool schema"`
	ApprovalID string         `json:"approval_id,omitempty" jsonschema:"Approval ID after owner approval when required"`
}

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
	AgentOnline    bool   `json:"agent_online"`
	SSHAvailable   bool   `json:"ssh_available"`
}
type mcpHostCreateInput struct {
	Name       string `json:"name"`
	Hostname   string `json:"hostname"`
	Port       int    `json:"port,omitempty"`
	Username   string `json:"username"`
	AuthType   string `json:"auth_type"`
	KeyID      string `json:"key_id,omitempty"`
	JumpHostID string `json:"jump_host_id,omitempty"`
	Credential string `json:"credential,omitempty"`
	Notes      string `json:"notes,omitempty"`
}
type mcpHostDeleteInput struct {
	HostID     string `json:"host_id"`
	ApprovalID string `json:"approval_id,omitempty"`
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
type mcpUploadInput struct {
	ApprovalID    string `json:"approval_id,omitempty" jsonschema:"Approval ID after human approval"`
	HostID        string `json:"host_id" jsonschema:"ID from list_devices"`
	Path          string `json:"path" jsonschema:"Absolute remote POSIX destination path; existing files are never overwritten"`
	ContentBase64 string `json:"content_base64" jsonschema:"File bytes encoded as standard Base64; maximum decoded size 200 MiB"`
}
type mcpUploadOutput struct {
	Path   string `json:"path"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func decodeMCPUploadContent(encoded string) ([]byte, error) {
	if err := validateMCPUploadEncodedLength(len(encoded)); err != nil {
		return nil, err
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("content_base64 must be valid standard Base64")
	}
	if len(data) > maxMCPUploadBytes {
		return nil, errMCPUploadTooLarge
	}
	return data, nil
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
	ApprovalID string `json:"approval_id,omitempty"`
	SessionID  string `json:"session_id"`
	Command    string `json:"command,omitempty"`
}
type mcpSessionOutput struct {
	SessionID string `json:"session_id"`
	HostID    string `json:"host_id"`
	Output    string `json:"output,omitempty"`
	Status    string `json:"status"`
}
type mcpTerminalOpenInput struct {
	ApprovalID string `json:"approval_id,omitempty"`
	HostID     string `json:"host_id" jsonschema:"ID from list_devices"`
	Cols       int    `json:"cols,omitempty" jsonschema:"Terminal columns, default 120"`
	Rows       int    `json:"rows,omitempty" jsonschema:"Terminal rows, default 36"`
}
type mcpTerminalInput struct {
	ApprovalID string `json:"approval_id,omitempty"`
	SessionID  string `json:"session_id"`
	Data       string `json:"data" jsonschema:"Input bytes/text to send to the terminal, maximum 16 KiB"`
}
type mcpTerminalReadInput struct {
	SessionID string `json:"session_id"`
	Cursor    int64  `json:"cursor,omitempty"`
	WaitMS    int    `json:"wait_ms,omitempty"`
}
type mcpTerminalReadOutput struct {
	SessionID string `json:"session_id"`
	Output    string `json:"output"`
	Cursor    int64  `json:"cursor"`
	State     string `json:"state"`
}
type mcpTerminalResizeInput struct {
	ApprovalID string `json:"approval_id,omitempty"`
	SessionID  string `json:"session_id"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
}
type mcpTerminalTunnelInput struct {
	ApprovalID string                `json:"approval_id,omitempty"`
	SessionID  string                `json:"session_id"`
	TunnelID   string                `json:"tunnel_id,omitempty"`
	Config     terminal.TunnelConfig `json:"config,omitempty"`
}
type mcpTerminalSessionRecord struct {
	ID        string     `json:"id"`
	HostID    string     `json:"host_id"`
	HostName  string     `json:"host_name"`
	State     string     `json:"state"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
}
type mcpSSHKeyCreateInput struct {
	Name string `json:"name"`
}
type mcpSSHKeyIDInput struct {
	KeyID string `json:"key_id"`
}
type mcpSSHKeyInstallInput struct {
	HostID     string `json:"host_id"`
	KeyID      string `json:"key_id"`
	ApprovalID string `json:"approval_id,omitempty"`
}
type mcpHostKeyTrustInput struct {
	HostID      string `json:"host_id"`
	PublicKey   string `json:"public_key_base64"`
	Fingerprint string `json:"fingerprint"`
	ApprovalID  string `json:"approval_id,omitempty"`
}
type mcpHostKeyUntrustInput struct {
	HostID     string `json:"host_id"`
	ApprovalID string `json:"approval_id,omitempty"`
}
type mcpSSHConfigParseInput struct {
	Config string `json:"config"`
}
type mcpHostSecurityEventsInput struct {
	HostID string `json:"host_id"`
}
type mcpHostSecurityEvent struct {
	ID                  int64     `json:"id"`
	Action              string    `json:"action"`
	PreviousFingerprint *string   `json:"previous_fingerprint,omitempty"`
	CurrentFingerprint  *string   `json:"current_fingerprint,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
}
type mcpHostKeyHistoryInput struct {
	HostID string `json:"host_id"`
}
type mcpAgentEnrollmentInput struct {
	Name   string `json:"name,omitempty"`
	HostID string `json:"host_id"`
}
type mcpAgentRevokeInput struct {
	HostID     string `json:"host_id"`
	ApprovalID string `json:"approval_id,omitempty"`
}
type mcpAuditEventsInput struct {
	HostID string `json:"host_id,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}
type mcpHostKeyProbeOutput struct {
	Algorithm   string `json:"algorithm"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"public_key_base64"`
	Status      string `json:"status"`
}
type mcpSSHKeyPublic struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	KeyType     string `json:"key_type"`
	PublicKey   string `json:"public_key"`
	Fingerprint string `json:"fingerprint"`
	CreatedAt   string `json:"created_at"`
}
type mcpHostKeyHistoryRecord struct {
	Action              string    `json:"action"`
	PreviousFingerprint string    `json:"previous_fingerprint,omitempty"`
	CurrentFingerprint  string    `json:"current_fingerprint,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
}
type mcpAuditEventRecord struct {
	ID           int64          `json:"id"`
	ActorType    string         `json:"actor_type"`
	Action       string         `json:"action"`
	ResourceType string         `json:"resource_type"`
	ResourceID   string         `json:"resource_id,omitempty"`
	Metadata     map[string]any `json:"metadata"`
	CreatedAt    time.Time      `json:"created_at"`
}
type mcpApprovalStatusRecord struct {
	ID             string          `json:"id"`
	Tool           string          `json:"tool"`
	HostID         string          `json:"host_id"`
	Status         string          `json:"status"`
	RequestedAt    time.Time       `json:"requested_at"`
	ExpiresAt      time.Time       `json:"expires_at"`
	PayloadSummary json.RawMessage `json:"payload_summary"`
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
	JobID          string            `json:"job_id,omitempty"`
	HostID         string            `json:"host_id,omitempty"`
	Command        string            `json:"command,omitempty"`
	TimeoutSeconds int               `json:"timeout_seconds,omitempty"`
	Environment    string            `json:"environment,omitempty"`
	SecretRefs     map[string]string `json:"secret_refs,omitempty"`
	ApprovalID     string            `json:"approval_id,omitempty"`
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

// mcpTokenHostAllowed checks the live device grant rather than relying only on
// the authentication-time snapshot. This makes grant changes effective on the
// very next tool call while keeping the check scoped to the token owner.
func mcpTokenHostAllowed(ctx context.Context, db *sql.DB, auth mcpAuth, hostID string) bool {
	if !auth.hostRestrictionsEnabled {
		return true
	}
	if auth.tokenID == "" {
		return mcpHostAllowed(auth.allowedHosts, hostID)
	}
	var allowed bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM mcp_token_hosts th
		JOIN hosts h ON h.id=th.host_id
		WHERE th.token_id=$1 AND th.host_id=$2 AND h.user_id=$3
	)`, auth.tokenID, hostID, auth.userID).Scan(&allowed)
	return err == nil && allowed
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
	case mcpUploadInput:
		data, _ := decodeMCPUploadContent(value.ContentBase64)
		sum := sha256.Sum256(data)
		return map[string]any{"path": value.Path, "content_sha256": hex.EncodeToString(sum[:]), "content_bytes": len(data)}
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
	err = h.db.QueryRowContext(ctx, `INSERT INTO mcp_approvals(user_id,token_id,host_id,tool,payload_sha256,payload_summary,expires_at) VALUES($1,$2,NULLIF($3,'')::uuid,$4,$5,$6,now()+interval '10 minutes') RETURNING id::text`, auth.userID, auth.tokenID, hostID, tool, hash, encoded).Scan(&id)
	return id, err
}

func (h *Handler) consumeMCPApproval(ctx context.Context, auth mcpAuth, approvalID, hostID, tool string, hash []byte) error {
	if _, err := h.db.ExecContext(ctx, `UPDATE mcp_approvals SET status='expired' WHERE id=$1 AND user_id=$2 AND token_id=$3 AND host_id IS NOT DISTINCT FROM NULLIF($4,'')::uuid AND tool=$5 AND payload_sha256=$6 AND expires_at<=now() AND status IN ('pending','approved')`, approvalID, auth.userID, auth.tokenID, hostID, tool, hash); err != nil {
		return err
	}
	result, err := h.db.ExecContext(ctx, `UPDATE mcp_approvals SET status='consumed',consumed_at=now() WHERE id=$1 AND user_id=$2 AND token_id=$3 AND host_id IS NOT DISTINCT FROM NULLIF($4,'')::uuid AND tool=$5 AND payload_sha256=$6 AND status='approved' AND expires_at>now() AND consumed_at IS NULL`, approvalID, auth.userID, auth.tokenID, hostID, tool, hash)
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
		// Every authenticated individual manages only their own tokens and approvals.
		if _, err := h.sessionUser(r); err == nil {
			return true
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
	// New tokens are read-only unless the creator explicitly requests more access.
	paths, err := normalizeMCPPaths(input.AllowedPaths)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	commands, err := normalizeMCPCommands(input.AllowedCommands)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	scopes, err := normalizeMCPScopes(input.Scopes)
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
	err = tx.QueryRowContext(r.Context(), `INSERT INTO mcp_tokens(user_id,name,token_hash,scopes,host_restrictions_enabled,path_restrictions_enabled,allowed_paths,command_restrictions_enabled,allowed_commands,require_approval) VALUES($1,$2,$3,$4,TRUE,$7,$5,$8,$6,FALSE) RETURNING id::text,name,array_to_json(scopes)::text,created_at`, userID, input.Name, hash[:], scopes, paths, commands, len(paths) > 0, len(commands) > 0).Scan(&item.ID, &item.Name, &scopesJSON, &item.CreatedAt)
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
	rows, err := h.db.QueryContext(r.Context(), `SELECT a.id::text,a.tool,a.status,a.requested_at,a.expires_at,t.name,COALESCE(h.name,'Terminal host'),encode(a.payload_sha256,'hex'),a.payload_summary FROM mcp_approvals a JOIN mcp_tokens t ON t.id=a.token_id LEFT JOIN hosts h ON h.id=a.host_id WHERE a.user_id=$1 AND a.status IN ('pending','approved') AND a.expires_at>now() ORDER BY a.requested_at DESC LIMIT 100`, userID)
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
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxMCPUploadRequestBodyBytes, PropagateRequestCancellation: true, DisableLocalhostProtection: h.mcpPublicOrigin != ""})
	return h.mcpOriginGuard(h.authenticateMCP(handler))
}

func (h *Handler) mcpOriginGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.mcpPublicOrigin != "" {
			allowed, err := url.Parse(h.mcpPublicOrigin)
			requestHost := r.Host
			// Reverse proxies may connect to the API using an internal service
			// hostname (for example, api:8081). In that case validate the
			// original public host supplied by the trusted proxy instead.
			if forwardedHost := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); forwardedHost != "" {
				// A comma-separated chain is ambiguous here; accept only one host.
				if strings.Contains(forwardedHost, ",") {
					http.Error(w, "invalid MCP forwarded Host header", http.StatusForbidden)
					return
				}
				requestHost = forwardedHost
			}
			if err != nil || allowed.Host == "" || !strings.EqualFold(requestHost, allowed.Host) {
				http.Error(w, "invalid MCP Host header", http.StatusForbidden)
				return
			}
		}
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

type mcpScopeError struct {
	Scope string
}

func (e *mcpScopeError) Error() string {
	return fmt.Sprintf("MCP token requires the %q scope", e.Scope)
}

func mcpToolRequiredScopes(tool *mcp.Tool) []string {
	if tool.Annotations != nil && tool.Annotations.ReadOnlyHint {
		return []string{"read"}
	}
	description := strings.ToLower(tool.Description)
	if strings.Contains(description, "requires exec scope") {
		return []string{"exec"}
	}
	if strings.Contains(description, "requires write scope") {
		return []string{"write"}
	}
	switch tool.Name {
	case "ssh_exec_many", "job_start", "job_stop", "session_exec", "session_close":
		return []string{"exec"}
	case "write_file", "sftp_write":
		return []string{"write"}
	default:
		return []string{"write"}
	}
}

func addAuthenticatedMCPTool[In, Out any](server *mcp.Server, resourceMetadata string, tool *mcp.Tool, handler mcp.ToolHandlerFor[In, Out]) {
	tool.Meta = mcp.Meta{
		"securitySchemes": []map[string]any{{
			"type":   "oauth2",
			"scopes": mcpToolRequiredScopes(tool),
		}},
	}
	wrapped := func(ctx context.Context, request *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, error) {
		result, output, err := handler(ctx, request, input)
		var scopeErr *mcpScopeError
		if errors.As(err, &scopeErr) {
			if result == nil {
				result = &mcp.CallToolResult{}
			}
			result.SetError(err)
			if result.Meta == nil {
				result.Meta = mcp.Meta{}
			}
			challenge := fmt.Sprintf(`Bearer error="insufficient_scope", error_description="This tool requires the %s scope"`, scopeErr.Scope)
			if resourceMetadata != "" {
				challenge = fmt.Sprintf(`Bearer resource_metadata="%s", error="insufficient_scope", error_description="This tool requires the %s scope"`, resourceMetadata, scopeErr.Scope)
			}
			result.Meta["mcp/www_authenticate"] = []string{challenge}
			return result, output, nil
		}
		return result, output, err
	}
	mcp.AddTool(server, tool, wrapped)
}

func (h *Handler) newMCPServer(auth mcpAuth) *mcp.Server {
	resourceMetadata := ""
	if origin := strings.TrimRight(h.mcpPublicOrigin, "/"); origin != "" {
		resourceMetadata = origin + "/.well-known/oauth-protected-resource/mcp"
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "momken-terminal", Title: "Momken Terminal", Description: "Operate one device identity with Agent-first execution and verified SSH fallback through audited, scope-limited tools.", Version: "0.3.0"}, &mcp.ServerOptions{Instructions: "Only operate on devices returned by hosts_list or list_devices. Each device has one stable identity and one host_id even when both transports are configured. Hybrid devices prefer the outbound Agent while its heartbeat is fresh; if the Agent transport is unavailable, supported operations automatically fall back to the verified SSH/SFTP transport. Never use SSH fallback to bypass token scopes, path restrictions, host restrictions, command allowlists or human approval. SSH host-key verification is mandatory; enrolled Agents authenticate with device-specific bearer credentials over HTTPS. read scope allows discovery and reads; write scope allows changes; exec scope allows commands, bounded jobs and optional persistent sessions. When approval is required, stop after receiving approval_id and wait for the owner to approve before retrying the exact operation. Never request or expose credentials or private keys. Remote commands have a 60-second maximum and 64 KiB output limit. Persistent shells require an explicitly full-access token with approvals and exact command allowlists disabled."})
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)}
	destructive := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(true)}
	require := func(scope string) error {
		if !hasMCPScope(auth.scopes, scope) {
			return &mcpScopeError{Scope: scope}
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
		if !mcpTokenHostAllowed(ctx, h.db, auth, id) {
			metadata, _ := json.Marshal(map[string]any{"token_id": auth.tokenID, "host_restrictions_enabled": auth.hostRestrictionsEnabled, "reason": "device_not_in_current_token_grant"})
			_, _ = h.db.ExecContext(ctx, `INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'mcp','mcp.host.access.denied','host',$2,$3::jsonb)`, auth.userID, id, string(metadata))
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
	authorizeMutation := func(ctx context.Context, tool, hostID, approvalID string, payload any, summary map[string]any) error {
		if !auth.requireApproval {
			return nil
		}
		hash := mcpApprovalPayloadHash(tool, hostID, payload)
		if approvalID == "" {
			id, err := h.createMCPApproval(ctx, auth, hostID, tool, hash, summary)
			if err != nil {
				return fmt.Errorf("could not create approval request: %w", err)
			}
			return fmt.Errorf("human approval required; approval_id=%s; expires in 10 minutes", id)
		}
		return h.consumeMCPApproval(ctx, auth, approvalID, hostID, tool, hash)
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "compose_preview_list", Title: "List Jetpack Compose previews", Description: "Discover real @Preview functions in the allowlisted Momken Health Android project. Requires read scope; does not modify source files.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in composePreviewProjectInput) (*mcp.CallToolResult, composepreview.ListResult, error) {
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "compose_preview_render", Title: "Render Jetpack Compose previews", Description: "Render one or more real Compose @Preview functions from the allowlisted Momken Health project to PNG and component-tree JSON. If fqns is empty, render every discovered preview (maximum 8). Returns rendered PNG images directly to the MCP client. Requires read scope; does not edit source files.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in composePreviewRenderInput) (*mcp.CallToolResult, composePreviewRenderOutput, error) {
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "compose_preview_audit", Title: "Audit Compose preview layouts and accessibility", Description: "Analyze rendered Momken Health component trees for viewport overflow, undersized interactive targets, and missing accessibility labels. Requires read scope; analyzes existing preview artifacts without modifying source files.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in composePreviewProjectInput) (*mcp.CallToolResult, composepreview.AuditResult, error) {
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "list_devices", Title: "List devices", Description: "List each device identity exactly once, including its SSH and Agent channel availability. Credentials and private keys are never returned.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []MCPDevice, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT id::text,name,hostname,port,username,COALESCE(jump_host_id::text,''),connection_type,(connection_type IN ('ssh','hybrid') OR COALESCE(agent_last_seen_at>now()-interval '90 seconds',false)),COALESCE(agent_last_seen_at>now()-interval '90 seconds',false),(connection_type IN ('ssh','hybrid')) FROM hosts WHERE user_id=$1 ORDER BY name`, auth.userID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]MCPDevice, 0)
		for rows.Next() {
			var item MCPDevice
			if err := rows.Scan(&item.ID, &item.Name, &item.Hostname, &item.Port, &item.Username, &item.JumpHostID, &item.ConnectionType, &item.Online, &item.AgentOnline, &item.SSHAvailable); err != nil {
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "device_diagnostics", Title: "Diagnose SSH device", Description: "Check DNS, TCP, pinned SSH host key and authentication. Never bypasses host-key verification.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, terminal.ConnectionDiagnostic, error) {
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "system_metrics", Title: "Read system metrics", Description: "Read-only device metrics collected through Agent first and verified SSH for hybrid fallback: hostname, OS, kernel, uptime, load averages, memory and root filesystem usage. Requires read scope and uses a fixed diagnostic command without accepting arbitrary shell input.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, mcpSystemMetricsOutput, error) {
		if err := require("read"); err != nil {
			return nil, mcpSystemMetricsOutput{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpSystemMetricsOutput{}, err
		}
		command := `. /etc/os-release 2>/dev/null || true; printf 'hostname=%s\n' "$(hostname)"; printf 'os=%s\n' "${PRETTY_NAME:-Linux}"; printf 'kernel=%s\n' "$(uname -r)"; awk '{printf "uptime_seconds=%.0f\n", $1}' /proc/uptime; awk '{printf "load_1m=%s\nload_5m=%s\nload_15m=%s\n", $1, $2, $3}' /proc/loadavg; awk '/^MemTotal:/ {printf "memory_total_bytes=%.0f\n", $2*1024} /^MemAvailable:/ {printf "memory_available_bytes=%.0f\n", $2*1024}' /proc/meminfo; df -B1 --output=size,used,avail / | tail -n 1 | awk '{printf "disk_total_bytes=%s\ndisk_used_bytes=%s\ndisk_available_bytes=%s\n", $1, $2, $3}'`
		if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, command) {
			return nil, mcpSystemMetricsOutput{}, errors.New("MCP token command policy does not allow the fixed system metrics diagnostic")
		}
		output, code, truncated, err := h.runMonitoringCommand(ctx, host, command, 10*time.Second)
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "resource_alerts", Title: "Read resource alert history", Description: "Read active and resolved resource alerts for an authorized device. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, []map[string]any, error) {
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "monitoring_snapshot", Title: "Collect full device monitoring snapshot", Description: "Collect and persist a combined read-only snapshot through Agent first and verified SSH for hybrid fallback, including system metrics, top processes, Docker containers, systemd services and collection warnings. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, monitoringSnapshot, error) {
		if err := require("read"); err != nil {
			return nil, monitoringSnapshot{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, monitoringSnapshot{}, err
		}
		out, err := h.collectHostMonitoring(ctx, host)
		if err != nil {
			return nil, monitoringSnapshot{}, err
		}
		if err := h.persistMonitoringSnapshot(ctx, auth.userID, in.HostID, out); err != nil {
			return nil, monitoringSnapshot{}, err
		}
		audit(ctx, "monitoring_snapshot", in.HostID, map[string]any{"processes": len(out.Processes), "containers": len(out.Containers), "services": len(out.Services), "warnings": len(out.Warnings)})
		return nil, out, nil
	})

	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "monitoring_history", Title: "Read historical monitoring", Description: "Read persisted host resource metrics from PostgreSQL for the last 1 to 168 hours (default 24). Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpMonitoringHistoryInput) (*mcp.CallToolResult, []monitoringHistoryPoint, error) {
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "process_list", Title: "List running processes", Description: "Read-only list of up to 20 Linux processes collected through Agent first and verified SSH for hybrid fallback, sorted by CPU usage with PID, parent PID, user, state, CPU and memory percentages. Requires read scope and uses a fixed diagnostic command without accepting arbitrary shell input.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, []mcpProcessOutput, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		command := "ps -eo pid,ppid,user,stat,pcpu,pmem,comm --sort=-pcpu --no-headers | head -n 20"
		if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, command) {
			return nil, nil, errors.New("MCP token command policy does not allow the fixed process-list diagnostic")
		}
		output, code, truncated, err := h.runMonitoringCommand(ctx, host, command, 10*time.Second)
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "docker_list", Title: "List Docker containers", Description: "Read-only list of up to 30 Docker containers collected through Agent first and verified SSH for hybrid fallback, including image, name, status and published ports. Requires read scope and uses a fixed Docker command without accepting arbitrary shell input.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, []mcpDockerContainerOutput, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		command := "docker ps -a --format '{{.ID}}\t{{.Image}}\t{{.Names}}\t{{.Status}}\t{{.Ports}}'"
		if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, command) {
			return nil, nil, errors.New("MCP token command policy does not allow the fixed Docker listing diagnostic")
		}
		output, code, truncated, err := h.runMonitoringCommand(ctx, host, command, 10*time.Second)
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "systemd_services", Title: "List systemd services", Description: "Read-only list of up to 30 running or failed systemd services collected through Agent first and verified SSH for hybrid fallback. Requires read scope and uses a fixed systemctl command without accepting arbitrary shell input.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, []mcpSystemdServiceOutput, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		command := "systemctl list-units --type=service --state=running,failed --no-legend --no-pager --plain --full | head -n 30"
		if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, command) {
			return nil, nil, errors.New("MCP token command policy does not allow the fixed systemd listing diagnostic")
		}
		output, code, truncated, err := h.runMonitoringCommand(ctx, host, command, 10*time.Second)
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
		addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: name, Title: title, Description: description + " Prefers Agent and falls back to verified SSH for hybrid devices. Requires read scope; uses a validated resource identifier and bounded output, never arbitrary shell input.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpResourceInput) (*mcp.CallToolResult, string, error) {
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
			if auth.commandRestrictionsEnabled && !mcpCommandAllowed(auth.allowedCommands, command) {
				return nil, "", errors.New("MCP token command policy does not allow this fixed diagnostic")
			}
			output, code, truncated, err := h.runMonitoringCommand(ctx, host, command, 15*time.Second)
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
		addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: name, Title: title, Description: description + " Prefers Agent and falls back to verified SSH for hybrid devices. Requires exec scope. Only start, stop and restart are supported; operation is audited and follows this token's approval policy.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpResourceInput) (*mcp.CallToolResult, mcpCommandOutput, error) {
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
			output, code, truncated, err := h.runMonitoringCommand(ctx, host, command, 20*time.Second)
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

	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "list_files", Title: "List device files", Description: "List a remote directory through Agent first, falling back to verified SFTP for hybrid devices.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFilesInput) (*mcp.CallToolResult, mcpFileListOutput, error) {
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
		if usesAgentChannel(host, CapabilityFilesystemRead) {
			output, e := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_list", map[string]any{"path": in.Path}, 55*time.Second)
			if shouldFallbackToSSH(e) && host.ConnectionType == "hybrid" {
				if auth.pathRestrictionsEnabled {
					entries, clean, err = h.sessions.ListFilesWithinRoots(ctx, host, in.Path, auth.allowedPaths)
				} else {
					entries, clean, err = h.sessions.ListFiles(ctx, host, in.Path)
				}
			} else if e != nil {
				return nil, mcpFileListOutput{}, e
			} else if e = json.Unmarshal([]byte(output), &entries); e != nil {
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "download_link_create", Title: "Create one-time file download link", Description: "Download a remote file through Agent first, falling back to verified SFTP for hybrid devices, using a temporary single-use HTTPS link. Requires read scope; links expire after the requested TTL (default 30 minutes, maximum 24 hours unless configured lower). Files are limited to 200 MiB over SSH and Agent.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpDownloadLinkInput) (*mcp.CallToolResult, ephemeralDownloadResponse, error) {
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
		if usesAgentChannel(host, CapabilityFilesystemRead) {
			output, taskErr := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_download", map[string]any{"path": in.Path, "max_bytes": maxAgentDownloadBytes}, 5*time.Minute)
			if shouldFallbackToSSH(taskErr) && host.ConnectionType == "hybrid" {
				data, name, err = h.sessions.DownloadFile(ctx, host, in.Path)
				if err != nil {
					return nil, ephemeralDownloadResponse{}, err
				}
			} else if taskErr != nil {
				return nil, ephemeralDownloadResponse{}, taskErr
			} else {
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
			}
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "upload_file", Title: "Upload file to device", Description: "Create a new remote file through Agent first, falling back to verified SFTP for hybrid devices, from Base64 content (maximum 200 MiB). Existing files are never overwritten. Requires write scope, device/path authorization and human approval when configured.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpUploadInput) (*mcp.CallToolResult, mcpUploadOutput, error) {
		if err := require("write"); err != nil {
			return nil, mcpUploadOutput{}, err
		}
		if strings.TrimSpace(in.Path) == "" {
			return nil, mcpUploadOutput{}, errors.New("path is required")
		}
		if err := checkPath(in.Path); err != nil {
			return nil, mcpUploadOutput{}, err
		}
		data, err := decodeMCPUploadContent(in.ContentBase64)
		if err != nil {
			return nil, mcpUploadOutput{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpUploadOutput{}, err
		}
		if auth.pathRestrictionsEnabled && host.AuthType != "agent" {
			if err := h.sessions.ValidatePathWithinRoots(ctx, host, in.Path, auth.allowedPaths); err != nil {
				return nil, mcpUploadOutput{}, err
			}
		}
		sum := sha256.Sum256(data)
		contentHash := hex.EncodeToString(sum[:])
		payloadHash := mcpApprovalPayloadHash("upload_file", in.HostID, struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
			Bytes  int    `json:"bytes"`
		}{in.Path, contentHash, len(data)})
		if auth.requireApproval {
			if in.ApprovalID == "" {
				id, err := h.createMCPApproval(ctx, auth, in.HostID, "upload_file", payloadHash, mcpApprovalSummary("upload_file", in))
				if err != nil {
					return nil, mcpUploadOutput{}, errors.New("could not create approval request")
				}
				return nil, mcpUploadOutput{}, fmt.Errorf("human approval required; approval_id=%s; expires in 10 minutes", id)
			}
			if err := h.consumeMCPApproval(ctx, auth, in.ApprovalID, in.HostID, "upload_file", payloadHash); err != nil {
				return nil, mcpUploadOutput{}, err
			}
		}
		if usesAgentChannel(host, CapabilityFilesystemWrite) {
			output, taskErr := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_upload", map[string]any{"path": in.Path, "content_base64": in.ContentBase64, "max_bytes": maxMCPUploadBytes}, 5*time.Minute)
			if shouldFallbackToSSH(taskErr) && host.ConnectionType == "hybrid" {
				if auth.pathRestrictionsEnabled {
					err = h.sessions.UploadFileWithinRoots(ctx, host, in.Path, bytes.NewReader(data), auth.allowedPaths)
				} else {
					err = h.sessions.UploadFile(ctx, host, in.Path, bytes.NewReader(data))
				}
			} else if taskErr != nil {
				return nil, mcpUploadOutput{}, taskErr
			} else {
				var result struct {
					SHA256 string `json:"sha256"`
				}
				if taskErr = json.Unmarshal([]byte(output), &result); taskErr != nil || result.SHA256 != contentHash {
					return nil, mcpUploadOutput{}, errors.New("agent returned an invalid upload response")
				}
			}
		} else if auth.pathRestrictionsEnabled {
			err = h.sessions.UploadFileWithinRoots(ctx, host, in.Path, bytes.NewReader(data), auth.allowedPaths)
		} else {
			err = h.sessions.UploadFile(ctx, host, in.Path, bytes.NewReader(data))
		}
		if err != nil {
			return nil, mcpUploadOutput{}, err
		}
		metadata := map[string]any{"path": in.Path, "bytes": len(data), "sha256": contentHash}
		if auth.requireApproval && in.ApprovalID != "" {
			metadata["approval_id"] = in.ApprovalID
			metadata["approval_decision"] = "approved"
		}
		audit(ctx, "upload_file", in.HostID, metadata)
		return nil, mcpUploadOutput{Path: in.Path, Bytes: len(data), SHA256: contentHash}, nil
	})

	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "read_file", Title: "Read remote text file", Description: "Read a UTF-8 text file up to 2 MiB through Agent first, falling back to verified SFTP for hybrid devices. Returns SHA-256 for safe optimistic writes.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFileInput) (*mcp.CallToolResult, mcpFileOutput, error) {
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
		if usesAgentChannel(host, CapabilityFilesystemRead) {
			output, e := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_read", map[string]any{"path": in.Path, "max_bytes": 2 << 20}, 55*time.Second)
			if shouldFallbackToSSH(e) && host.ConnectionType == "hybrid" {
				if auth.pathRestrictionsEnabled {
					data, hash, err = h.sessions.ReadTextFileWithinRoots(ctx, host, in.Path, auth.allowedPaths)
				} else {
					data, hash, err = h.sessions.ReadTextFile(ctx, host, in.Path)
				}
			} else if e != nil {
				return nil, mcpFileOutput{}, e
			} else {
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
			}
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "write_file", Title: "Write remote text file", Description: "Replace a UTF-8 text file up to 2 MiB through Agent first, falling back to verified SFTP for hybrid devices. Requires SHA-256 from read_file; makes a timestamped backup and rejects concurrent changes.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpWriteInput) (*mcp.CallToolResult, mcpWriteOutput, error) {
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
		if usesAgentChannel(host, CapabilityFilesystemWrite) {
			output, e := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_write", map[string]any{"path": in.Path, "content_base64": base64.StdEncoding.EncodeToString([]byte(in.Content)), "expected_sha256": in.ExpectedSHA256, "max_bytes": 2 << 20}, 55*time.Second)
			if shouldFallbackToSSH(e) && host.ConnectionType == "hybrid" {
				if auth.pathRestrictionsEnabled {
					hash, backup, err = h.sessions.SaveTextFileWithinRoots(ctx, host, in.Path, in.ExpectedSHA256, []byte(in.Content), auth.allowedPaths)
				} else {
					hash, backup, err = h.sessions.SaveTextFile(ctx, host, in.Path, in.ExpectedSHA256, []byte(in.Content))
				}
			} else if e != nil {
				return nil, mcpWriteOutput{}, e
			} else {
				var result struct {
					SHA256     string `json:"sha256"`
					BackupPath string `json:"backup_path"`
				}
				if e = json.Unmarshal([]byte(output), &result); e != nil {
					return nil, mcpWriteOutput{}, errors.New("agent returned an invalid write response")
				}
				hash, backup = result.SHA256, result.BackupPath
			}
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "run_command", Title: "Run remote command", Description: "Execute a command on the selected device, preferring Agent and falling back to verified SSH for hybrid devices. Requires exec scope. If command restrictions are enabled for this token, the command must exactly match an allowed command. Maximum 16 KiB command, 60 seconds execution and 64 KiB combined output. This runs on the remote device. Command text is never written to audit logs.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpCommandInput) (*mcp.CallToolResult, mcpCommandOutput, error) {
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
		var output string
		var code int
		var truncated bool
		if usesAgentChannel(host, CapabilityCommandExecution) {
			output, code, err = h.runAgentCommand(ctx, in.HostID, auth.userID, in.Command, timeout)
			if shouldFallbackToSSH(err) && host.ConnectionType == "hybrid" {
				output, code, truncated, err = h.sessions.RunCommand(ctx, host, in.Command, timeout)
			}
		} else {
			output, code, truncated, err = h.sessions.RunCommand(ctx, host, in.Command, timeout)
		}
		duration := time.Since(start).Milliseconds()
		commandHash := sha256.Sum256([]byte(in.Command))
		metadata := map[string]any{"command_sha256": hex.EncodeToString(commandHash[:]), "exit_code": code, "output_bytes": len(output), "duration_ms": duration, "truncated": truncated, "connection_type": preferredMCPDeviceChannel(host.ConnectionType, host.AgentOnline)}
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "hosts_list", Title: "List connected devices", Description: "List each device identity once with its SSH and Agent channel availability. Secrets are never returned.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []MCPDevice, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT id::text,name,hostname,port,username,COALESCE(jump_host_id::text,''),connection_type,(connection_type IN ('ssh','hybrid') OR COALESCE(agent_last_seen_at>now()-interval '90 seconds',false)),COALESCE(agent_last_seen_at>now()-interval '90 seconds',false),(connection_type IN ('ssh','hybrid')) FROM hosts WHERE user_id=$1 ORDER BY name`, auth.userID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := []MCPDevice{}
		for rows.Next() {
			var v MCPDevice
			if err := rows.Scan(&v.ID, &v.Name, &v.Hostname, &v.Port, &v.Username, &v.JumpHostID, &v.ConnectionType, &v.Online, &v.AgentOnline, &v.SSHAvailable); err != nil {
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "ssh_exec", Title: "Execute SSH command", Description: "Run a command on an allowed device, preferring Agent and falling back to verified SSH for hybrid devices. Requires exec scope. If command restrictions are enabled for this token, the command must exactly match an allowed command. Human approval is required only when enabled for this token.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpCommandInput) (*mcp.CallToolResult, mcpCommandOutput, error) {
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
		channel, channelErr := deviceChannelForHost(host, CapabilityCommandExecution)
		if channelErr != nil && channel != "agent" {
			return nil, mcpCommandOutput{}, channelErr
		}
		start := time.Now()
		var truncated bool
		if channel == "agent" {
			out, code, agentErr := h.runAgentCommand(ctx, in.HostID, auth.userID, in.Command, timeout)
			if shouldFallbackToSSH(agentErr) && host.ConnectionType == "hybrid" {
				out, code, truncated, agentErr = h.sessions.RunCommand(ctx, host, in.Command, timeout)
				duration := time.Since(start).Milliseconds()
				sum := sha256.Sum256([]byte(in.Command))
				audit(ctx, "ssh_exec", in.HostID, map[string]any{"command_sha256": hex.EncodeToString(sum[:]), "exit_code": code, "duration_ms": duration, "truncated": truncated, "connection_type": "ssh_fallback"})
				if agentErr != nil {
					return nil, mcpCommandOutput{}, agentErr
				}
				return nil, mcpCommandOutput{Output: out, ExitCode: code, DurationMS: duration, Truncated: truncated}, nil
			}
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "sftp_list", Title: "List remote files", Description: "List files through Agent first, falling back to verified SFTP for hybrid devices.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFilesInput) (*mcp.CallToolResult, mcpFileListOutput, error) {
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
		if usesAgentChannel(host, CapabilityFilesystemRead) {
			output, e := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_list", map[string]any{"path": in.Path}, 55*time.Second)
			if shouldFallbackToSSH(e) && host.ConnectionType == "hybrid" {
				if auth.pathRestrictionsEnabled {
					entries, clean, err = h.sessions.ListFilesWithinRoots(ctx, host, in.Path, auth.allowedPaths)
				} else {
					entries, clean, err = h.sessions.ListFiles(ctx, host, in.Path)
				}
			} else if e != nil {
				return nil, mcpFileListOutput{}, e
			} else {
				if e = json.Unmarshal([]byte(output), &entries); e != nil {
					return nil, mcpFileListOutput{}, errors.New("agent returned an invalid directory listing")
				}
				clean = in.Path
				if clean == "" {
					clean = "."
				}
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "sftp_read", Title: "Read remote file", Description: "Read a UTF-8 file through Agent first, falling back to verified SFTP for hybrid devices; returns SHA-256.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFileInput) (*mcp.CallToolResult, mcpFileOutput, error) {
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
		if usesAgentChannel(host, CapabilityFilesystemRead) {
			output, e := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_read", map[string]any{"path": in.Path, "max_bytes": 2 << 20}, 55*time.Second)
			if shouldFallbackToSSH(e) && host.ConnectionType == "hybrid" {
				if auth.pathRestrictionsEnabled {
					data, hash, err = h.sessions.ReadTextFileWithinRoots(ctx, host, in.Path, auth.allowedPaths)
				} else {
					data, hash, err = h.sessions.ReadTextFile(ctx, host, in.Path)
				}
			} else if e != nil {
				return nil, mcpFileOutput{}, e
			} else {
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
			}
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "sftp_write", Title: "Write remote file", Description: "Write a UTF-8 file through Agent first, falling back to verified SFTP for hybrid devices. Requires a SHA-256 read version, a backup, and human approval when configured.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpWriteInput) (*mcp.CallToolResult, mcpWriteOutput, error) {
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
		if usesAgentChannel(host, CapabilityFilesystemWrite) {
			output, agentErr := h.runAgentTask(ctx, in.HostID, auth.userID, "fs_write", map[string]any{"path": in.Path, "content_base64": base64.StdEncoding.EncodeToString([]byte(in.Content)), "expected_sha256": in.ExpectedSHA256, "max_bytes": 2 << 20}, 55*time.Second)
			if shouldFallbackToSSH(agentErr) && host.ConnectionType == "hybrid" {
				if auth.pathRestrictionsEnabled {
					sum, backup, err = h.sessions.SaveTextFileWithinRoots(ctx, host, in.Path, in.ExpectedSHA256, []byte(in.Content), auth.allowedPaths)
				} else {
					sum, backup, err = h.sessions.SaveTextFile(ctx, host, in.Path, in.ExpectedSHA256, []byte(in.Content))
				}
			} else if agentErr != nil {
				return nil, mcpWriteOutput{}, agentErr
			} else {
				var result struct {
					SHA256     string `json:"sha256"`
					BackupPath string `json:"backup_path"`
				}
				if err := json.Unmarshal([]byte(output), &result); err != nil {
					return nil, mcpWriteOutput{}, errors.New("agent returned an invalid write response")
				}
				sum, backup = result.SHA256, result.BackupPath
			}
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "sftp_delete", Title: "Delete remote file", Description: "Delete a remote file or empty directory through Agent first, falling back to verified SFTP for hybrid devices. Requires write scope and approval when configured.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFileInput) (*mcp.CallToolResult, map[string]string, error) {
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
		if usesAgentChannel(host, CapabilityFilesystemManage) {
			_, err = h.runAgentTask(ctx, in.HostID, auth.userID, "fs_delete", map[string]any{"path": in.Path}, 55*time.Second)
			if shouldFallbackToSSH(err) && host.ConnectionType == "hybrid" {
				err = h.sessions.DeleteFile(ctx, host, in.Path)
			}
		} else {
			err = h.sessions.DeleteFile(ctx, host, in.Path)
		}
		if err != nil {
			return nil, nil, err
		}
		audit(ctx, "sftp_delete", in.HostID, map[string]any{"path": in.Path, "approval_id": in.ApprovalID})
		return nil, map[string]string{"status": "deleted", "path": in.Path}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "sftp_rename", Title: "Move or rename remote file", Description: "Rename or move a remote file or directory through Agent first, falling back to verified SFTP for hybrid devices. Destination must not exist. Requires write scope and approval when configured.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpRenameInput) (*mcp.CallToolResult, map[string]string, error) {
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
		if usesAgentChannel(host, CapabilityFilesystemManage) {
			_, err = h.runAgentTask(ctx, in.HostID, auth.userID, "fs_rename", map[string]any{"path": in.From, "to": in.To}, 55*time.Second)
			if shouldFallbackToSSH(err) && host.ConnectionType == "hybrid" {
				err = h.sessions.RenameFile(ctx, host, in.From, in.To)
			}
		} else {
			err = h.sessions.RenameFile(ctx, host, in.From, in.To)
		}
		if err != nil {
			return nil, nil, err
		}
		audit(ctx, "sftp_rename", in.HostID, map[string]any{"from": in.From, "to": in.To, "approval_id": in.ApprovalID})
		return nil, map[string]string{"status": "renamed", "from": in.From, "to": in.To}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "sftp_mkdir", Title: "Create remote directory", Description: "Create a directory through Agent first, falling back to verified SFTP for hybrid devices. Requires write scope and approval when configured.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFileInput) (*mcp.CallToolResult, map[string]string, error) {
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
		if usesAgentChannel(host, CapabilityFilesystemManage) {
			_, err = h.runAgentTask(ctx, in.HostID, auth.userID, "fs_mkdir", map[string]any{"path": in.Path}, 55*time.Second)
			if shouldFallbackToSSH(err) && host.ConnectionType == "hybrid" {
				err = h.sessions.MakeDirectory(ctx, host, in.Path)
			}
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "ssh_exec_many", Title: "Run SSH command on multiple devices", Description: "Run the same command on up to ten selected devices, preferring Agent and falling back to verified SSH for hybrid devices. Every target must be authorized; approval-required identities receive one approval per device before execution.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpMultiCommandInput) (*mcp.CallToolResult, mcpMultiCommandOutput, error) {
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
			var out string
			var code int
			var err error
			if usesAgentChannel(host, CapabilityCommandExecution) {
				out, code, err = h.runAgentCommand(ctx, host.ID, auth.userID, in.Command, timeout)
			} else {
				out, code, _, err = h.sessions.RunCommand(ctx, host, in.Command, timeout)
			}
			if shouldFallbackToSSH(err) && host.ConnectionType == "hybrid" {
				out, code, _, err = h.sessions.RunCommand(ctx, host, in.Command, timeout)
			}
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "job_start", Title: "Start remote background job", Description: "Start a bounded remote command job through Agent first, falling back to verified SSH for hybrid devices; it continues after the MCP request returns. Maximum runtime is 60 seconds. Approval is required when configured.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpJobInput) (*mcp.CallToolResult, map[string]any, error) {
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
		in.Environment = normalizeJobEnvironment(in.Environment)
		if !supportedSecretEnvironments[in.Environment] {
			return nil, nil, errors.New("unsupported job environment")
		}
		if err := validateJobSecretBindings(in.SecretRefs); err != nil {
			return nil, nil, err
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
			Environment    string
			SecretRefs     map[string]string
		}{in.Command, in.TimeoutSeconds, in.Environment, in.SecretRefs})
		if auth.requireApproval {
			if in.ApprovalID == "" {
				id, e := h.createMCPApproval(ctx, auth, in.HostID, "run_command", hash, map[string]any{"command": in.Command, "timeout_seconds": in.TimeoutSeconds, "environment": in.Environment, "secret_ids": secretReferenceIDs(in.SecretRefs), "job": true})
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
		secretEnvironment, secretIDs, err := h.resolveJobSecretBindings(ctx, auth.userID, in.HostID, in.Environment, in.SecretRefs)
		if err != nil {
			return nil, nil, err
		}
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
			clear(secretEnvironment)
			return nil, nil, errors.New("at most ten active jobs per MCP identity")
		}
		if err := h.persistRemoteJob(ctx, job); err != nil {
			h.mcpJobMu.Unlock()
			cancel()
			clear(secretEnvironment)
			return nil, nil, fmt.Errorf("could not persist job: %w", err)
		}
		h.mcpJobs[id] = job
		h.mcpJobMu.Unlock()
		go func() {
			defer clear(secretEnvironment)
			var out string
			var code int
			var runErr error
			channel, channelErr := deviceChannelForHost(host, CapabilityCommandExecution)
			if channelErr != nil {
				runErr = channelErr
			} else if channel == "agent" {
				var payload json.RawMessage
				payload, runErr = encryptAgentJobPayload(h.encryptionKey, in.Command, secretEnvironment)
				if runErr == nil {
					out, runErr = h.runAgentTask(jobCtx, host.ID, auth.userID, "job_exec", payload, timeout)
				}
			} else {
				out, code, _, runErr = h.sessions.RunCommandWithEnv(jobCtx, host, in.Command, timeout, secretEnvironment)
			}
			finished := time.Now()
			h.mcpJobMu.Lock()
			defer h.mcpJobMu.Unlock()
			job.Output = boundJobText(redactSecretValues(out, secretEnvironment), maxJobOutputBytes)
			job.ExitCode = code
			if runErr != nil {
				job.Error = redactSecretValues(runErr.Error(), secretEnvironment)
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
		audit(ctx, "job_start", in.HostID, map[string]any{"job_id": id, "timeout_seconds": int(timeout.Seconds()), "environment": in.Environment, "secret_ids": secretIDs})
		return nil, map[string]any{"job_id": id, "status": "running"}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "job_status", Title: "Get remote job status", Description: "Read the status, exit code and bounded output of a job started by this MCP identity.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpJobInput) (*mcp.CallToolResult, *mcpJob, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		job, err := h.loadRemoteJob(ctx, in.JobID, auth.userID, auth.tokenID)
		if err != nil {
			return nil, nil, errors.New("job not found for this MCP identity")
		}
		return nil, job, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "job_stop", Title: "Stop remote job", Description: "Cancel a running remote job started by this MCP identity on Agent or SSH.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpJobInput) (*mcp.CallToolResult, map[string]string, error) {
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "job_list", Title: "List remote jobs", Description: "List recent background jobs started by this MCP identity.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []mcpJob, error) {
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
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "session_open", Title: "Open persistent device session", Description: "Open a persistent interactive shell, preferring Agent and falling back to verified SSH for hybrid devices. Requires exec scope, unrestricted command policy and approval disabled for this token.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSessionOpenInput) (*mcp.CallToolResult, mcpSessionOutput, error) {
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
		transportType, _ := deviceChannelForHost(host, CapabilityInteractiveTerminal)
		if err := h.db.QueryRowContext(ctx, "INSERT INTO terminal_sessions(user_id,host_id,state,cols,rows,transport_type) VALUES($1,$2,'connecting',120,40,$3) RETURNING id::text", auth.userID, in.HostID, transportType).Scan(&id); err != nil {
			return nil, mcpSessionOutput{}, err
		}
		if usesAgentChannel(host, CapabilityInteractiveTerminal) {
			_, openErr := h.runAgentTask(ctx, in.HostID, auth.userID, "terminal_open", map[string]any{"session_id": id, "cols": 120, "rows": 40}, 15*time.Second)
			if shouldFallbackToSSH(openErr) && host.ConnectionType == "hybrid" {
				_, openErr = h.sessions.Start(ctx, id, host, terminal.Dimensions{Rows: 40, Cols: 120})
				if openErr == nil {
					transportType = "ssh"
					_, _ = h.db.ExecContext(ctx, "UPDATE terminal_sessions SET transport_type='ssh' WHERE id=$1", id)
				}
			}
			if openErr != nil {
				_, _ = h.db.ExecContext(ctx, "UPDATE terminal_sessions SET state='failed',ended_at=now() WHERE id=$1", id)
				return nil, mcpSessionOutput{}, openErr
			}
		} else {
			if _, err := h.sessions.Start(ctx, id, host, terminal.Dimensions{Rows: 40, Cols: 120}); err != nil {
				_, _ = h.db.ExecContext(ctx, "UPDATE terminal_sessions SET state='failed',ended_at=now() WHERE id=$1", id)
				return nil, mcpSessionOutput{}, err
			}
		}
		_, _ = h.db.ExecContext(ctx, "UPDATE terminal_sessions SET state='active' WHERE id=$1", id)
		h.mcpSessionMu.Lock()
		if h.mcpSessionOwners == nil {
			h.mcpSessionOwners = make(map[string]string)
		}
		if h.mcpSessionCursors == nil {
			h.mcpSessionCursors = make(map[string]int64)
		}
		h.mcpSessionOwners[id] = auth.tokenID
		h.mcpSessionCursors[id] = 0
		h.mcpSessionMu.Unlock()
		audit(ctx, "session_open", in.HostID, map[string]any{"session_id": id, "transport_type": transportType})
		return nil, mcpSessionOutput{SessionID: id, HostID: in.HostID, Status: "connected"}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "session_exec", Title: "Execute in persistent session", Description: "Send a command to an open persistent shell on Agent or SSH and collect its output. Only the token that opened the session may use it.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSessionInput) (*mcp.CallToolResult, mcpSessionOutput, error) {
		if err := require("exec"); err != nil {
			return nil, mcpSessionOutput{}, err
		}
		if in.Command == "" || len(in.Command) > 16<<10 || strings.ContainsRune(in.Command, '\x00') {
			return nil, mcpSessionOutput{}, errors.New("command must be non-empty and at most 16 KiB")
		}
		h.mcpSessionMu.Lock()
		owner := h.mcpSessionOwners[in.SessionID]
		cursor := h.mcpSessionCursors[in.SessionID]
		h.mcpSessionMu.Unlock()
		if owner == "" || owner != auth.tokenID {
			return nil, mcpSessionOutput{}, errors.New("session not found for this MCP identity")
		}
		var hostID, transportType, state string
		if err := h.db.QueryRowContext(ctx, "SELECT host_id::text,transport_type,state FROM terminal_sessions WHERE id=$1 AND user_id=$2", in.SessionID, auth.userID).Scan(&hostID, &transportType, &state); err != nil {
			return nil, mcpSessionOutput{}, errors.New("session not found")
		}
		if !mcpTokenHostAllowed(ctx, h.db, auth, hostID) {
			return nil, mcpSessionOutput{}, errors.New("MCP token is not allowed to access this host")
		}
		if state != "active" {
			return nil, mcpSessionOutput{}, errors.New("session is not active")
		}
		if transportType == "agent" {
			encoded := base64.StdEncoding.EncodeToString([]byte(in.Command + "\n"))
			if _, err := h.db.ExecContext(ctx, "INSERT INTO agent_terminal_io(session_id,direction,data) VALUES($1,'input',$2)", in.SessionID, encoded); err != nil {
				return nil, mcpSessionOutput{}, err
			}
			var out strings.Builder
			quiet := time.NewTimer(1200 * time.Millisecond)
			defer quiet.Stop()
			ticker := time.NewTicker(50 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					rows, err := h.db.QueryContext(ctx, "SELECT id,data FROM agent_terminal_io WHERE session_id=$1 AND direction='output' AND id>$2 ORDER BY id LIMIT 256", in.SessionID, cursor)
					if err != nil {
						return nil, mcpSessionOutput{}, err
					}
					got := false
					for rows.Next() {
						var id int64
						var data string
						if err := rows.Scan(&id, &data); err != nil {
							rows.Close()
							return nil, mcpSessionOutput{}, err
						}
						decoded, err := base64.StdEncoding.DecodeString(data)
						if err != nil {
							rows.Close()
							return nil, mcpSessionOutput{}, errors.New("stored Agent terminal output is invalid")
						}
						out.Write(decoded)
						cursor = id
						got = true
					}
					rowsErr := rows.Err()
					rows.Close()
					if rowsErr != nil {
						return nil, mcpSessionOutput{}, rowsErr
					}
					if got {
						if !quiet.Stop() {
							select {
							case <-quiet.C:
							default:
							}
						}
						quiet.Reset(350 * time.Millisecond)
					}
				case <-quiet.C:
					h.mcpSessionMu.Lock()
					if h.mcpSessionCursors == nil {
						h.mcpSessionCursors = make(map[string]int64)
					}
					h.mcpSessionCursors[in.SessionID] = cursor
					h.mcpSessionMu.Unlock()
					audit(ctx, "session_exec", hostID, map[string]any{"session_id": in.SessionID, "output_bytes": out.Len(), "transport_type": "agent"})
					return nil, mcpSessionOutput{SessionID: in.SessionID, HostID: hostID, Output: out.String(), Status: "completed"}, nil
				case <-ctx.Done():
					return nil, mcpSessionOutput{}, ctx.Err()
				}
			}
		}
		active, ok := h.sessions.Get(in.SessionID)
		if !ok {
			return nil, mcpSessionOutput{}, errors.New("SSH session is closed")
		}
		if err := active.WriteInput([]byte(in.Command + "\n")); err != nil {
			return nil, mcpSessionOutput{}, err
		}
		var out strings.Builder
		timer := time.NewTimer(1200 * time.Millisecond)
		defer timer.Stop()
		for {
			select {
			case b, open := <-active.Output():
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
				audit(ctx, "session_exec", hostID, map[string]any{"session_id": in.SessionID, "output_bytes": out.Len(), "transport_type": "ssh"})
				return nil, mcpSessionOutput{SessionID: in.SessionID, HostID: hostID, Output: out.String(), Status: "completed"}, nil
			case <-active.Done():
				return nil, mcpSessionOutput{}, errors.New("SSH session ended")
			case <-ctx.Done():
				return nil, mcpSessionOutput{}, ctx.Err()
			}
		}
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "session_close", Title: "Close persistent session", Description: "Close a persistent shell opened by this MCP identity on Agent or SSH.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSessionInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("exec"); err != nil {
			return nil, nil, err
		}
		h.mcpSessionMu.Lock()
		owner := h.mcpSessionOwners[in.SessionID]
		if owner == auth.tokenID {
			delete(h.mcpSessionOwners, in.SessionID)
			delete(h.mcpSessionCursors, in.SessionID)
		}
		h.mcpSessionMu.Unlock()
		if owner != auth.tokenID {
			return nil, nil, errors.New("session not found for this MCP identity")
		}
		h.sessions.Close(in.SessionID)
		h.closeMCPTunnelSession(in.SessionID)
		h.markTerminalClosed(in.SessionID)
		if _, err := h.db.ExecContext(ctx, "UPDATE terminal_sessions SET state='closed',ended_at=COALESCE(ended_at,now()) WHERE id=$1 AND user_id=$2", in.SessionID, auth.userID); err != nil {
			return nil, nil, err
		}
		audit(ctx, "session_close", "", map[string]any{"session_id": in.SessionID})
		return nil, map[string]string{"status": "closed"}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "session_list", Title: "List persistent sessions", Description: "List persistent Agent and SSH sessions opened by this MCP identity.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []mcpSessionOutput, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		h.mcpSessionMu.Lock()
		owned := make([]string, 0)
		for id, owner := range h.mcpSessionOwners {
			if owner == auth.tokenID {
				owned = append(owned, id)
			}
		}
		h.mcpSessionMu.Unlock()
		out := []mcpSessionOutput{}
		for _, id := range owned {
			var hostID, state string
			err := h.db.QueryRowContext(ctx, "SELECT host_id::text,state FROM terminal_sessions WHERE id=$1 AND user_id=$2", id, auth.userID).Scan(&hostID, &state)
			if err == nil && state == "active" && (!auth.hostRestrictionsEnabled || mcpHostAllowed(auth.allowedHosts, hostID)) {
				out = append(out, mcpSessionOutput{SessionID: id, HostID: hostID, Status: "connected"})
			}
		}
		return nil, out, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "ssh_keys_create", Title: "Generate and save SSH key", Description: "Generate an Ed25519 keypair and store the private half encrypted in the account vault. Only public metadata is returned. Requires write scope.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSSHKeyCreateInput) (*mcp.CallToolResult, mcpSSHKeyPublic, error) {
		if err := require("write"); err != nil {
			return nil, mcpSSHKeyPublic{}, err
		}
		name := strings.TrimSpace(in.Name)
		if name == "" || len(name) > 80 {
			return nil, mcpSSHKeyPublic{}, errors.New("key name must be between 1 and 80 characters")
		}
		generated, err := keyvault.Generate(name)
		if err != nil {
			return nil, mcpSSHKeyPublic{}, err
		}
		sealed, err := secretbox.Encrypt(h.encryptionKey, generated.PrivateKey)
		if err != nil {
			return nil, mcpSSHKeyPublic{}, err
		}
		var out mcpSSHKeyPublic
		err = h.db.QueryRowContext(ctx, "INSERT INTO ssh_keys(user_id,name,key_type,public_key,fingerprint,private_key_ciphertext) VALUES($1,$2,$3,$4,$5,$6) RETURNING id::text,name,key_type,public_key,fingerprint,created_at::text", auth.userID, generated.Name, generated.KeyType, generated.PublicKey, generated.Fingerprint, []byte(sealed)).Scan(&out.ID, &out.Name, &out.KeyType, &out.PublicKey, &out.Fingerprint, &out.CreatedAt)
		if err != nil {
			return nil, mcpSSHKeyPublic{}, err
		}
		audit(ctx, "ssh_keys_create", "", map[string]any{"key_id": out.ID, "fingerprint": out.Fingerprint})
		return nil, out, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "ssh_key_delete", Title: "Delete saved SSH key", Description: "Delete a saved SSH key only when it is not attached to a device. Requires write scope.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSSHKeyIDInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("write"); err != nil {
			return nil, nil, err
		}
		var inUse bool
		if err := h.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM hosts WHERE ssh_key_id=$1 AND user_id=$2)", in.KeyID, auth.userID).Scan(&inUse); err != nil {
			return nil, nil, err
		}
		if inUse {
			return nil, nil, errors.New("SSH key is attached to a saved device; detach it before deletion")
		}
		res, err := h.db.ExecContext(ctx, "DELETE FROM ssh_keys WHERE id=$1 AND user_id=$2", in.KeyID, auth.userID)
		if err != nil {
			return nil, nil, err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return nil, nil, errors.New("SSH key not found")
		}
		audit(ctx, "ssh_key_delete", "", map[string]any{"key_id": in.KeyID})
		return nil, map[string]string{"status": "deleted"}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "ssh_key_install", Title: "Install SSH public key on device", Description: "Install a saved public key into authorized_keys using a timestamped backup. Requires write scope and approval when enabled.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSSHKeyInstallInput) (*mcp.CallToolResult, map[string]any, error) {
		if err := require("write"); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		var pub, fp string
		if err := h.db.QueryRowContext(ctx, "SELECT public_key,fingerprint FROM ssh_keys WHERE id=$1 AND user_id=$2", in.KeyID, auth.userID).Scan(&pub, &fp); err != nil {
			return nil, nil, errors.New("SSH key not found")
		}
		payload := map[string]any{"host_id": in.HostID, "key_id": in.KeyID, "fingerprint": fp}
		if err := authorizeMutation(ctx, "ssh_key_install", in.HostID, in.ApprovalID, payload, payload); err != nil {
			return nil, nil, err
		}
		added, backup, err := h.sessions.InstallAuthorizedKey(ctx, host, pub)
		if err != nil {
			return nil, nil, err
		}
		audit(ctx, "ssh_key_install", in.HostID, map[string]any{"key_id": in.KeyID, "fingerprint": fp, "installed": added, "backup_path": backup})
		return nil, map[string]any{"installed": added, "already_installed": !added, "fingerprint": fp, "backup_path": backup}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "host_key_trust", Title: "Trust SSH host key", Description: "Pin the exact SSH host public key returned by host_key_probe. Public key and SHA256 fingerprint must match. Requires write scope and approval when enabled.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostKeyTrustInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("write"); err != nil {
			return nil, nil, err
		}
		if _, err := load(ctx, in.HostID); err != nil {
			return nil, nil, err
		}
		raw, err := base64.StdEncoding.DecodeString(in.PublicKey)
		if err != nil {
			return nil, nil, errors.New("invalid public key Base64")
		}
		key, err := ssh.ParsePublicKey(raw)
		if err != nil || terminal.HostKeyFingerprint(key) != in.Fingerprint {
			return nil, nil, errors.New("public key and fingerprint do not match")
		}
		digest := sha256.Sum256(key.Marshal())
		payload := map[string]any{"fingerprint": in.Fingerprint, "public_key_sha256": hex.EncodeToString(digest[:])}
		if err := authorizeMutation(ctx, "host_key_trust", in.HostID, in.ApprovalID, payload, payload); err != nil {
			return nil, nil, err
		}
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, nil, err
		}
		defer tx.Rollback()
		var previous sql.NullString
		if err := tx.QueryRowContext(ctx, "SELECT trusted_host_key_fingerprint FROM hosts WHERE id=$1 AND user_id=$2 FOR UPDATE", in.HostID, auth.userID).Scan(&previous); err != nil {
			return nil, nil, errors.New("device not found")
		}
		action := "trusted"
		if previous.Valid && previous.String != in.Fingerprint {
			action = "rotated"
		}
		if _, err = tx.ExecContext(ctx, "UPDATE hosts SET trusted_host_key=$1,trusted_host_key_fingerprint=$2,host_key_trusted_at=now() WHERE id=$3 AND user_id=$4", key.Marshal(), in.Fingerprint, in.HostID, auth.userID); err != nil {
			return nil, nil, err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO host_key_history(user_id,host_id,action,previous_fingerprint,current_fingerprint) VALUES($1,$2,$3,$4,$5)", auth.userID, in.HostID, action, nullableString(previous), in.Fingerprint); err != nil {
			return nil, nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "host_key_trust", in.HostID, map[string]any{"fingerprint": in.Fingerprint, "action": action})
		return nil, map[string]string{"status": "trusted", "action": action, "fingerprint": in.Fingerprint}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "host_key_untrust", Title: "Remove trusted SSH host key", Description: "Remove the pinned SSH host key. The next connection must be explicitly probed and trusted again. Requires write scope and approval when enabled.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostKeyUntrustInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("write"); err != nil {
			return nil, nil, err
		}
		if _, err := load(ctx, in.HostID); err != nil {
			return nil, nil, err
		}
		payload := map[string]any{"host_id": in.HostID, "action": "untrust"}
		if err := authorizeMutation(ctx, "host_key_untrust", in.HostID, in.ApprovalID, payload, payload); err != nil {
			return nil, nil, err
		}
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, nil, err
		}
		defer tx.Rollback()
		var previous sql.NullString
		if err := tx.QueryRowContext(ctx, "SELECT trusted_host_key_fingerprint FROM hosts WHERE id=$1 AND user_id=$2 FOR UPDATE", in.HostID, auth.userID).Scan(&previous); err != nil {
			return nil, nil, errors.New("device not found")
		}
		if _, err := tx.ExecContext(ctx, "UPDATE hosts SET trusted_host_key=NULL,trusted_host_key_fingerprint=NULL,host_key_trusted_at=NULL WHERE id=$1 AND user_id=$2", in.HostID, auth.userID); err != nil {
			return nil, nil, err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO host_key_history(user_id,host_id,action,previous_fingerprint,current_fingerprint) VALUES($1,$2,'untrusted',$3,NULL)", auth.userID, in.HostID, nullableString(previous)); err != nil {
			return nil, nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "host_key_untrust", in.HostID, map[string]any{"previous_fingerprint": nullableString(previous)})
		return nil, map[string]string{"status": "untrusted"}, nil
	})

	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "host_create", Title: "Add SSH device", Description: "Save an SSH device owned by this account. Inline password/private-key credentials are encrypted at rest and never returned or audited. Use agent_enrollment_create for outbound Agents. Requires write scope.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostCreateInput) (*mcp.CallToolResult, MCPDevice, error) {
		if err := require("write"); err != nil {
			return nil, MCPDevice{}, err
		}
		if auth.hostRestrictionsEnabled {
			return nil, MCPDevice{}, errors.New("host creation requires an unrestricted MCP token")
		}
		input := hosts.HostInput{Name: in.Name, Hostname: in.Hostname, Port: in.Port, Username: in.Username, AuthType: in.AuthType, KeyID: in.KeyID, JumpHostID: in.JumpHostID, Credential: in.Credential, Notes: in.Notes}
		if input.AuthType == "agent" {
			return nil, MCPDevice{}, errors.New("use agent_enrollment_create to add an outbound Agent")
		}
		if err := input.Validate(); err != nil {
			return nil, MCPDevice{}, err
		}
		if input.JumpHostID != "" {
			if err := validateOwnedJumpSelection(ctx, h.db, auth.userID, input.JumpHostID); err != nil {
				return nil, MCPDevice{}, err
			}
		}
		var keyID any
		if input.AuthType == "vault_key" {
			var exists bool
			if err := h.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM ssh_keys WHERE id=$1 AND user_id=$2)", input.KeyID, auth.userID).Scan(&exists); err != nil {
				return nil, MCPDevice{}, err
			}
			if !exists {
				return nil, MCPDevice{}, errors.New("SSH key not found")
			}
			keyID = input.KeyID
		}
		var encrypted []byte
		if input.Credential != "" {
			sealed, err := secretbox.Encrypt(h.encryptionKey, input.Credential)
			if err != nil {
				return nil, MCPDevice{}, err
			}
			encrypted = []byte(sealed)
		}
		var out MCPDevice
		err := h.db.QueryRowContext(ctx, "INSERT INTO hosts(user_id,name,hostname,port,username,auth_type,credential_ciphertext,notes,ssh_key_id,jump_host_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,'')::uuid) RETURNING id::text,name,hostname,port,username,COALESCE(jump_host_id::text,''),connection_type", auth.userID, input.Name, input.Hostname, input.Port, input.Username, input.AuthType, encrypted, strings.TrimSpace(input.Notes), keyID, input.JumpHostID).Scan(&out.ID, &out.Name, &out.Hostname, &out.Port, &out.Username, &out.JumpHostID, &out.ConnectionType)
		if err != nil {
			return nil, MCPDevice{}, err
		}
		audit(ctx, "host_create", out.ID, map[string]any{"name": out.Name, "hostname": out.Hostname, "port": out.Port, "username": out.Username, "auth_type": input.AuthType})
		return nil, out, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "host_delete", Title: "Delete saved device", Description: "Delete one owned device identity, including its linked SSH and Agent channels and dependent terminal-session records. Requires write scope and approval when enabled.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostDeleteInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("write"); err != nil {
			return nil, nil, err
		}
		if _, err := load(ctx, in.HostID); err != nil {
			return nil, nil, err
		}
		payload := map[string]any{"host_id": in.HostID, "action": "delete"}
		if err := authorizeMutation(ctx, "host_delete", in.HostID, in.ApprovalID, payload, payload); err != nil {
			return nil, nil, err
		}
		res, err := h.db.ExecContext(ctx, "DELETE FROM hosts WHERE id=$1 AND user_id=$2", in.HostID, auth.userID)
		if err != nil {
			return nil, nil, err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return nil, nil, errors.New("device not found")
		}
		audit(ctx, "host_delete", in.HostID, map[string]any{"deleted": true})
		return nil, map[string]string{"status": "deleted"}, nil
	})

	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "ssh_config_parse", Title: "Parse OpenSSH client config", Description: "Parse a bounded, non-executable subset of OpenSSH client configuration into host entries. ProxyCommand, Include and Match are rejected; no commands are executed. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSSHConfigParseInput) (*mcp.CallToolResult, []sshconfig.Entry, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		entries, err := sshconfig.Parse(in.Config)
		if err != nil {
			return nil, nil, err
		}
		audit(ctx, "ssh_config_parse", "", map[string]any{"host_count": len(entries)})
		return nil, entries, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "ssh_config_export", Title: "Export authorized SSH config", Description: "Render a safe OpenSSH config for this token's authorized saved devices. Credentials and private keys are never exported; required jump-chain aliases are included only for authorized destinations. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, map[string]any, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, "SELECT id::text,name,hostname,port,username,COALESCE(jump_host_id::text,''),notes FROM hosts WHERE user_id=$1 ORDER BY name", auth.userID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		type savedHost struct {
			id, name, hostname, username, parent, notes string
			port                                        int
			entry                                       sshconfig.Entry
		}
		all := map[string]savedHost{}
		used := map[string]bool{}
		for rows.Next() {
			var v savedHost
			if err := rows.Scan(&v.id, &v.name, &v.hostname, &v.port, &v.username, &v.parent, &v.notes); err != nil {
				return nil, nil, err
			}
			v.entry = sshconfig.Entry{Alias: exportAlias(v.name, v.id, used), Hostname: v.hostname, Port: v.port, Username: v.username}
			const prefix = "Imported IdentityFile reference: "
			if strings.HasPrefix(v.notes, prefix) {
				v.entry.IdentityFile = strings.TrimSpace(strings.TrimPrefix(v.notes, prefix))
			}
			all[v.id] = v
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		selected := map[string]bool{}
		if auth.hostRestrictionsEnabled {
			for _, id := range auth.allowedHosts {
				if _, ok := all[id]; ok {
					selected[id] = true
				}
			}
		} else {
			for id := range all {
				selected[id] = true
			}
		}
		for id := range selected {
			parent := all[id].parent
			depth := 0
			for parent != "" {
				depth++
				if depth > 3 {
					return nil, nil, errors.New("saved SSH jump chain exceeds three hops")
				}
				hop, ok := all[parent]
				if !ok {
					return nil, nil, errors.New("saved SSH jump host is missing")
				}
				selected[parent] = true
				parent = hop.parent
			}
		}
		entries := make([]sshconfig.Entry, 0, len(selected))
		for id, v := range all {
			if !selected[id] {
				continue
			}
			chain := []string{}
			parent := v.parent
			for parent != "" {
				hop, ok := all[parent]
				if !ok {
					return nil, nil, errors.New("saved SSH jump host is missing")
				}
				chain = append(chain, hop.entry.Alias)
				parent = hop.parent
			}
			for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
				chain[i], chain[j] = chain[j], chain[i]
			}
			v.entry.ProxyJump = chain
			entries = append(entries, v.entry)
		}
		content, err := sshconfig.Render(entries)
		if err != nil {
			return nil, nil, err
		}
		audit(ctx, "ssh_config_export", "", map[string]any{"host_count": len(entries)})
		return nil, map[string]any{"content": content, "host_count": len(entries)}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "host_security_events", Title: "Read SSH host security events", Description: "Read recent SSH host-key probe, trust, rotation, untrust and connection-diagnostic events for an authorized device. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostSecurityEventsInput) (*mcp.CallToolResult, []mcpHostSecurityEvent, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		if _, err := load(ctx, in.HostID); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, "SELECT id,action,previous_fingerprint,current_fingerprint,created_at FROM (SELECT id,action,previous_fingerprint,current_fingerprint,created_at FROM host_key_history WHERE user_id=$1 AND host_id=$2 UNION ALL SELECT id,action,metadata->>'previous_fingerprint',COALESCE(metadata->>'current_fingerprint',metadata->>'fingerprint'),created_at FROM audit_events WHERE user_id=$1 AND resource_type='host' AND resource_id=$2::text AND action IN ('ssh.host_key.probed','ssh.connection.diagnosed')) events ORDER BY created_at DESC LIMIT 50", auth.userID, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]mcpHostSecurityEvent, 0)
		for rows.Next() {
			var v mcpHostSecurityEvent
			if err := rows.Scan(&v.ID, &v.Action, &v.PreviousFingerprint, &v.CurrentFingerprint, &v.CreatedAt); err != nil {
				return nil, nil, err
			}
			out = append(out, v)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "host_security_events", in.HostID, map[string]any{"event_count": len(out)})
		return nil, out, nil
	})

	// Account-owned SSH key metadata. Private key material is never exposed through MCP.
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "ssh_keys_list", Title: "List saved SSH public keys", Description: "List saved SSH key names, public keys and fingerprints. Private key material is never returned. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []mcpSSHKeyPublic, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT id::text,name,key_type,public_key,fingerprint,created_at::text FROM ssh_keys WHERE user_id=$1 ORDER BY created_at DESC`, auth.userID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]mcpSSHKeyPublic, 0)
		for rows.Next() {
			var v mcpSSHKeyPublic
			if err := rows.Scan(&v.ID, &v.Name, &v.KeyType, &v.PublicKey, &v.Fingerprint, &v.CreatedAt); err != nil {
				return nil, nil, err
			}
			out = append(out, v)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "ssh_keys_list", "", map[string]any{"key_count": len(out)})
		return nil, out, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "host_key_probe", Title: "Probe SSH host key", Description: "Retrieve the currently presented SSH host public key and SHA256 fingerprint without trusting it. Requires read scope; host-key verification is never bypassed for connections.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostInput) (*mcp.CallToolResult, mcpHostKeyProbeOutput, error) {
		if err := require("read"); err != nil {
			return nil, mcpHostKeyProbeOutput{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpHostKeyProbeOutput{}, err
		}
		key, err := h.sessions.ProbeHostKeyVia(ctx, host)
		if err != nil {
			return nil, mcpHostKeyProbeOutput{}, err
		}
		out := mcpHostKeyProbeOutput{Algorithm: key.Type(), Fingerprint: terminal.HostKeyFingerprint(key), PublicKey: base64.StdEncoding.EncodeToString(key.Marshal()), Status: hostKeyProbeStatus(key.Marshal(), host.TrustedHostKey)}
		audit(ctx, "host_key_probe", in.HostID, map[string]any{"fingerprint": out.Fingerprint, "algorithm": out.Algorithm})
		return nil, out, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "host_key_history", Title: "Read SSH host-key history", Description: "Read trusted, rotated and removed SSH host-key fingerprint history for an authorized device. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpHostKeyHistoryInput) (*mcp.CallToolResult, []mcpHostKeyHistoryRecord, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		if _, err := load(ctx, in.HostID); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT action,COALESCE(previous_fingerprint,''),COALESCE(current_fingerprint,''),created_at FROM host_key_history WHERE user_id=$1 AND host_id=$2 ORDER BY created_at DESC LIMIT 50`, auth.userID, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]mcpHostKeyHistoryRecord, 0)
		for rows.Next() {
			var v mcpHostKeyHistoryRecord
			if err := rows.Scan(&v.Action, &v.PreviousFingerprint, &v.CurrentFingerprint, &v.CreatedAt); err != nil {
				return nil, nil, err
			}
			out = append(out, v)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "host_key_history", in.HostID, map[string]any{"event_count": len(out)})
		return nil, out, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "audit_events_list", Title: "List audit events", Description: "Read recent account audit events. When the MCP token is restricted to selected devices, host_id is required and events are limited to that device. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpAuditEventsInput) (*mcp.CallToolResult, []mcpAuditEventRecord, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		limit := in.Limit
		if limit == 0 {
			limit = 50
		}
		if limit < 1 || limit > 100 {
			return nil, nil, errors.New("limit must be between 1 and 100")
		}
		if auth.hostRestrictionsEnabled {
			if in.HostID == "" {
				return nil, nil, errors.New("host_id is required for device-restricted MCP tokens")
			}
			if _, err := load(ctx, in.HostID); err != nil {
				return nil, nil, err
			}
		} else if in.HostID != "" {
			if _, err := load(ctx, in.HostID); err != nil {
				return nil, nil, err
			}
		}
		var rows *sql.Rows
		var err error
		if in.HostID != "" {
			rows, err = h.db.QueryContext(ctx, `SELECT id,actor_type,action,resource_type,COALESCE(resource_id,''),metadata,created_at FROM audit_events WHERE user_id=$1 AND (resource_id=$2 OR metadata->>'host_id'=$2) ORDER BY created_at DESC LIMIT $3`, auth.userID, in.HostID, limit)
		} else {
			rows, err = h.db.QueryContext(ctx, `SELECT id,actor_type,action,resource_type,COALESCE(resource_id,''),metadata,created_at FROM audit_events WHERE user_id=$1 ORDER BY created_at DESC LIMIT $2`, auth.userID, limit)
		}
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]mcpAuditEventRecord, 0)
		for rows.Next() {
			var v mcpAuditEventRecord
			var metadataRaw []byte
			if err := rows.Scan(&v.ID, &v.ActorType, &v.Action, &v.ResourceType, &v.ResourceID, &metadataRaw, &v.CreatedAt); err != nil {
				return nil, nil, err
			}
			if len(metadataRaw) > 0 {
				if err := json.Unmarshal(metadataRaw, &v.Metadata); err != nil {
					return nil, nil, errors.New("audit event metadata is invalid")
				}
			}
			if v.Metadata == nil {
				v.Metadata = map[string]any{}
			}
			out = append(out, v)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "audit_events_list", in.HostID, map[string]any{"event_count": len(out)})
		return nil, out, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "agent_enrollment_create", Title: "Link Agent to an SSH device", Description: "Create a one-time 10-minute Agent enrollment code for an existing SSH device. An SSH device must be created first; enrollment attaches Agent to the same device identity and never creates a duplicate device. Requires write scope. The code is returned once; store it securely.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpAgentEnrollmentInput) (*mcp.CallToolResult, map[string]any, error) {
		if err := require("write"); err != nil {
			return nil, nil, err
		}
		if auth.hostRestrictionsEnabled {
			return nil, nil, errors.New("Agent enrollment requires an unrestricted MCP token")
		}
		hostID := strings.TrimSpace(in.HostID)
		if hostID == "" {
			return nil, nil, errors.New("add an SSH device before enrolling an Agent")
		}
		host, err := load(ctx, hostID)
		if err != nil {
			return nil, nil, err
		}
		if err := validateAgentEnrollmentTarget(hostID, host.ConnectionType, host.AuthType); err != nil {
			return nil, nil, err
		}
		var name string
		if err := h.db.QueryRowContext(ctx, `SELECT name FROM hosts WHERE id=$1 AND user_id=$2`, hostID, auth.userID).Scan(&name); err != nil {
			return nil, nil, errors.New("device not found")
		}
		code, err := randomAgentSecret("mtenroll_", 24)
		if err != nil {
			return nil, nil, err
		}
		if _, err := h.db.ExecContext(ctx, `INSERT INTO agent_enrollments(user_id,name,host_id,code_hash,expires_at) VALUES($1,$2,$3::uuid,$4,now()+interval '10 minutes')`, auth.userID, name, hostID, agentprotocol.TokenHash(code)); err != nil {
			return nil, nil, err
		}
		audit(ctx, "agent_enrollment_create", hostID, map[string]any{"device_name": name, "linked_host": true, "expires_in": 600})
		return nil, map[string]any{"code": code, "host_id": hostID, "expires_in": 600, "server_url": h.mcpPublicOrigin, "install_command": fmt.Sprintf("momken-terminal-agent enroll --server %s --code %s", h.mcpPublicOrigin, code)}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "agent_revoke", Title: "Revoke enrolled Agent device", Description: "Revoke only the Agent channel. For hybrid devices, preserve the same device identity and its SSH fallback channel. Requires write scope and human approval when configured.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpAgentRevokeInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("write"); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		if host.ConnectionType != "agent" && host.ConnectionType != "hybrid" {
			return nil, nil, errors.New("selected device does not have an enrolled Agent channel")
		}
		payload := map[string]any{"host_id": in.HostID, "action": "revoke"}
		if err := authorizeMutation(ctx, "agent_revoke", in.HostID, in.ApprovalID, payload, payload); err != nil {
			return nil, nil, err
		}
		var result sql.Result
		if host.ConnectionType == "hybrid" {
			result, err = h.db.ExecContext(ctx, `UPDATE hosts SET connection_type='ssh',agent_token_hash=NULL,agent_last_seen_at=NULL,agent_version=NULL WHERE id=$1 AND user_id=$2 AND connection_type='hybrid'`, in.HostID, auth.userID)
		} else {
			result, err = h.db.ExecContext(ctx, `DELETE FROM hosts WHERE id=$1 AND user_id=$2 AND connection_type='agent'`, in.HostID, auth.userID)
		}
		if err != nil {
			return nil, nil, err
		}
		n, _ := result.RowsAffected()
		if n != 1 {
			return nil, nil, errors.New("Agent device not found")
		}
		audit(ctx, "agent_revoke", in.HostID, map[string]any{"revoked": true, "ssh_preserved": host.ConnectionType == "hybrid"})
		return nil, map[string]string{"status": "revoked"}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "mcp_approval_status", Title: "List this token's approval requests", Description: "List pending and recent approval requests created by this MCP token. This tool cannot approve or reject requests; the account owner must decide through the Momken Terminal console. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []mcpApprovalStatusRecord, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT id::text,tool,COALESCE(host_id::text,''),status,requested_at,expires_at,payload_summary FROM mcp_approvals WHERE user_id=$1 AND token_id=$2 ORDER BY requested_at DESC LIMIT 50`, auth.userID, auth.tokenID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]mcpApprovalStatusRecord, 0)
		for rows.Next() {
			var v mcpApprovalStatusRecord
			if err := rows.Scan(&v.ID, &v.Tool, &v.HostID, &v.Status, &v.RequestedAt, &v.ExpiresAt, &v.PayloadSummary); err != nil {
				return nil, nil, err
			}
			if v.HostID == "" || !auth.hostRestrictionsEnabled || mcpHostAllowed(auth.allowedHosts, v.HostID) {
				out = append(out, v)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		return nil, out, nil
	})

	// Database-backed interactive terminal sessions and port forwarding.
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "terminal_sessions_list", Title: "List interactive terminal sessions", Description: "List recent interactive terminal sessions owned by this MCP identity. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []mcpTerminalSessionRecord, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT s.id::text,s.host_id::text,h.name,s.state,s.started_at,s.ended_at FROM terminal_sessions s JOIN hosts h ON h.id=s.host_id WHERE s.user_id=$1 ORDER BY s.started_at DESC LIMIT 50`, auth.userID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]mcpTerminalSessionRecord, 0)
		for rows.Next() {
			var v mcpTerminalSessionRecord
			if err := rows.Scan(&v.ID, &v.HostID, &v.HostName, &v.State, &v.StartedAt, &v.EndedAt); err != nil {
				return nil, nil, err
			}
			if !auth.hostRestrictionsEnabled || mcpHostAllowed(auth.allowedHosts, v.HostID) {
				out = append(out, v)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "terminal_sessions_list", "", map[string]any{"session_count": len(out)})
		return nil, out, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "terminal_session_open", Title: "Open interactive terminal", Description: "Open a persistent interactive terminal, preferring Agent and falling back to verified SSH for hybrid devices. Requires exec scope and the token's approval policy. Defaults to 120x36.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpTerminalOpenInput) (*mcp.CallToolResult, map[string]any, error) {
		if err := require("exec"); err != nil {
			return nil, nil, err
		}
		size := terminal.Dimensions{Cols: in.Cols, Rows: in.Rows}
		if in.Cols == 0 && in.Rows == 0 {
			size = terminal.Dimensions{Cols: 120, Rows: 36}
		}
		if err := size.Validate(); err != nil {
			return nil, nil, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, nil, err
		}
		if err := authorizeMutation(ctx, "terminal_session_open", in.HostID, in.ApprovalID, size, map[string]any{"cols": size.Cols, "rows": size.Rows}); err != nil {
			return nil, nil, err
		}
		var id string
		transportType, _ := deviceChannelForHost(host, CapabilityInteractiveTerminal)
		if err := h.db.QueryRowContext(ctx, "INSERT INTO terminal_sessions(user_id,host_id,state,cols,rows,transport_type) VALUES($1,$2,'connecting',$3,$4,$5) RETURNING id::text", auth.userID, in.HostID, size.Cols, size.Rows, transportType).Scan(&id); err != nil {
			return nil, nil, err
		}
		if usesAgentChannel(host, CapabilityInteractiveTerminal) {
			_, openErr := h.runAgentTask(ctx, in.HostID, auth.userID, "terminal_open", map[string]any{"session_id": id, "cols": size.Cols, "rows": size.Rows}, 15*time.Second)
			if shouldFallbackToSSH(openErr) && host.ConnectionType == "hybrid" {
				_, openErr = h.sessions.Start(ctx, id, host, size)
				if openErr == nil {
					_, _ = h.db.ExecContext(ctx, "UPDATE terminal_sessions SET transport_type='ssh' WHERE id=$1", id)
				}
			}
			if openErr != nil {
				_, _ = h.db.ExecContext(ctx, "UPDATE terminal_sessions SET state='failed',ended_at=now() WHERE id=$1", id)
				return nil, nil, openErr
			}
		} else {
			if _, err := h.sessions.Start(ctx, id, host, size); err != nil {
				_, _ = h.db.ExecContext(ctx, "UPDATE terminal_sessions SET state='failed',ended_at=now() WHERE id=$1", id)
				return nil, nil, err
			}
		}
		_, _ = h.db.ExecContext(ctx, `UPDATE terminal_sessions SET state='active' WHERE id=$1`, id)
		audit(ctx, "terminal_session_open", in.HostID, map[string]any{"session_id": id, "cols": size.Cols, "rows": size.Rows})
		return nil, map[string]any{"session_id": id, "host_id": in.HostID, "status": "active", "stream_url": "/api/v1/terminal/sessions/" + id + "/stream"}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "terminal_session_write", Title: "Send terminal input", Description: "Send up to 16 KiB of input to an interactive terminal session owned by this account. Requires exec scope; input content is never written to audit logs.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpTerminalInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("exec"); err != nil {
			return nil, nil, err
		}
		if len(in.Data) > 16<<10 {
			return nil, nil, errors.New("terminal input exceeds 16 KiB")
		}
		var hostID, connectionType, state string
		if err := h.db.QueryRowContext(ctx, `SELECT s.host_id::text,s.transport_type,s.state FROM terminal_sessions s JOIN hosts h ON h.id=s.host_id WHERE s.id=$1 AND s.user_id=$2`, in.SessionID, auth.userID).Scan(&hostID, &connectionType, &state); err != nil {
			return nil, nil, errors.New("terminal session not found")
		}
		if !mcpTokenHostAllowed(ctx, h.db, auth, hostID) {
			return nil, nil, errors.New("MCP token is not allowed to access this host")
		}
		if state != "active" {
			return nil, nil, errors.New("terminal session is not active")
		}
		inputHash := sha256.Sum256([]byte(in.Data))
		inputPayload := map[string]any{"session_id": in.SessionID, "sha256": hex.EncodeToString(inputHash[:]), "bytes": len(in.Data)}
		if err := authorizeMutation(ctx, "terminal_session_write", hostID, in.ApprovalID, inputPayload, map[string]any{"session_id": in.SessionID, "input_sha256": hex.EncodeToString(inputHash[:]), "input_bytes": len(in.Data)}); err != nil {
			return nil, nil, err
		}
		if active, ok := h.sessions.Get(in.SessionID); ok {
			if err := active.WriteInput([]byte(in.Data)); err != nil {
				return nil, nil, err
			}
		} else if connectionType == "agent" {
			if _, err := h.db.ExecContext(ctx, `INSERT INTO agent_terminal_io(session_id,direction,data) VALUES($1,'input',$2)`, in.SessionID, base64.StdEncoding.EncodeToString([]byte(in.Data))); err != nil {
				return nil, nil, err
			}
		} else {
			return nil, nil, errors.New("terminal session is no longer writable")
		}
		metadata := terminal.InputAuditMetadata([]byte(in.Data))
		audit(ctx, "terminal_session_write", hostID, map[string]any{"session_id": in.SessionID, "input_bytes": metadata["input_bytes"]})
		return nil, map[string]string{"status": "sent"}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "terminal_session_read", Title: "Read interactive terminal output", Description: "Read new output from an owned interactive SSH or Agent terminal session using a monotonically increasing cursor. Requires read scope; wait_ms is bounded to 1000.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpTerminalReadInput) (*mcp.CallToolResult, mcpTerminalReadOutput, error) {
		if err := require("read"); err != nil {
			return nil, mcpTerminalReadOutput{}, err
		}
		if in.Cursor < 0 {
			return nil, mcpTerminalReadOutput{}, errors.New("cursor must be non-negative")
		}
		if in.WaitMS < 0 || in.WaitMS > 1000 {
			return nil, mcpTerminalReadOutput{}, errors.New("wait_ms must be between 0 and 1000")
		}
		var hostID, connectionType, state string
		if err := h.db.QueryRowContext(ctx, `SELECT s.host_id::text,s.transport_type,s.state FROM terminal_sessions s JOIN hosts h ON h.id=s.host_id WHERE s.id=$1 AND s.user_id=$2`, in.SessionID, auth.userID).Scan(&hostID, &connectionType, &state); err != nil {
			return nil, mcpTerminalReadOutput{}, errors.New("terminal session not found")
		}
		if !mcpTokenHostAllowed(ctx, h.db, auth, hostID) {
			return nil, mcpTerminalReadOutput{}, errors.New("MCP token is not allowed to access this host")
		}
		out := mcpTerminalReadOutput{SessionID: in.SessionID, Cursor: in.Cursor, State: state}
		var output strings.Builder
		if connectionType == "agent" {
			rows, err := h.db.QueryContext(ctx, `SELECT id,data FROM agent_terminal_io WHERE session_id=$1 AND direction='output' AND id>$2 ORDER BY id LIMIT 256`, in.SessionID, in.Cursor)
			if err != nil {
				return nil, mcpTerminalReadOutput{}, err
			}
			defer rows.Close()
			for rows.Next() {
				var id int64
				var encoded string
				if err := rows.Scan(&id, &encoded); err != nil {
					return nil, mcpTerminalReadOutput{}, err
				}
				decoded, err := base64.StdEncoding.DecodeString(encoded)
				if err != nil {
					return nil, mcpTerminalReadOutput{}, errors.New("stored Agent terminal output is invalid")
				}
				output.Write(decoded)
				out.Cursor = id
			}
			if err := rows.Err(); err != nil {
				return nil, mcpTerminalReadOutput{}, err
			}
		} else if active, ok := h.sessions.Get(in.SessionID); ok {
			deadline := time.NewTimer(time.Duration(in.WaitMS) * time.Millisecond)
			defer deadline.Stop()
			ticker := time.NewTicker(20 * time.Millisecond)
			defer ticker.Stop()
		readLoop:
			for {
				chunk, next := active.ReadOutputSince(in.Cursor, 64<<10)
				if len(chunk) > 0 {
					output.Write(chunk)
					out.Cursor = next
					break readLoop
				}
				if in.WaitMS == 0 {
					break readLoop
				}
				select {
				case <-ticker.C:
					continue
				case <-deadline.C:
					break readLoop
				case <-active.Done():
					out.State = "closed"
					break readLoop
				case <-ctx.Done():
					return nil, mcpTerminalReadOutput{}, ctx.Err()
				}
			}
		} else {
			out.State = "closed"
		}
		out.Output = output.String()
		audit(ctx, "terminal_session_read", hostID, map[string]any{"session_id": in.SessionID, "output_bytes": len(out.Output), "cursor": out.Cursor})
		return nil, out, nil
	})

	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "terminal_session_resize", Title: "Resize interactive terminal", Description: "Resize an owned interactive terminal session. Requires exec scope.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpTerminalResizeInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("exec"); err != nil {
			return nil, nil, err
		}
		size := terminal.Dimensions{Cols: in.Cols, Rows: in.Rows}
		if err := size.Validate(); err != nil {
			return nil, nil, err
		}
		var hostID, connectionType, state string
		if err := h.db.QueryRowContext(ctx, `SELECT s.host_id::text,s.transport_type,s.state FROM terminal_sessions s JOIN hosts h ON h.id=s.host_id WHERE s.id=$1 AND s.user_id=$2`, in.SessionID, auth.userID).Scan(&hostID, &connectionType, &state); err != nil {
			return nil, nil, errors.New("terminal session not found")
		}
		if !mcpTokenHostAllowed(ctx, h.db, auth, hostID) {
			return nil, nil, errors.New("MCP token is not allowed to access this host")
		}
		if state != "active" {
			return nil, nil, errors.New("terminal session is not active")
		}
		resizePayload := map[string]any{"session_id": in.SessionID, "cols": size.Cols, "rows": size.Rows}
		if err := authorizeMutation(ctx, "terminal_session_resize", hostID, in.ApprovalID, resizePayload, resizePayload); err != nil {
			return nil, nil, err
		}
		if active, ok := h.sessions.Get(in.SessionID); ok {
			if err := active.Resize(size); err != nil {
				return nil, nil, err
			}
		} else if connectionType == "agent" {
			if _, err := h.db.ExecContext(ctx, `UPDATE terminal_sessions SET cols=$2,rows=$3 WHERE id=$1`, in.SessionID, size.Cols, size.Rows); err != nil {
				return nil, nil, err
			}
		} else {
			return nil, nil, errors.New("terminal session is no longer active")
		}
		audit(ctx, "terminal_session_resize", hostID, map[string]any{"session_id": in.SessionID, "cols": size.Cols, "rows": size.Rows})
		return nil, map[string]string{"status": "resized"}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "terminal_session_close", Title: "Close interactive terminal", Description: "Close an owned interactive terminal session. Requires exec scope and approval when enabled for the token.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSessionInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("exec"); err != nil {
			return nil, nil, err
		}
		var hostID string
		if err := h.db.QueryRowContext(ctx, `SELECT host_id::text FROM terminal_sessions WHERE id=$1 AND user_id=$2`, in.SessionID, auth.userID).Scan(&hostID); err != nil {
			return nil, nil, errors.New("terminal session not found")
		}
		if !mcpTokenHostAllowed(ctx, h.db, auth, hostID) {
			return nil, nil, errors.New("MCP token is not allowed to access this host")
		}
		closePayload := map[string]any{"session_id": in.SessionID}
		if err := authorizeMutation(ctx, "terminal_session_close", hostID, in.ApprovalID, closePayload, closePayload); err != nil {
			return nil, nil, err
		}
		h.sessions.Close(in.SessionID)
		h.closeMCPTunnelSession(in.SessionID)
		h.markTerminalClosed(in.SessionID)
		if _, err := h.db.ExecContext(ctx, `UPDATE terminal_sessions SET state='closed',ended_at=COALESCE(ended_at,now()) WHERE id=$1 AND user_id=$2`, in.SessionID, auth.userID); err != nil {
			return nil, nil, err
		}
		h.mcpSessionMu.Lock()
		delete(h.mcpSessionOwners, in.SessionID)
		delete(h.mcpSessionCursors, in.SessionID)
		h.mcpSessionMu.Unlock()
		audit(ctx, "terminal_session_close", hostID, map[string]any{"session_id": in.SessionID})
		return nil, map[string]string{"status": "closed"}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "terminal_tunnels_list", Title: "List terminal port forwards", Description: "List active port-forwarding tunnels for an owned SSH or hybrid Agent session. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSessionInput) (*mcp.CallToolResult, []terminal.TunnelInfo, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		var hostID string
		if err := h.db.QueryRowContext(ctx, `SELECT host_id::text FROM terminal_sessions WHERE id=$1 AND user_id=$2`, in.SessionID, auth.userID).Scan(&hostID); err != nil {
			return nil, nil, errors.New("terminal session not found")
		}
		if !mcpTokenHostAllowed(ctx, h.db, auth, hostID) {
			return nil, nil, errors.New("MCP token is not allowed to access this host")
		}
		active, ok := h.getMCPTunnelSession(in.SessionID)
		if !ok {
			var transportType string
			_ = h.db.QueryRowContext(ctx, "SELECT transport_type FROM terminal_sessions WHERE id=$1", in.SessionID).Scan(&transportType)
			if transportType == "agent" {
				return nil, []terminal.TunnelInfo{}, nil
			}
			return nil, nil, errors.New("terminal session is not active or does not support local tunnel control")
		}
		return nil, active.ListTunnels(), nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "terminal_tunnel_create", Title: "Create terminal port forward", Description: "Create a local, remote, or SOCKS tunnel attached to an owned SSH or hybrid Agent session; hybrid Agent PTYs use an SSH sidecar for forwarding. Requires exec scope. Public remote binds require explicit allow_public_bind=true.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpTerminalTunnelInput) (*mcp.CallToolResult, terminal.TunnelInfo, error) {
		if err := require("exec"); err != nil {
			return nil, terminal.TunnelInfo{}, err
		}
		var hostID string
		if err := h.db.QueryRowContext(ctx, `SELECT host_id::text FROM terminal_sessions WHERE id=$1 AND user_id=$2 AND state='active'`, in.SessionID, auth.userID).Scan(&hostID); err != nil {
			return nil, terminal.TunnelInfo{}, errors.New("active terminal session not found")
		}
		if !mcpTokenHostAllowed(ctx, h.db, auth, hostID) {
			return nil, terminal.TunnelInfo{}, errors.New("MCP token is not allowed to access this host")
		}
		tunnelPayload := map[string]any{"session_id": in.SessionID, "config": in.Config}
		if err := authorizeMutation(ctx, "terminal_tunnel_create", hostID, in.ApprovalID, tunnelPayload, tunnelPayload); err != nil {
			return nil, terminal.TunnelInfo{}, err
		}
		active, ok := h.getMCPTunnelSession(in.SessionID)
		if !ok {
			var transportType string
			_ = h.db.QueryRowContext(ctx, "SELECT transport_type FROM terminal_sessions WHERE id=$1", in.SessionID).Scan(&transportType)
			if transportType == "agent" {
				var err error
				active, err = h.ensureMCPTunnelSession(ctx, auth.userID, in.SessionID, hostID)
				if err != nil {
					return nil, terminal.TunnelInfo{}, err
				}
				ok = active != nil
			}
		}
		if !ok {
			return nil, terminal.TunnelInfo{}, errors.New("SSH tunnel channel is unavailable for this device")
		}
		info, err := active.AddTunnel(in.Config)
		if err != nil {
			return nil, terminal.TunnelInfo{}, err
		}
		audit(ctx, "terminal_tunnel_create", hostID, map[string]any{"session_id": in.SessionID, "tunnel_id": info.ID, "type": info.Type, "address": info.Address, "public_bind_approved": info.AllowPublicBind})
		return nil, info, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "terminal_tunnel_close", Title: "Close terminal port forward", Description: "Close an active port-forwarding tunnel on an owned SSH or hybrid Agent session. Requires exec scope.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpTerminalTunnelInput) (*mcp.CallToolResult, map[string]string, error) {
		if err := require("exec"); err != nil {
			return nil, nil, err
		}
		var hostID string
		if err := h.db.QueryRowContext(ctx, `SELECT host_id::text FROM terminal_sessions WHERE id=$1 AND user_id=$2`, in.SessionID, auth.userID).Scan(&hostID); err != nil {
			return nil, nil, errors.New("terminal session not found")
		}
		if !mcpTokenHostAllowed(ctx, h.db, auth, hostID) {
			return nil, nil, errors.New("MCP token is not allowed to access this host")
		}
		tunnelPayload := map[string]any{"session_id": in.SessionID, "tunnel_id": in.TunnelID}
		if err := authorizeMutation(ctx, "terminal_tunnel_close", hostID, in.ApprovalID, tunnelPayload, tunnelPayload); err != nil {
			return nil, nil, err
		}
		active, ok := h.getMCPTunnelSession(in.SessionID)
		if !ok {
			return nil, nil, errors.New("SSH tunnel channel is not open")
		}
		if !active.CloseTunnel(in.TunnelID) {
			return nil, nil, errors.New("tunnel not found")
		}
		audit(ctx, "terminal_tunnel_close", hostID, map[string]any{"session_id": in.SessionID, "tunnel_id": in.TunnelID})
		return nil, map[string]string{"status": "closed"}, nil
	})

	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "external_mcp_integrations_list", Title: "List external MCP integrations", Description: "List external remote MCP integrations owned by this account, including connection state and safe endpoint metadata. Never returns credentials. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []externalMCPIntegrationRecord, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT id::text, provider_key, display_name, endpoint_url, transport, auth_mode, state, last_handshake_at, last_error_code
			FROM mcp_external_integrations WHERE owner_user_id=$1 AND state <> 'revoked'
			ORDER BY display_name LIMIT 100`, auth.userID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]externalMCPIntegrationRecord, 0)
		for rows.Next() {
			var item externalMCPIntegrationRecord
			if err := rows.Scan(&item.ID, &item.ProviderKey, &item.DisplayName, &item.EndpointURL, &item.Transport, &item.AuthMode, &item.State, &item.LastHandshakeAt, &item.LastErrorCode); err != nil {
				return nil, nil, err
			}
			out = append(out, item)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "external_mcp_integrations_list", "", map[string]any{"integration_count": len(out)})
		return nil, out, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "external_mcp_integration_tools_list", Title: "List discovered external MCP tools", Description: "List discovered tool names, descriptions, input schemas and owner-enabled status for an owned external MCP integration. Does not invoke remote tools or reveal credentials. Requires read scope.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in externalMCPIntegrationInput) (*mcp.CallToolResult, []externalMCPToolRecord, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		var owned bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mcp_external_integrations WHERE id=$1 AND owner_user_id=$2 AND state <> 'revoked')`, in.IntegrationID, auth.userID).Scan(&owned); err != nil {
			return nil, nil, err
		}
		if !owned {
			return nil, nil, errors.New("external MCP integration not found")
		}
		rows, err := h.db.QueryContext(ctx, `SELECT tool_name, tool_description, input_schema, enabled, discovered_at
			FROM mcp_external_integration_tools WHERE integration_id=$1 ORDER BY tool_name LIMIT 256`, in.IntegrationID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]externalMCPToolRecord, 0)
		for rows.Next() {
			var item externalMCPToolRecord
			if err := rows.Scan(&item.Name, &item.Description, &item.InputSchema, &item.Enabled, &item.DiscoveredAt); err != nil {
				return nil, nil, err
			}
			out = append(out, item)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "external_mcp_integration_tools_list", "", map[string]any{"integration_id": in.IntegrationID, "tool_count": len(out)})
		return nil, out, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "external_mcp_integration_tool_set_enabled", Title: "Enable or disable an external MCP tool", Description: "Change the owner-controlled allowlist state for one discovered tool on an owned external MCP integration. Requires write scope. This changes policy only and does not invoke the remote tool.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in externalMCPToolPolicyInput) (*mcp.CallToolResult, map[string]any, error) {
		if err := require("write"); err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(in.IntegrationID) == "" || strings.TrimSpace(in.ToolName) == "" {
			return nil, nil, errors.New("integration_id and tool_name are required")
		}
		result, err := h.db.ExecContext(ctx, `UPDATE mcp_external_integration_tools t
			SET enabled=$1
			FROM mcp_external_integrations i
			WHERE t.integration_id=i.id AND i.id=$2 AND i.owner_user_id=$3
			AND i.state='connected' AND t.tool_name=$4`, in.Enabled, in.IntegrationID, auth.userID, in.ToolName)
		if err != nil {
			return nil, nil, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return nil, nil, err
		}
		if count == 0 {
			return nil, nil, errors.New("connected external MCP integration tool not found")
		}
		audit(ctx, "external_mcp_integration_tool_policy_updated", "", map[string]any{"integration_id": in.IntegrationID, "tool_name": in.ToolName, "enabled": in.Enabled})
		return nil, map[string]any{"integration_id": in.IntegrationID, "tool_name": in.ToolName, "enabled": in.Enabled}, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "local_mcp_servers_list", Title: "List local MCP servers", Description: "List owner-configured local MCP server definitions and their server-confirmed runtime states. Does not reveal environment variables or encrypted credentials.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ localMCPServerListInput) (*mcp.CallToolResult, []localMCPServerResponse, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT s.id::text,s.name,s.description,s.target,COALESCE(s.host_id::text,''),s.command,s.working_directory,s.enabled,s.approval_required,COALESCE(rt.state,'stopped'),rt.last_seen_at,s.created_at,s.updated_at
			FROM local_mcp_servers s LEFT JOIN local_mcp_server_runtime rt ON rt.server_id=s.id
			WHERE s.owner_user_id=$1 ORDER BY s.name LIMIT 200`, auth.userID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]localMCPServerResponse, 0)
		for rows.Next() {
			var item localMCPServerResponse
			if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.Target, &item.HostID, &item.Command, &item.WorkingDirectory, &item.Enabled, &item.ApprovalRequired, &item.State, &item.LastSeenAt, &item.CreatedAt, &item.UpdatedAt); err != nil {
				return nil, nil, err
			}
			if item.Target == localmcp.TargetDevice && !mcpTokenHostAllowed(ctx, h.db, auth, item.HostID) {
				continue
			}
			out = append(out, item)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "local_mcp_servers_list", "", map[string]any{"server_count": len(out)})
		return nil, out, nil
	})
	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "local_mcp_server_tools_list", Title: "List local MCP server tools", Description: "List only enabled tools discovered from an owned and enabled local MCP server. Tool invocation is not enabled until its runtime bridge is online.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in localMCPServerToolsInput) (*mcp.CallToolResult, []map[string]any, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		var target localmcp.Target
		var hostID string
		var enabled bool
		if err := h.db.QueryRowContext(ctx, `SELECT target,COALESCE(host_id::text,''),enabled FROM local_mcp_servers WHERE id=$1 AND owner_user_id=$2`, in.ServerID, auth.userID).Scan(&target, &hostID, &enabled); err != nil {
			return nil, nil, errors.New("local MCP server not found")
		}
		if target == localmcp.TargetDevice && !mcpTokenHostAllowed(ctx, h.db, auth, hostID) {
			return nil, nil, errors.New("MCP token is not allowed to access this device")
		}
		if !enabled {
			return nil, nil, errors.New("local MCP server is disabled")
		}
		rows, err := h.db.QueryContext(ctx, `SELECT tool_name,tool_description,input_schema FROM local_mcp_server_tools WHERE server_id=$1 AND enabled=TRUE ORDER BY tool_name LIMIT 100`, in.ServerID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]map[string]any, 0)
		for rows.Next() {
			var name, description string
			var schema []byte
			if err := rows.Scan(&name, &description, &schema); err != nil {
				return nil, nil, err
			}
			var parsed any
			if err := json.Unmarshal(schema, &parsed); err != nil {
				return nil, nil, err
			}
			out = append(out, map[string]any{"name": "local_mcp." + in.ServerID + "." + name, "tool_name": name, "description": description, "input_schema": parsed})
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		audit(ctx, "local_mcp_server_tools_list", "", map[string]any{"server_id": in.ServerID, "tool_count": len(out)})
		return nil, out, nil
	})

	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "local_mcp_tool_call", Title: "Call a local MCP tool", Description: "Invoke one enabled tool on an owner-configured device-local MCP server through its enrolled Agent. Requires exec scope, device grant and per-tool allowlist; configured approvals are enforced. The local process receives only the registered executable, argv and environment.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in localMCPToolCallInput) (*mcp.CallToolResult, map[string]any, error) {
		if err := require("exec"); err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(in.ServerID) == "" || strings.TrimSpace(in.ToolName) == "" || len(in.ToolName) > 256 {
			return nil, nil, errors.New("server_id and tool_name are required")
		}
		var target localmcp.Target
		var hostID, command, workingDirectory, envCiphertext string
		var argsCiphertext string
		var enabled, approvalRequired bool
		err := h.db.QueryRowContext(ctx, `SELECT target,COALESCE(host_id::text,''),command,args_ciphertext,working_directory,environment_ciphertext,enabled,approval_required FROM local_mcp_servers WHERE id=$1 AND owner_user_id=$2`, in.ServerID, auth.userID).Scan(&target, &hostID, &command, &argsCiphertext, &workingDirectory, &envCiphertext, &enabled, &approvalRequired)
		if err != nil {
			return nil, nil, errors.New("local MCP server not found")
		}
		if !enabled {
			return nil, nil, errors.New("local MCP server is disabled")
		}
		if target == localmcp.TargetDevice {
			if !mcpTokenHostAllowed(ctx, h.db, auth, hostID) {
				return nil, nil, errors.New("MCP token is not allowed to access this device")
			}
		} else if target == localmcp.TargetTerminalHost {
			if !hostLocalMCPRunnerConfigured() {
				return nil, nil, errors.New("terminal-host MCP runner is not provisioned")
			}
		} else {
			return nil, nil, errors.New("unsupported local MCP target")
		}
		var allowed bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM local_mcp_server_tools WHERE server_id=$1 AND tool_name=$2 AND enabled=TRUE)`, in.ServerID, in.ToolName).Scan(&allowed); err != nil {
			return nil, nil, err
		}
		if !allowed {
			return nil, nil, errors.New("local MCP tool is not enabled in the server allowlist")
		}
		if target == localmcp.TargetDevice {
			var connectionType string
			var agentOnline bool
			if err := h.db.QueryRowContext(ctx, `SELECT connection_type,COALESCE(agent_last_seen_at>now()-interval '90 seconds',false) FROM hosts WHERE id=$1 AND user_id=$2`, hostID, auth.userID).Scan(&connectionType, &agentOnline); err != nil {
				return nil, nil, errors.New("local MCP device is unavailable")
			}
			if (connectionType != "hybrid" && connectionType != "agent") || !agentOnline {
				return nil, nil, errors.New("local MCP device Agent is offline or not enrolled")
			}
		}
		operationHash := mcpApprovalPayloadHash("local_mcp_tool_call", hostID, struct {
			ServerID, ToolName string
			Arguments          map[string]any
		}{in.ServerID, in.ToolName, in.Arguments})
		if approvalRequired || auth.requireApproval {
			if in.ApprovalID == "" {
				id, e := h.createMCPApproval(ctx, auth, hostID, "local_mcp_tool_call", operationHash, map[string]any{"server_id": in.ServerID, "tool_name": in.ToolName})
				if e != nil {
					return nil, nil, errors.New("could not create local MCP approval request")
				}
				return nil, map[string]any{"status": "approval_required", "approval_id": id}, nil
			}
			if err := h.consumeMCPApproval(ctx, auth, in.ApprovalID, hostID, "local_mcp_tool_call", operationHash); err != nil {
				return nil, nil, err
			}
		}
		started := time.Now()
		var output string
		var taskErr error
		if target == localmcp.TargetDevice {
			payload := map[string]any{"command": command, "args_ciphertext": argsCiphertext, "working_directory": workingDirectory, "environment_ciphertext": envCiphertext, "tool_name": in.ToolName, "arguments": in.Arguments}
			output, taskErr = h.runAgentTask(ctx, hostID, auth.userID, "local_mcp_call", payload, 30*time.Second)
		} else {
			output, taskErr = h.runTerminalHostLocalMCP(ctx, in.ServerID, command, argsCiphertext, workingDirectory, envCiphertext, "tools/call", in.ToolName, in.Arguments)
		}
		duration := time.Since(started).Milliseconds()
		audit(ctx, "local_mcp_tool_call", hostID, map[string]any{"server_id": in.ServerID, "tool_name": in.ToolName, "duration_ms": duration, "success": taskErr == nil, "approval_id": in.ApprovalID})
		if taskErr != nil {
			return nil, nil, taskErr
		}
		var result map[string]any
		if err := json.Unmarshal([]byte(output), &result); err != nil {
			return nil, nil, errors.New("Agent returned an invalid local MCP result")
		}
		return nil, result, nil
	})

	addAuthenticatedMCPTool(server, resourceMetadata, &mcp.Tool{Name: "local_mcp_server_tools_refresh", Title: "Discover local MCP tools", Description: "Connect to an enabled device-local MCP server through its enrolled Agent and refresh its tool catalog. Requires exec scope. Newly discovered tools are disabled until explicitly allowlisted by the owner.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in localMCPServerToolsInput) (*mcp.CallToolResult, map[string]any, error) {
		if err := require("exec"); err != nil {
			return nil, nil, err
		}
		var target localmcp.Target
		var hostID, command, workingDirectory, envCiphertext string
		var argsCiphertext string
		var enabled bool
		err := h.db.QueryRowContext(ctx, `SELECT target,COALESCE(host_id::text,''),command,args_ciphertext,working_directory,environment_ciphertext,enabled FROM local_mcp_servers WHERE id=$1 AND owner_user_id=$2`, in.ServerID, auth.userID).Scan(&target, &hostID, &command, &argsCiphertext, &workingDirectory, &envCiphertext, &enabled)
		if err != nil {
			return nil, nil, errors.New("local MCP server not found")
		}
		if !enabled {
			return nil, nil, errors.New("local MCP server is disabled")
		}
		var output string
		if target == localmcp.TargetDevice {
			if !mcpTokenHostAllowed(ctx, h.db, auth, hostID) {
				return nil, nil, errors.New("MCP token is not allowed to access this device")
			}
			var connectionType string
			var online bool
			if err := h.db.QueryRowContext(ctx, `SELECT connection_type,COALESCE(agent_last_seen_at>now()-interval '90 seconds',false) FROM hosts WHERE id=$1 AND user_id=$2`, hostID, auth.userID).Scan(&connectionType, &online); err != nil || !online || (connectionType != "hybrid" && connectionType != "agent") {
				return nil, nil, errors.New("local MCP device Agent is offline or not enrolled")
			}
			payload := map[string]any{"command": command, "args_ciphertext": argsCiphertext, "working_directory": workingDirectory, "environment_ciphertext": envCiphertext}
			output, err = h.runAgentTask(ctx, hostID, auth.userID, "local_mcp_discover", payload, 30*time.Second)
		} else if target == localmcp.TargetTerminalHost {
			if !hostLocalMCPRunnerConfigured() {
				return nil, nil, errors.New("terminal-host MCP runner is not provisioned")
			}
			output, err = h.runTerminalHostLocalMCP(ctx, in.ServerID, command, argsCiphertext, workingDirectory, envCiphertext, "tools/list", "", nil)
		} else {
			return nil, nil, errors.New("unsupported local MCP target")
		}
		if err != nil {
			return nil, nil, err
		}
		var discovered struct {
			Tools []localMCPDiscoveredTool `json:"tools"`
		}
		if err := json.Unmarshal([]byte(output), &discovered); err != nil {
			return nil, nil, errors.New("Agent returned an invalid local MCP tools catalog")
		}
		if len(discovered.Tools) > 100 {
			return nil, nil, errors.New("local MCP server exposed more than 100 tools")
		}
		if err := h.replaceLocalMCPToolCatalog(ctx, in.ServerID, discovered.Tools); err != nil {
			return nil, nil, errors.New("could not atomically update discovered local MCP tools")
		}
		audit(ctx, "local_mcp_server_tools_refresh", hostID, map[string]any{"server_id": in.ServerID, "discovered_count": len(discovered.Tools)})
		return nil, map[string]any{"server_id": in.ServerID, "discovered_count": len(discovered.Tools), "tools_require_owner_allowlist": true}, nil
	})
	return server
}
func boolPtr(value bool) *bool { return &value }

func secretReferenceIDs(references map[string]string) []string {
	ids := make([]string, 0, len(references))
	for _, reference := range references {
		match := vaultSecretReferencePattern.FindStringSubmatch(reference)
		if len(match) == 2 {
			ids = append(ids, match[1])
		}
	}
	sort.Strings(ids)
	return ids
}
