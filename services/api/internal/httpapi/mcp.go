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
	"strings"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type mcpAuth struct {
	userID string
	scopes []string
}
type mcpAuthContextKey struct{}
type mcpTokenCreateInput struct {
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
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
	ID         string `json:"id"`
	Name       string `json:"name"`
	Hostname   string `json:"hostname"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	JumpHostID string `json:"jump_host_id,omitempty"`
}
type mcpHostInput struct {
	HostID string `json:"host_id" jsonschema:"ID from list_devices"`
}
type mcpFilesInput struct {
	HostID string `json:"host_id" jsonschema:"ID from list_devices"`
	Path   string `json:"path,omitempty" jsonschema:"Remote POSIX directory path"`
}
type mcpFileInput struct {
	HostID string `json:"host_id" jsonschema:"ID from list_devices"`
	Path   string `json:"path" jsonschema:"Remote POSIX file path"`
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
func hasMCPScope(scopes []string, required string) bool {
	for _, scope := range scopes {
		if scope == required {
			return true
		}
	}
	return false
}

func (h *Handler) requireMCPAdmin(w http.ResponseWriter, r *http.Request) bool {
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
	err = h.db.QueryRowContext(r.Context(), `INSERT INTO mcp_tokens(user_id,name,token_hash,scopes) VALUES($1,$2,$3,$4) RETURNING id::text,name,array_to_json(scopes)::text,created_at`, userID, input.Name, hash[:], scopes).Scan(&item.ID, &item.Name, &scopesJSON, &item.CreatedAt)
	if err != nil {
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
			w.Header().Set("WWW-Authenticate", `Bearer realm="Momken Terminal MCP"`)
			writeError(w, http.StatusUnauthorized, "valid MCP bearer token required")
			return
		}
		hash := sha256.Sum256([]byte(token))
		var auth mcpAuth
		var scopesJSON string
		err := h.db.QueryRowContext(r.Context(), `SELECT user_id::text,array_to_json(scopes)::text FROM mcp_tokens WHERE token_hash=$1 AND revoked_at IS NULL`, hash[:]).Scan(&auth.userID, &scopesJSON)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "invalid or revoked MCP token")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "MCP authentication failed")
			return
		}
		_ = json.Unmarshal([]byte(scopesJSON), &auth.scopes)
		_, _ = h.db.ExecContext(r.Context(), `UPDATE mcp_tokens SET last_used_at=now() WHERE token_hash=$1 AND revoked_at IS NULL`, hash[:])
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
	server := mcp.NewServer(&mcp.Implementation{Name: "momken-terminal", Title: "Momken Terminal", Description: "Operate user-owned SSH devices through audited, scope-limited tools.", Version: "0.3.0"}, &mcp.ServerOptions{Instructions: "Only operate on devices returned by list_devices. SSH host-key verification is mandatory. read scope allows listing, diagnostics and reading files; write scope allows writing text files with a required SHA-256 version; exec scope allows remote shell commands. Never request or expose credentials or private keys. Commands run on the selected remote device, have a 60-second maximum and 64 KiB output limit."})
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)}
	destructive := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(true)}
	require := func(scope string) error {
		if !hasMCPScope(auth.scopes, scope) {
			return fmt.Errorf("MCP token requires the %q scope", scope)
		}
		return nil
	}
	load := func(ctx context.Context, id string) (terminal.HostConfig, error) {
		if strings.TrimSpace(id) == "" {
			return terminal.HostConfig{}, errors.New("host_id is required")
		}
		return loadOwnedHostConfig(ctx, h.db, h.encryptionKey, auth.userID, id)
	}
	audit := func(ctx context.Context, tool, hostID string, metadata map[string]any) {
		metadata["tool"] = tool
		data, _ := json.Marshal(metadata)
		_, _ = h.db.ExecContext(ctx, `INSERT INTO audit_events(user_id,actor_type,action,resource_type,resource_id,metadata) VALUES($1,'mcp','mcp.tool.called','host',NULLIF($2,''),$3::jsonb)`, auth.userID, hostID, string(data))
	}

	mcp.AddTool(server, &mcp.Tool{Name: "list_devices", Title: "List SSH devices", Description: "List SSH devices owned by this account. Credentials and private keys are never returned.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []MCPDevice, error) {
		if err := require("read"); err != nil {
			return nil, nil, err
		}
		rows, err := h.db.QueryContext(ctx, `SELECT id::text,name,hostname,port,username,COALESCE(jump_host_id::text,'') FROM hosts WHERE user_id=$1 ORDER BY name`, auth.userID)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		out := make([]MCPDevice, 0)
		for rows.Next() {
			var item MCPDevice
			if err := rows.Scan(&item.ID, &item.Name, &item.Hostname, &item.Port, &item.Username, &item.JumpHostID); err != nil {
				return nil, nil, err
			}
			out = append(out, item)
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
	mcp.AddTool(server, &mcp.Tool{Name: "list_files", Title: "List device files", Description: "List a remote directory using verified SFTP.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFilesInput) (*mcp.CallToolResult, mcpFileListOutput, error) {
		if err := require("read"); err != nil {
			return nil, mcpFileListOutput{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpFileListOutput{}, err
		}
		entries, clean, err := h.sessions.ListFiles(ctx, host, in.Path)
		if err != nil {
			return nil, mcpFileListOutput{}, err
		}
		audit(ctx, "list_files", in.HostID, map[string]any{"path": clean, "entry_count": len(entries)})
		return nil, mcpFileListOutput{Path: clean, Entries: entries}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "read_file", Title: "Read remote text file", Description: "Read a UTF-8 text file up to 2 MiB over verified SFTP. Returns SHA-256 for safe optimistic writes.", Annotations: readOnly}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFileInput) (*mcp.CallToolResult, mcpFileOutput, error) {
		if err := require("read"); err != nil {
			return nil, mcpFileOutput{}, err
		}
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpFileOutput{}, err
		}
		data, hash, err := h.sessions.ReadTextFile(ctx, host, in.Path)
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
		host, err := load(ctx, in.HostID)
		if err != nil {
			return nil, mcpWriteOutput{}, err
		}
		hash, backup, err := h.sessions.SaveTextFile(ctx, host, in.Path, in.ExpectedSHA256, []byte(in.Content))
		if err != nil {
			return nil, mcpWriteOutput{}, err
		}
		audit(ctx, "write_file", in.HostID, map[string]any{"path": in.Path, "bytes": len(in.Content), "sha256": hash, "backup_path": backup})
		return nil, mcpWriteOutput{SHA256: hash, BackupPath: backup}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "run_command", Title: "Run remote command", Description: "Execute a shell command on the selected SSH device. Requires exec scope. Maximum 16 KiB command, 60 seconds execution and 64 KiB combined output. This runs on the remote device. Command text is never written to audit logs.", Annotations: destructive}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpCommandInput) (*mcp.CallToolResult, mcpCommandOutput, error) {
		if err := require("exec"); err != nil {
			return nil, mcpCommandOutput{}, err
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
		start := time.Now()
		output, code, truncated, err := h.sessions.RunCommand(ctx, host, in.Command, timeout)
		duration := time.Since(start).Milliseconds()
		commandHash := sha256.Sum256([]byte(in.Command))
		audit(ctx, "run_command", in.HostID, map[string]any{"command_sha256": hex.EncodeToString(commandHash[:]), "exit_code": code, "output_bytes": len(output), "duration_ms": duration, "truncated": truncated})
		if err != nil {
			return nil, mcpCommandOutput{}, err
		}
		return nil, mcpCommandOutput{Output: output, ExitCode: code, Truncated: truncated, DurationMS: duration}, nil
	})
	return server
}
func boolPtr(value bool) *bool { return &value }
