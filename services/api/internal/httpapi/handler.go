package httpapi

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/hosts"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/keyvault"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/privileged"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/secretbox"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/sshconfig"
	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/terminal"
	"golang.org/x/crypto/ssh"
)

type Handler struct {
	db                *sql.DB
	encryptionKey     []byte
	userEmail         string
	mcpAdminKey       string
	privilegedSigner  *privileged.Signer
	mcpPublicOrigin   string
	appName           string
	sessions          *terminal.Manager
	mcpSessionMu      sync.Mutex
	mcpSessionOwners  map[string]string
	mcpSessionCursors map[string]int64
	mcpTunnelMu       sync.Mutex
	mcpTunnelSessions map[string]string
	mcpJobMu          sync.Mutex
	mcpJobs           map[string]*mcpJob
}

func New() http.Handler { return NewWithDB(nil, nil, "") }

func NewWithDB(db *sql.DB, encryptionKey []byte, userEmail string) http.Handler {
	h := &Handler{db: db, encryptionKey: encryptionKey, userEmail: userEmail, mcpAdminKey: os.Getenv("MCP_ADMIN_KEY"), mcpPublicOrigin: strings.TrimRight(os.Getenv("MCP_PUBLIC_ORIGIN"), "/"), appName: strings.TrimSpace(os.Getenv("APP_NAME")), sessions: terminal.NewManager(os.Getenv("SSH_KNOWN_HOSTS")), mcpSessionOwners: make(map[string]string), mcpSessionCursors: make(map[string]int64), mcpTunnelSessions: make(map[string]string), mcpJobs: make(map[string]*mcpJob)}
	if privateKey, err := privileged.LoadPrivateKeyFile(os.Getenv("PRIVILEGED_SIGNING_PRIVATE_KEY_FILE")); err == nil {
		if signer, err := privileged.NewSigner(os.Getenv("PRIVILEGED_SIGNING_KEY_ID"), privateKey); err == nil {
			h.privilegedSigner = signer
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("POST /agent/v1/enroll", h.enrollAgent)
	mux.HandleFunc("GET /agent/v1/next", h.agentNext)
	mux.HandleFunc("GET /agent/v1/tasks/{id}", h.agentTaskStatus)
	mux.HandleFunc("POST /agent/v1/result", h.agentResult)
	mux.HandleFunc("POST /agent/v1/terminal/{id}/opened", h.agentTerminalOpened)
	mux.HandleFunc("GET /agent/v1/terminal/{id}/next", h.agentTerminalNext)
	mux.HandleFunc("POST /agent/v1/terminal/{id}/output", h.agentTerminalOutput)
	mux.HandleFunc("POST /agent/v1/terminal/{id}/closed", h.agentTerminalClosed)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", h.oauthMetadata)
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", h.oauthResourceMetadata)
	mux.HandleFunc("POST /oauth/register", h.oauthRegister)
	mux.HandleFunc("GET /oauth/authorize", h.oauthAuthorizeHandler)
	mux.HandleFunc("POST /oauth/authorize", h.oauthAuthorizeHandler)
	mux.HandleFunc("POST /oauth/token", h.oauthToken)
	mux.HandleFunc("POST /api/v1/auth/login", h.login)
	mux.HandleFunc("POST /api/v1/auth/register", h.register)
	mux.HandleFunc("GET /api/v1/auth/registration", h.registrationInfo)
	mux.HandleFunc("POST /api/v1/auth/logout", h.logout)
	mux.HandleFunc("GET /api/v1/auth/me", h.authMe)
	mux.HandleFunc("GET /api/v1/settings/email", h.emailSettings)
	mux.HandleFunc("POST /api/v1/settings/email/test", h.sendTestEmail)
	mux.HandleFunc("GET /api/v1", h.info)
	mux.HandleFunc("POST /api/v1/ssh-config/parse", h.parseSSHConfig)
	if db != nil {
		mux.HandleFunc("GET /d/{token}", h.redeemEphemeralDownload)
		mux.HandleFunc("GET /api/v1/hosts", h.listHosts)
		mux.HandleFunc("GET /api/v1/jobs", h.listWebJobs)
		mux.HandleFunc("GET /api/v1/events", h.dashboardEvents)
		mux.HandleFunc("POST /api/v1/jobs", h.startWebJob)
		mux.HandleFunc("GET /api/v1/jobs/{id}", h.getWebJob)
		mux.HandleFunc("POST /api/v1/jobs/{id}/stop", h.stopWebJob)
		mux.HandleFunc("POST /api/v1/agents/enrollments", h.createAgentEnrollment)
		mux.HandleFunc("DELETE /api/v1/agents/{id}", h.revokeAgent)
		mux.HandleFunc("GET /api/v1/ssh-config/export", h.exportSSHConfig)
		mux.HandleFunc("GET /api/v1/oauth/connections", h.listOAuthConnections)
		mux.HandleFunc("DELETE /api/v1/oauth/connections/{clientID}", h.disconnectOAuthConnection)
		mux.HandleFunc("GET /api/v1/mcp/local-servers", h.listLocalMCPServers)
		mux.HandleFunc("POST /api/v1/mcp/local-servers", h.createLocalMCPServer)
		mux.HandleFunc("DELETE /api/v1/mcp/local-servers/{id}", h.deleteLocalMCPServer)
		mux.HandleFunc("POST /api/v1/mcp/local-servers/{id}/enable", h.setLocalMCPServerEnabled)
		mux.HandleFunc("POST /api/v1/mcp/local-servers/{id}/disable", h.setLocalMCPServerEnabled)
		mux.HandleFunc("GET /api/v1/mcp/local-servers/{id}/tools", h.listLocalMCPServerTools)
		mux.HandleFunc("POST /api/v1/mcp/local-servers/{id}/refresh", h.refreshLocalMCPServerTools)
		mux.HandleFunc("PUT /api/v1/mcp/local-servers/{id}/tools/{toolName}", h.setLocalMCPToolEnabled)
		mux.HandleFunc("GET /api/v1/mcp/integrations", h.listExternalMCPIntegrations)
		mux.HandleFunc("POST /api/v1/mcp/integrations", h.createExternalMCPIntegration)
		mux.HandleFunc("DELETE /api/v1/mcp/integrations/{id}", h.deleteExternalMCPIntegration)
		mux.HandleFunc("GET /api/v1/mcp/integrations/{id}/tools", h.listExternalMCPIntegrationTools)
		mux.HandleFunc("POST /api/v1/mcp/integrations/{id}/refresh", h.refreshExternalMCPIntegrationTools)
		mux.HandleFunc("PUT /api/v1/mcp/integrations/{id}/tools/{toolName}", h.setExternalMCPIntegrationToolEnabled)
		mux.HandleFunc("GET /api/v1/mcp/tokens", h.listMCPTokens)
		mux.HandleFunc("POST /api/v1/mcp/tokens", h.createMCPToken)
		mux.HandleFunc("DELETE /api/v1/mcp/tokens/{id}", h.revokeMCPToken)
		mux.HandleFunc("PUT /api/v1/mcp/tokens/{id}/hosts", h.updateMCPTokenHosts)
		mux.HandleFunc("GET /api/v1/mcp/approvals", h.listMCPApprovals)
		mux.HandleFunc("POST /api/v1/mcp/approvals/{id}", h.decideMCPApproval)
		mux.Handle("/mcp", h.mcpEndpoint())
		mux.HandleFunc("GET /api/v1/secrets", h.listSecrets)
		mux.HandleFunc("POST /api/v1/secrets", h.createSecret)
		mux.HandleFunc("PUT /api/v1/secrets/{id}", h.rotateSecret)
		mux.HandleFunc("DELETE /api/v1/secrets/{id}", h.deleteSecret)
		mux.HandleFunc("GET /api/v1/keys", h.listSSHKeys)
		mux.HandleFunc("POST /api/v1/keys", h.createSSHKey)
		mux.HandleFunc("DELETE /api/v1/keys/{id}", h.deleteSSHKey)
		mux.HandleFunc("POST /api/v1/hosts/{id}/keys/{keyID}/install", h.installSSHKey)
		mux.HandleFunc("POST /api/v1/hosts", h.createHost)
		mux.HandleFunc("PUT /api/v1/hosts/{id}/name", h.updateHostName)
		mux.HandleFunc("DELETE /api/v1/hosts/{id}", h.deleteHost)
		mux.HandleFunc("POST /api/v1/hosts/{id}/host-key/probe", h.probeHostKey)
		mux.HandleFunc("PUT /api/v1/hosts/{id}/host-key/trust", h.trustHostKey)
		mux.HandleFunc("DELETE /api/v1/hosts/{id}/host-key", h.untrustHostKey)
		mux.HandleFunc("GET /api/v1/hosts/{id}/diagnostics", h.diagnoseHost)
		mux.HandleFunc("GET /api/v1/hosts/{id}/privileged-policy", h.getPrivilegedPolicy)
		mux.HandleFunc("PUT /api/v1/hosts/{id}/privileged-policy", h.putPrivilegedPolicy)
		mux.HandleFunc("POST /api/v1/hosts/{id}/privileged-approvals", h.createPrivilegedApproval)
		mux.HandleFunc("POST /api/v1/hosts/{id}/privileged-approvals/{approvalID}/envelope", h.issuePrivilegedEnvelope)
		mux.HandleFunc("GET /api/v1/hosts/{id}/privileged-audit", h.listPrivilegedAudit)
		mux.HandleFunc("POST /api/v1/hosts/{id}/docker/action", h.dockerContainerAction)
		mux.HandleFunc("GET /api/v1/hosts/{id}/docker/{resource}/inspect", h.dockerContainerInspect)
		mux.HandleFunc("GET /api/v1/hosts/{id}/docker/{resource}/logs", h.dockerContainerLogs)
		mux.HandleFunc("GET /api/v1/hosts/{id}/monitoring", h.hostMonitoring)
		mux.HandleFunc("GET /api/v1/hosts/{id}/monitoring/history", h.hostMonitoringHistory)
		mux.HandleFunc("GET /api/v1/hosts/{id}/alerts", h.hostResourceAlerts)
		mux.HandleFunc("POST /api/v1/hosts/{id}/files/share-link", h.createEphemeralDownload)
		mux.HandleFunc("GET /api/v1/hosts/{id}/security-events", h.hostSecurityEvents)
		mux.HandleFunc("GET /api/v1/hosts/{id}/files", h.listRemoteFiles)
		mux.HandleFunc("POST /api/v1/hosts/{id}/files/upload", h.uploadRemoteFile)
		mux.HandleFunc("GET /api/v1/hosts/{id}/files/download", h.downloadRemoteFile)
		mux.HandleFunc("GET /api/v1/hosts/{id}/files/edit", h.readRemoteTextFile)
		mux.HandleFunc("PUT /api/v1/hosts/{id}/files/edit", h.saveRemoteTextFile)
		mux.HandleFunc("POST /api/v1/hosts/{id}/files/mkdir", h.makeRemoteDirectory)
		mux.HandleFunc("POST /api/v1/hosts/{id}/files/rename", h.renameRemoteFile)
		mux.HandleFunc("DELETE /api/v1/hosts/{id}/files", h.deleteRemoteFile)
		mux.HandleFunc("GET /api/v1/terminal/sessions", h.listTerminalSessions)
		mux.HandleFunc("POST /api/v1/terminal/sessions", h.createTerminalSession)
		mux.HandleFunc("GET /api/v1/terminal/sessions/{id}/stream", h.terminalStream)
		mux.HandleFunc("POST /api/v1/terminal/sessions/{id}/input", h.terminalInput)
		mux.HandleFunc("POST /api/v1/terminal/sessions/{id}/resize", h.terminalResize)
		mux.HandleFunc("DELETE /api/v1/terminal/sessions/{id}", h.closeTerminalSession)
		mux.HandleFunc("GET /api/v1/terminal/sessions/{id}/tunnels", h.listSessionTunnels)
		mux.HandleFunc("POST /api/v1/terminal/sessions/{id}/tunnels", h.createSessionTunnel)
		mux.HandleFunc("DELETE /api/v1/terminal/sessions/{id}/tunnels/{tunnelID}", h.closeSessionTunnel)
	}
	if db != nil {
		if os.Getenv("MONITORING_COLLECTION_ENABLED") == "true" {
			go h.monitoringCollectorLoop()
		}
		go h.ephemeralDownloadCleanupLoop()
		if err := h.bootstrapAdminPassword(userEmail, os.Getenv("LOCAL_ADMIN_PASSWORD")); err != nil {
			log.Printf("could not initialize local login password: %v", err)
		}
		return securityHeaders(h.webSessionGuard(mux))
	}
	return securityHeaders(mux)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "momken-terminal-api"})
}

func (h *Handler) info(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name": "Momken Terminal API", "version": "0.1.0",
		"modules": []string{"devices", "terminal", "files", "secrets", "environment", "mcp", "oauth"},
	})
}

type webSessionUserIDContextKey struct{}

func (h *Handler) localUserID(ctx context.Context) (string, error) {
	if userID, ok := ctx.Value(webSessionUserIDContextKey{}).(string); ok && userID != "" {
		return userID, nil
	}
	var id string
	err := h.db.QueryRowContext(ctx, "SELECT id::text FROM users WHERE email = $1", h.userEmail).Scan(&id)
	return id, err
}

func (h *Handler) parseSSHConfig(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, sshconfig.MaxConfigBytes+1024)
	var input struct {
		Config string `json:"config"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid SSH config payload")
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}
	entries, err := sshconfig.Parse(input.Config)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

func exportAlias(name, id string, used map[string]bool) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
	}
	alias := strings.Trim(b.String(), "-._")
	if alias == "" {
		alias = "host"
	}
	if len(alias) > 110 {
		alias = alias[:110]
	}
	base := alias
	if used[alias] {
		suffix := strings.ReplaceAll(id, "-", "")
		if len(suffix) > 8 {
			suffix = suffix[:8]
		}
		alias = base + "-" + suffix
		for n := 2; used[alias]; n++ {
			alias = fmt.Sprintf("%s-%s-%d", base, suffix, n)
		}
	}
	used[alias] = true
	return alias
}

func (h *Handler) exportSSHConfig(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT id::text,name,hostname,port,username,COALESCE(jump_host_id::text,''),notes FROM hosts WHERE user_id=$1 ORDER BY name`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not export SSH hosts")
		return
	}
	defer rows.Close()
	type saved struct {
		id     string
		entry  sshconfig.Entry
		parent string
		notes  string
	}
	savedHosts := make([]saved, 0)
	byID := map[string]saved{}
	usedAliases := map[string]bool{}
	for rows.Next() {
		var item saved
		if err := rows.Scan(&item.id, &item.entry.Alias, &item.entry.Hostname, &item.entry.Port, &item.entry.Username, &item.parent, &item.notes); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read SSH hosts")
			return
		}
		item.entry.Alias = exportAlias(item.entry.Alias, item.id, usedAliases)
		savedHosts = append(savedHosts, item)
		byID[item.id] = item
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read SSH hosts")
		return
	}
	entries := make([]sshconfig.Entry, 0, len(savedHosts))
	for _, item := range savedHosts {
		const identityPrefix = "Imported IdentityFile reference: "
		if strings.HasPrefix(item.notes, identityPrefix) {
			item.entry.IdentityFile = strings.TrimSpace(strings.TrimPrefix(item.notes, identityPrefix))
		}
		chain := make([]string, 0, 3)
		seen := map[string]bool{}
		parent := item.parent
		for parent != "" {
			if seen[parent] {
				writeError(w, http.StatusUnprocessableEntity, "saved SSH jump chain contains a cycle")
				return
			}
			seen[parent] = true
			hop, ok := byID[parent]
			if !ok {
				writeError(w, http.StatusUnprocessableEntity, "saved SSH jump host is missing")
				return
			}
			chain = append(chain, hop.entry.Alias)
			parent = hop.parent
			if len(chain) > 3 {
				writeError(w, http.StatusUnprocessableEntity, "saved SSH jump chain exceeds three hops")
				return
			}
		}
		for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
			chain[i], chain[j] = chain[j], chain[i]
		}
		item.entry.ProxyJump = chain
		entries = append(entries, item.entry)
	}
	content, err := sshconfig.Render(entries)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="momken-ssh-config"`)
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, content)
}

func (h *Handler) listHosts(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT id::text, name, hostname, port, username, auth_type, COALESCE(ssh_key_id::text, ''), COALESCE(jump_host_id::text, ''), COALESCE(array_to_json(tags)::text, '[]'), notes, created_at::text, COALESCE(trusted_host_key_fingerprint, ''), connection_type, COALESCE(agent_last_seen_at > now()-interval '90 seconds',false) FROM hosts WHERE user_id = $1 ORDER BY name`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load hosts")
		return
	}
	defer rows.Close()
	result := make([]hosts.Host, 0)
	for rows.Next() {
		var item hosts.Host
		var tagsJSON, connectionType string
		var agentOnline bool
		if err := rows.Scan(&item.ID, &item.Name, &item.Hostname, &item.Port, &item.Username, &item.AuthType, &item.KeyID, &item.JumpHostID, &tagsJSON, &item.Notes, &item.CreatedAt, &item.TrustedHostKeyFingerprint, &connectionType, &agentOnline); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read hosts")
			return
		}
		_ = json.Unmarshal([]byte(tagsJSON), &item.Tags)
		item.ConnectionType = connectionType
		item.AgentOnline = agentOnline
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read hosts")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func validateOwnedJumpSelection(ctx context.Context, db *sql.DB, userID, jumpID string) error {
	seen := map[string]bool{}
	current := jumpID
	for depth := 1; current != ""; depth++ {
		if depth > terminal.MaxJumpHosts {
			return fmt.Errorf("jump chain exceeds the maximum of %d hosts", terminal.MaxJumpHosts)
		}
		if seen[current] {
			return errors.New("jump chain contains a cycle")
		}
		seen[current] = true
		var next sql.NullString
		err := db.QueryRowContext(ctx, `SELECT jump_host_id::text FROM hosts WHERE id=$1 AND user_id=$2`, current, userID).Scan(&next)
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("selected jump host was not found or is not owned by this user")
		}
		if err != nil {
			return errors.New("could not validate selected jump host")
		}
		current = next.String
	}
	return nil
}

func loadOwnedHostConfig(ctx context.Context, db *sql.DB, encryptionKey []byte, userID, hostID string) (terminal.HostConfig, error) {
	var target terminal.HostConfig
	var chain []terminal.HostConfig
	seen := map[string]bool{}
	current := hostID
	for depth := 0; current != ""; depth++ {
		if seen[current] {
			return terminal.HostConfig{}, errors.New("SSH jump chain contains a cycle")
		}
		seen[current] = true
		if depth > terminal.MaxJumpHosts {
			return terminal.HostConfig{}, fmt.Errorf("SSH jump chain exceeds the maximum of %d hosts", terminal.MaxJumpHosts)
		}
		var item terminal.HostConfig
		var encrypted []byte
		var next sql.NullString
		err := db.QueryRowContext(ctx, `SELECT h.id::text,h.hostname,h.port,h.username,h.auth_type,COALESCE(k.private_key_ciphertext,h.credential_ciphertext),h.trusted_host_key,h.jump_host_id::text,h.connection_type,COALESCE(h.agent_last_seen_at>now()-interval '90 seconds',false) FROM hosts h LEFT JOIN ssh_keys k ON k.id=h.ssh_key_id AND k.user_id=h.user_id WHERE h.id=$1 AND h.user_id=$2`, current, userID).Scan(&item.ID, &item.Hostname, &item.Port, &item.Username, &item.AuthType, &encrypted, &item.TrustedHostKey, &next, &item.ConnectionType, &item.AgentOnline)
		if err != nil {
			return terminal.HostConfig{}, err
		}
		if len(encrypted) > 0 {
			item.Credential, err = secretbox.Decrypt(encryptionKey, string(encrypted))
			if err != nil {
				return terminal.HostConfig{}, errors.New("stored SSH credential could not be decrypted")
			}
		} else if item.AuthType != "agent" {
			return terminal.HostConfig{}, errors.New("SSH credentials are missing for a host in the jump chain")
		}
		if depth == 0 {
			target = item
		} else {
			chain = append(chain, item)
		}
		current = next.String
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	target.JumpHosts = chain
	if err := terminal.ValidateJumpChain(target); err != nil {
		return terminal.HostConfig{}, err
	}
	return target, nil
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

	var keyID any
	if input.AuthType == "vault_key" {
		var exists bool
		if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM ssh_keys WHERE id = $1 AND user_id = $2)`, input.KeyID, userID).Scan(&exists); err != nil {
			writeError(w, http.StatusInternalServerError, "could not verify selected SSH key")
			return
		}
		if !exists {
			writeError(w, http.StatusNotFound, "SSH key not found")
			return
		}
		keyID = input.KeyID
	}
	if input.JumpHostID != "" {
		if err := validateOwnedJumpSelection(r.Context(), h.db, userID, input.JumpHostID); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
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
		INSERT INTO hosts (user_id, name, hostname, port, username, auth_type, credential_ciphertext, notes, ssh_key_id, jump_host_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, '')::uuid)
		RETURNING id::text, name, hostname, port, username, auth_type, COALESCE(ssh_key_id::text, ''), COALESCE(jump_host_id::text, ''), COALESCE(array_to_json(tags)::text, '[]'), notes, created_at::text
	`, userID, input.Name, input.Hostname, input.Port, input.Username, input.AuthType, encrypted, strings.TrimSpace(input.Notes), keyID, input.JumpHostID).
		Scan(&item.ID, &item.Name, &item.Hostname, &item.Port, &item.Username, &item.AuthType, &item.KeyID, &item.JumpHostID, &tagsJSON, &item.Notes, &item.CreatedAt)
	if err != nil {
		log.Printf("create host failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not save host")
		return
	}
	_ = json.Unmarshal([]byte(tagsJSON), &item.Tags)
	writeJSON(w, http.StatusCreated, item)
}

type createTerminalInput struct {
	HostID string `json:"host_id"`
	Cols   int    `json:"cols"`
	Rows   int    `json:"rows"`
}

type terminalInput struct {
	Data string `json:"data"`
}

func (h *Handler) createTerminalSession(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 20<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input createTerminalInput
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid terminal session payload")
		return
	}
	if strings.TrimSpace(input.HostID) == "" {
		writeError(w, http.StatusBadRequest, "host_id is required")
		return
	}
	size := terminal.Dimensions{Cols: input.Cols, Rows: input.Rows}
	if input.Cols == 0 && input.Rows == 0 {
		size = terminal.Dimensions{Cols: 120, Rows: 36}
	}
	if err := size.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}

	host, err := loadOwnedHostConfig(r.Context(), h.db, h.encryptionKey, userID, input.HostID)
	if err != nil {
		var status int = http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		if strings.Contains(err.Error(), "jump chain") {
			status = http.StatusUnprocessableEntity
		}
		writeError(w, status, err.Error())
		return
	}

	var sessionID string
	transportType, _ := deviceChannelForHost(host, CapabilityInteractiveTerminal)
	err = h.db.QueryRowContext(r.Context(), `
		INSERT INTO terminal_sessions (user_id, host_id, state, cols, rows, transport_type)
		VALUES ($1, $2, 'connecting', $3, $4, $5)
		RETURNING id::text
	`, userID, input.HostID, size.Cols, size.Rows, transportType).Scan(&sessionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create terminal session")
		return
	}

	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata) VALUES ($1, 'ssh.session.created', 'terminal_session', $2, jsonb_build_object('host_id', $3))`, userID, sessionID, input.HostID)
	if usesAgentChannel(host, CapabilityInteractiveTerminal) {
		_, err = h.runAgentTask(r.Context(), input.HostID, userID, "terminal_open", map[string]any{"session_id": sessionID, "cols": size.Cols, "rows": size.Rows}, 15*time.Second)
		if shouldFallbackToSSH(err) && host.ConnectionType == "hybrid" {
			_, err = h.sessions.Start(r.Context(), sessionID, host, size)
			if err == nil {
				_, _ = h.db.ExecContext(r.Context(), `UPDATE terminal_sessions SET transport_type='ssh' WHERE id=$1`, sessionID)
			}
		} else if err != nil {
			_, _ = h.db.ExecContext(r.Context(), `UPDATE terminal_sessions SET state='failed',ended_at=now() WHERE id=$1`, sessionID)
			writeError(w, http.StatusBadGateway, err.Error())
			return
		} else {
			_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events(user_id,action,resource_type,resource_id) VALUES($1,'ssh.session.connected','terminal_session',$2)`, userID, sessionID)
			writeJSON(w, http.StatusCreated, map[string]any{"id": sessionID, "status": "active", "stream_url": "/api/v1/terminal/sessions/" + sessionID + "/stream"})
			return
		}
		if err != nil {
			_, _ = h.db.ExecContext(r.Context(), `UPDATE terminal_sessions SET state='failed',ended_at=now() WHERE id=$1`, sessionID)
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	active, err := h.sessions.Start(r.Context(), sessionID, host, size)
	if err != nil {
		_, _ = h.db.ExecContext(r.Context(), `UPDATE terminal_sessions SET state = 'failed', ended_at = now() WHERE id = $1`, sessionID)
		_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events (user_id, action, resource_type, resource_id) VALUES ($1, 'ssh.session.failed', 'terminal_session', $2)`, userID, sessionID)
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	_, _ = h.db.ExecContext(r.Context(), `UPDATE terminal_sessions SET state = 'active' WHERE id = $1`, sessionID)
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events (user_id, action, resource_type, resource_id) VALUES ($1, 'ssh.session.connected', 'terminal_session', $2)`, userID, sessionID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         active.ID(),
		"status":     "active",
		"stream_url": "/api/v1/terminal/sessions/" + active.ID() + "/stream",
	})
}

func (h *Handler) listTerminalSessions(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT s.id::text, s.host_id::text, h.name, s.state, s.started_at, s.ended_at
		FROM terminal_sessions s JOIN hosts h ON h.id = s.host_id
		WHERE s.user_id = $1 ORDER BY s.started_at DESC LIMIT 30`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list terminal sessions")
		return
	}
	defer rows.Close()
	type item struct {
		ID        string     `json:"id"`
		HostID    string     `json:"host_id"`
		HostName  string     `json:"host_name"`
		State     string     `json:"state"`
		StartedAt time.Time  `json:"started_at"`
		EndedAt   *time.Time `json:"ended_at,omitempty"`
	}
	items := make([]item, 0)
	for rows.Next() {
		var v item
		if err := rows.Scan(&v.ID, &v.HostID, &v.HostName, &v.State, &v.StartedAt, &v.EndedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read terminal sessions")
			return
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read terminal sessions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": items})
}

func (h *Handler) listSessionTunnels(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !h.ownsTerminalSession(w, r, id) {
		return
	}
	active, ok := h.sessions.Get(id)
	if !ok {
		writeError(w, http.StatusGone, "terminal session is no longer active")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tunnels": active.ListTunnels()})
}

func (h *Handler) createSessionTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !h.ownsTerminalSession(w, r, id) {
		return
	}
	active, ok := h.sessions.Get(id)
	if !ok {
		writeError(w, http.StatusGone, "terminal session is no longer active")
		return
	}
	var cfg terminal.TunnelConfig
	if err := decodeRemoteJSON(w, r, &cfg); err != nil {
		return
	}
	info, err := active.AddTunnel(cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	userID, _ := h.localUserID(r.Context())
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata) VALUES ($1,'ssh.tunnel.created','terminal_session',$2,jsonb_build_object('tunnel_id',$3,'type',$4,'listen_address',$5,'public_bind_approved',$6))`, userID, id, info.ID, info.Type, info.Address, info.AllowPublicBind)
	writeJSON(w, http.StatusCreated, info)
}

func (h *Handler) closeSessionTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !h.ownsTerminalSession(w, r, id) {
		return
	}
	active, ok := h.sessions.Get(id)
	if !ok {
		writeError(w, http.StatusGone, "terminal session is no longer active")
		return
	}
	tunnelID := r.PathValue("tunnelID")
	if !active.CloseTunnel(tunnelID) {
		writeError(w, http.StatusNotFound, "tunnel not found")
		return
	}
	userID, _ := h.localUserID(r.Context())
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata) VALUES ($1,'ssh.tunnel.closed','terminal_session',$2,jsonb_build_object('tunnel_id',$3))`, userID, id, tunnelID)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) terminalStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !h.ownsTerminalSession(w, r, id) {
		return
	}
	active, ok := h.sessions.Get(id)
	if !ok {
		var connectionType, state string
		if err := h.db.QueryRowContext(r.Context(), `SELECT s.transport_type,s.state FROM terminal_sessions s JOIN hosts h ON h.id=s.host_id WHERE s.id=$1`, id).Scan(&connectionType, &state); err != nil || connectionType != "agent" || state != "active" {
			writeError(w, http.StatusGone, "terminal session is no longer active")
			return
		}
		h.streamAgentTerminal(w, r, id)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming is not supported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "retry: 1500\n\n")
	flusher.Flush()

	for {
		select {
		case chunk := <-active.Output():
			if err := writeSSE(w, flusher, map[string]string{"type": "output", "data": string(chunk)}); err != nil {
				return
			}
		case <-active.Done():
			for {
				select {
				case chunk := <-active.Output():
					if err := writeSSE(w, flusher, map[string]string{"type": "output", "data": string(chunk)}); err != nil {
						return
					}
				default:
					_ = writeSSE(w, flusher, map[string]string{"type": "exit"})
					h.markTerminalClosed(id)
					return
				}
			}
		case <-r.Context().Done():
			return
		}
	}
}

func (h *Handler) streamAgentTerminal(w http.ResponseWriter, r *http.Request, id string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, 500, "streaming is not supported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	_, _ = io.WriteString(w, "retry: 1500\n\n")
	flusher.Flush()
	var cursor int64
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			rows, err := h.db.QueryContext(r.Context(), `SELECT id,data FROM agent_terminal_io WHERE session_id=$1 AND direction='output' AND id>$2 ORDER BY id LIMIT 256`, id, cursor)
			if err != nil {
				return
			}
			for rows.Next() {
				var seq int64
				var encoded string
				if rows.Scan(&seq, &encoded) != nil {
					rows.Close()
					return
				}
				cursor = seq
				data, e := base64.StdEncoding.DecodeString(encoded)
				if e == nil {
					if writeSSE(w, flusher, map[string]string{"type": "output", "data": string(data)}) != nil {
						rows.Close()
						return
					}
				}
			}
			rows.Close()
			var state string
			if h.db.QueryRowContext(r.Context(), `SELECT state FROM terminal_sessions WHERE id=$1`, id).Scan(&state) != nil {
				return
			}
			if state == "closed" || state == "failed" {
				_ = writeSSE(w, flusher, map[string]string{"type": "exit"})
				return
			}
		}
	}
}

func (h *Handler) terminalInput(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !h.ownsTerminalSession(w, r, id) {
		return
	}
	active, ok := h.sessions.Get(id)
	if !ok {
		var connectionType, state string
		if err := h.db.QueryRowContext(r.Context(), "SELECT s.transport_type,s.state FROM terminal_sessions s JOIN hosts h ON h.id=s.host_id WHERE s.id=$1", id).Scan(&connectionType, &state); err != nil || connectionType != "agent" || state != "active" {
			writeError(w, http.StatusGone, "terminal session is no longer writable")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 20<<10)
		var input terminalInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.Data) > 16<<10 {
			writeError(w, http.StatusBadRequest, "invalid terminal input")
			return
		}
		_, err := h.db.ExecContext(r.Context(), "INSERT INTO agent_terminal_io(session_id,direction,data) VALUES($1,'input',$2)", id, base64.StdEncoding.EncodeToString([]byte(input.Data)))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not queue terminal input")
			return
		}
		userID, _ := h.localUserID(r.Context())
		metadata := terminal.InputAuditMetadata([]byte(input.Data))
		_, _ = h.db.ExecContext(r.Context(), "INSERT INTO audit_events(user_id,action,resource_type,resource_id,metadata) VALUES($1,'ssh.session.input','terminal_session',$2,jsonb_build_object('input_bytes',$3,'transport','agent'))", userID, id, metadata["input_bytes"])
		w.WriteHeader(http.StatusNoContent)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 20<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input terminalInput
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid terminal input")
		return
	}
	if len(input.Data) > 16<<10 {
		writeError(w, http.StatusRequestEntityTooLarge, "terminal input chunk is too large")
		return
	}
	if err := active.WriteInput([]byte(input.Data)); err != nil {
		writeError(w, http.StatusGone, "terminal session is no longer writable")
		return
	}
	userID, _ := h.localUserID(r.Context())
	metadata := terminal.InputAuditMetadata([]byte(input.Data))
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata) VALUES ($1, 'ssh.session.input', 'terminal_session', $2, jsonb_build_object('input_bytes', $3))`, userID, id, metadata["input_bytes"])
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) terminalResize(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !h.ownsTerminalSession(w, r, id) {
		return
	}
	active, ok := h.sessions.Get(id)
	if !ok {
		var connectionType, state string
		if err := h.db.QueryRowContext(r.Context(), `SELECT s.transport_type,s.state FROM terminal_sessions s JOIN hosts h ON h.id=s.host_id WHERE s.id=$1`, id).Scan(&connectionType, &state); err != nil || connectionType != "agent" || state != "active" {
			writeError(w, http.StatusGone, "terminal session is no longer active")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		var size terminal.Dimensions
		if err := json.NewDecoder(r.Body).Decode(&size); err != nil || size.Validate() != nil {
			writeError(w, http.StatusBadRequest, "invalid terminal dimensions")
			return
		}
		_, err := h.db.ExecContext(r.Context(), `UPDATE terminal_sessions SET cols=$2,rows=$3 WHERE id=$1`, id, size.Cols, size.Rows)
		if err != nil {
			writeError(w, 500, "could not resize terminal session")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var size terminal.Dimensions
	if err := decoder.Decode(&size); err != nil {
		writeError(w, http.StatusBadRequest, "invalid terminal dimensions")
		return
	}
	if err := active.Resize(size); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) closeTerminalSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !h.ownsTerminalSession(w, r, id) {
		return
	}
	h.sessions.Close(id)
	h.markTerminalClosed(id)
	_, _ = h.db.ExecContext(r.Context(), `UPDATE terminal_sessions SET state='closed',ended_at=COALESCE(ended_at,now()) WHERE id=$1`, id)
	userID, _ := h.localUserID(r.Context())
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events (user_id, action, resource_type, resource_id) VALUES ($1, 'ssh.session.closed', 'terminal_session', $2)`, userID, id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ownsTerminalSession(w http.ResponseWriter, r *http.Request, id string) bool {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return false
	}
	var exists bool
	err = h.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM terminal_sessions WHERE id = $1 AND user_id = $2)`, id, userID).Scan(&exists)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify terminal session")
		return false
	}
	if !exists {
		writeError(w, http.StatusNotFound, "terminal session not found")
		return false
	}
	return true
}

func (h *Handler) markTerminalClosed(id string) {
	_, _ = h.db.Exec(`UPDATE terminal_sessions SET state = 'closed', ended_at = COALESCE(ended_at, now()) WHERE id = $1 AND state <> 'closed'`, id)
}

func writeSSE(w io.Writer, flusher http.Flusher, value any) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
		return err
	}
	flusher.Flush()
	return nil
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

func (h *Handler) ownedSSHHost(w http.ResponseWriter, r *http.Request) (terminal.HostConfig, bool) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return terminal.HostConfig{}, false
	}
	host, err := loadOwnedHostConfig(r.Context(), h.db, h.encryptionKey, userID, r.PathValue("id"))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		if strings.Contains(err.Error(), "jump chain") {
			status = http.StatusUnprocessableEntity
		}
		writeError(w, status, err.Error())
		return terminal.HostConfig{}, false
	}
	return host, true
}

func (h *Handler) isAgentHost(ctx context.Context, hostID string) bool {
	var kind string
	if err := h.db.QueryRowContext(ctx, `SELECT connection_type FROM hosts WHERE id=$1`, hostID).Scan(&kind); err != nil {
		return false
	}
	return kind == "agent"
}

func (h *Handler) runAgentFS(ctx context.Context, host terminal.HostConfig, kind string, payload any) (string, error) {
	userID, err := h.localUserID(ctx)
	if err != nil {
		return "", err
	}
	timeout := 55 * time.Second
	if kind == "fs_download" {
		timeout = 5 * time.Minute
	}
	return h.runAgentTask(ctx, host.ID, userID, kind, payload, timeout)
}

func decodeAgentFSOutput(output string, dst any) error {
	if strings.TrimSpace(output) == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(output), dst); err != nil {
		return errors.New("agent returned an invalid filesystem response")
	}
	return nil
}

func (h *Handler) listRemoteFiles(w http.ResponseWriter, r *http.Request) {
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	if h.isAgentHost(r.Context(), host.ID) {
		output, err := h.runAgentFS(r.Context(), host, "fs_list", map[string]any{"path": r.URL.Query().Get("path")})
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		var entries []terminal.FileEntry
		if err := decodeAgentFSOutput(output, &entries); err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"path": r.URL.Query().Get("path"), "entries": entries})
		return
	}
	entries, cleanPath, err := h.sessions.ListFiles(r.Context(), host, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": cleanPath, "entries": entries})
}

type remotePathInput struct {
	Path string `json:"path"`
}
type remoteRenameInput struct {
	OldPath string `json:"old_path"`
	NewPath string `json:"new_path"`
}

func (h *Handler) makeRemoteDirectory(w http.ResponseWriter, r *http.Request) {
	var input remotePathInput
	if err := decodeRemoteJSON(w, r, &input); err != nil {
		return
	}
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	if h.isAgentHost(r.Context(), host.ID) {
		_, err := h.runAgentFS(r.Context(), host, "fs_mkdir", map[string]any{"path": input.Path})
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := h.sessions.MakeDirectory(r.Context(), host, input.Path); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (h *Handler) renameRemoteFile(w http.ResponseWriter, r *http.Request) {
	var input remoteRenameInput
	if err := decodeRemoteJSON(w, r, &input); err != nil {
		return
	}
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	if h.isAgentHost(r.Context(), host.ID) {
		_, err := h.runAgentFS(r.Context(), host, "fs_rename", map[string]any{"path": input.OldPath, "to": input.NewPath})
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := h.sessions.RenameFile(r.Context(), host, input.OldPath, input.NewPath); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (h *Handler) deleteRemoteFile(w http.ResponseWriter, r *http.Request) {
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	if h.isAgentHost(r.Context(), host.ID) {
		_, err := h.runAgentFS(r.Context(), host, "fs_delete", map[string]any{"path": r.URL.Query().Get("path")})
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := h.sessions.DeleteFile(r.Context(), host, r.URL.Query().Get("path")); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (h *Handler) uploadRemoteFile(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAgentUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid upload or file exceeds 200 MiB")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "upload file is required")
		return
	}
	defer file.Close()
	if header.Size > maxAgentUploadBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "file exceeds the 200 MiB upload limit")
		return
	}
	if err := terminal.ValidateRemoteName(path.Base(header.Filename)); err != nil {
		writeError(w, http.StatusBadRequest, "invalid uploaded file name")
		return
	}
	target, err := terminal.JoinRemotePath(r.FormValue("path"), path.Base(header.Filename))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	if h.isAgentHost(r.Context(), host.ID) {
		data, readErr := io.ReadAll(io.LimitReader(file, maxAgentUploadBytes+1))
		if readErr != nil {
			writeError(w, http.StatusBadRequest, "could not read uploaded file")
			return
		}
		if int64(len(data)) > maxAgentUploadBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "file exceeds the 200 MiB Agent upload limit")
			return
		}
		userID, userErr := h.localUserID(r.Context())
		if userErr != nil {
			writeError(w, http.StatusInternalServerError, "local user is not initialized")
			return
		}
		_, err := h.runAgentTask(r.Context(), host.ID, userID, "fs_upload", map[string]any{"path": target, "content_base64": base64.StdEncoding.EncodeToString(data), "max_bytes": maxAgentUploadBytes}, 5*time.Minute)
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		w.WriteHeader(http.StatusCreated)
		return
	}
	if err := h.sessions.UploadFile(r.Context(), host, target, file); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.WriteHeader(http.StatusCreated)
}

type saveTextFileInput struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	Content string `json:"content"`
}

func (h *Handler) readRemoteTextFile(w http.ResponseWriter, r *http.Request) {
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	if h.isAgentHost(r.Context(), host.ID) {
		output, err := h.runAgentFS(r.Context(), host, "fs_read", map[string]any{"path": r.URL.Query().Get("path"), "max_bytes": 2 << 20})
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		var result struct {
			ContentBase64 string `json:"content_base64"`
			SHA256        string `json:"sha256"`
		}
		if err := decodeAgentFSOutput(output, &result); err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		data, err := base64.StdEncoding.DecodeString(result.ContentBase64)
		if err != nil {
			writeError(w, http.StatusBadGateway, "agent returned invalid file content")
			return
		}
		if err := terminal.ValidateEditableText(data); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"content": string(data), "version": result.SHA256, "max_bytes": terminal.MaxEditableFile})
		return
	}
	data, version, err := h.sessions.ReadTextFile(r.Context(), host, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"content": string(data), "version": version, "max_bytes": terminal.MaxEditableFile})
}

func (h *Handler) saveRemoteTextFile(w http.ResponseWriter, r *http.Request) {
	var input saveTextFileInput
	if err := decodeEditorJSON(w, r, &input); err != nil {
		return
	}
	if len(input.Content) > terminal.MaxEditableFile {
		writeError(w, http.StatusRequestEntityTooLarge, "text file exceeds the 2 MiB editor limit")
		return
	}
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	if h.isAgentHost(r.Context(), host.ID) {
		output, err := h.runAgentFS(r.Context(), host, "fs_write", map[string]any{"path": input.Path, "content_base64": base64.StdEncoding.EncodeToString([]byte(input.Content)), "expected_sha256": input.Version, "max_bytes": terminal.MaxEditableFile})
		if err != nil {
			status := http.StatusBadGateway
			if strings.Contains(err.Error(), "changed on the device") {
				status = http.StatusConflict
			}
			writeError(w, status, err.Error())
			return
		}
		var result struct {
			SHA256     string `json:"sha256"`
			BackupPath string `json:"backup_path"`
		}
		if err := decodeAgentFSOutput(output, &result); err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"version": result.SHA256, "backup": result.BackupPath})
		return
	}
	version, backup, err := h.sessions.SaveTextFile(r.Context(), host, input.Path, input.Version, []byte(input.Content))
	if err != nil {
		status := http.StatusBadGateway
		if strings.Contains(err.Error(), "changed on the server") {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"version": version, "backup": backup})
}

func (h *Handler) downloadRemoteFile(w http.ResponseWriter, r *http.Request) {
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	if h.isAgentHost(r.Context(), host.ID) {
		output, err := h.runAgentFS(r.Context(), host, "fs_download", map[string]any{"path": r.URL.Query().Get("path"), "max_bytes": maxAgentDownloadBytes})
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		var result struct {
			ContentBase64 string `json:"content_base64"`
		}
		if err := decodeAgentFSOutput(output, &result); err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		data, err := base64.StdEncoding.DecodeString(result.ContentBase64)
		if err != nil {
			writeError(w, http.StatusBadGateway, "agent returned invalid file content")
			return
		}
		name := path.Base(r.URL.Query().Get("path"))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return
	}
	data, name, err := h.sessions.DownloadFile(r.Context(), host, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
func decodeEditorJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, (4 << 20))
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid editor payload or request too large")
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return errors.New("extra JSON payload")
	}
	return nil
}

func decodeRemoteJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 20<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid file operation payload")
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return errors.New("extra JSON payload")
	}
	return nil
}

type sshKeyInput struct {
	Name       string `json:"name"`
	Mode       string `json:"mode"`
	PrivateKey string `json:"private_key"`
	Passphrase string `json:"passphrase"`
}

type sshKeyRecord struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	KeyType     string `json:"key_type"`
	PublicKey   string `json:"public_key"`
	Fingerprint string `json:"fingerprint"`
	CreatedAt   string `json:"created_at"`
}

func (h *Handler) listSSHKeys(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT id::text, name, key_type, public_key, fingerprint, created_at::text FROM ssh_keys WHERE user_id = $1 ORDER BY created_at DESC`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load SSH keys")
		return
	}
	defer rows.Close()
	items := make([]sshKeyRecord, 0)
	for rows.Next() {
		var item sshKeyRecord
		if err := rows.Scan(&item.ID, &item.Name, &item.KeyType, &item.PublicKey, &item.Fingerprint, &item.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read SSH keys")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read SSH keys")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) createSSHKey(w http.ResponseWriter, r *http.Request) {
	var input sshKeyInput
	if err := decodeRemoteJSON(w, r, &input); err != nil {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 80 {
		writeError(w, http.StatusBadRequest, "key name must be between 1 and 80 characters")
		return
	}
	var generated keyvault.Key
	var err error
	switch input.Mode {
	case "generate":
		if input.PrivateKey != "" || input.Passphrase != "" {
			writeError(w, http.StatusBadRequest, "generated keys do not accept imported key material")
			return
		}
		generated, err = keyvault.Generate(input.Name)
	case "import":
		if len(input.PrivateKey) == 0 || len(input.PrivateKey) > 16<<10 {
			writeError(w, http.StatusBadRequest, "private key is required and must not exceed 16 KiB")
			return
		}
		if len(input.Passphrase) > 1024 {
			writeError(w, http.StatusBadRequest, "passphrase is too long")
			return
		}
		generated, err = keyvault.Import(input.PrivateKey, input.Passphrase, input.Name)
	default:
		writeError(w, http.StatusBadRequest, "mode must be generate or import")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sealed, err := secretbox.Encrypt(h.encryptionKey, generated.PrivateKey)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "private key encryption failed")
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	var item sshKeyRecord
	err = h.db.QueryRowContext(r.Context(), `INSERT INTO ssh_keys (user_id, name, key_type, public_key, fingerprint, private_key_ciphertext) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id::text, name, key_type, public_key, fingerprint, created_at::text`, userID, generated.Name, generated.KeyType, generated.PublicKey, generated.Fingerprint, []byte(sealed)).Scan(&item.ID, &item.Name, &item.KeyType, &item.PublicKey, &item.Fingerprint, &item.CreatedAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "this SSH key is already saved")
			return
		}
		log.Printf("create SSH key failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not save SSH key")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"key": item, "private_key": generated.PrivateKey, "warning": "Copy this private key now. It will not be shown again."})
}

func (h *Handler) deleteSSHKey(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	var inUse bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM hosts WHERE ssh_key_id = $1 AND user_id = $2)`, r.PathValue("id"), userID).Scan(&inUse); err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify SSH key usage")
		return
	}
	if inUse {
		writeError(w, http.StatusConflict, "SSH key is attached to a saved host; change that host authentication method before deleting the key")
		return
	}
	result, err := h.db.ExecContext(r.Context(), `DELETE FROM ssh_keys WHERE id = $1 AND user_id = $2`, r.PathValue("id"), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete SSH key")
		return
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		writeError(w, http.StatusNotFound, "SSH key not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) installSSHKey(w http.ResponseWriter, r *http.Request) {
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	var publicKey, fingerprint string
	err = h.db.QueryRowContext(r.Context(), `SELECT public_key, fingerprint FROM ssh_keys WHERE id = $1 AND user_id = $2`, r.PathValue("keyID"), userID).Scan(&publicKey, &fingerprint)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "SSH key not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load SSH public key")
		return
	}
	added, backupPath, err := h.sessions.InstallAuthorizedKey(r.Context(), host, publicKey)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"installed": added, "already_installed": !added,
		"fingerprint": fingerprint, "backup_path": backupPath,
	})
}

type trustHostKeyInput struct {
	PublicKey   string `json:"public_key"`
	Fingerprint string `json:"fingerprint"`
}

func (h *Handler) probeHostKey(w http.ResponseWriter, r *http.Request) {
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	key, err := h.sessions.ProbeHostKeyVia(r.Context(), host)
	if err != nil {
		writeError(w, http.StatusBadGateway, "could not retrieve SSH host key; verify jump host trust and network access")
		return
	}

	userID, _ := h.localUserID(r.Context())
	_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata) VALUES ($1, 'ssh.host_key.probed', 'host', $2, jsonb_build_object('fingerprint', $3, 'algorithm', $4))`, userID, r.PathValue("id"), terminal.HostKeyFingerprint(key), key.Type())
	writeJSON(w, http.StatusOK, map[string]string{"algorithm": key.Type(), "fingerprint": terminal.HostKeyFingerprint(key), "public_key": base64.StdEncoding.EncodeToString(key.Marshal()), "status": "untrusted"})
}

func (h *Handler) trustHostKey(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var input trustHostKeyInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid host key payload")
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}
	keyBytes, err := base64.StdEncoding.DecodeString(input.PublicKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid public key encoding")
		return
	}
	key, err := ssh.ParsePublicKey(keyBytes)
	if err != nil || terminal.HostKeyFingerprint(key) != input.Fingerprint {
		writeError(w, http.StatusBadRequest, "public key and fingerprint do not match")
		return
	}
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not begin host key update")
		return
	}
	defer tx.Rollback()
	var previous sql.NullString
	err = tx.QueryRowContext(r.Context(), `SELECT trusted_host_key_fingerprint FROM hosts WHERE id = $1 AND user_id = $2 FOR UPDATE`, r.PathValue("id"), userID).Scan(&previous)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "host not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load current host key")
		return
	}
	action := "trusted"
	if previous.Valid && previous.String != input.Fingerprint {
		action = "rotated"
	}
	_, err = tx.ExecContext(r.Context(), `UPDATE hosts SET trusted_host_key = $1, trusted_host_key_fingerprint = $2, host_key_trusted_at = now() WHERE id = $3 AND user_id = $4`, key.Marshal(), input.Fingerprint, r.PathValue("id"), userID)
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO host_key_history (user_id, host_id, action, previous_fingerprint, current_fingerprint) VALUES ($1, $2, $3, $4, $5)`, userID, r.PathValue("id"), action, nullableString(previous), input.Fingerprint)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata) VALUES ($1, $2, 'host', $3, jsonb_build_object('previous_fingerprint', $4::text, 'current_fingerprint', $5::text))`, userID, "ssh.host_key."+action, r.PathValue("id"), nullableString(previous), input.Fingerprint)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not record host key trust change")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not commit host key trust change")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"fingerprint": input.Fingerprint, "status": "trusted", "action": action})
}

func (h *Handler) untrustHostKey(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not begin host key update")
		return
	}
	defer tx.Rollback()
	var previous sql.NullString
	err = tx.QueryRowContext(r.Context(), `SELECT trusted_host_key_fingerprint FROM hosts WHERE id = $1 AND user_id = $2 FOR UPDATE`, r.PathValue("id"), userID).Scan(&previous)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "host not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load current host key")
		return
	}
	_, err = tx.ExecContext(r.Context(), `UPDATE hosts SET trusted_host_key = NULL, trusted_host_key_fingerprint = NULL, host_key_trusted_at = NULL WHERE id = $1 AND user_id = $2`, r.PathValue("id"), userID)
	if err == nil && previous.Valid {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO host_key_history (user_id, host_id, action, previous_fingerprint) VALUES ($1, $2, 'untrusted', $3)`, userID, r.PathValue("id"), previous.String)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata) VALUES ($1, 'ssh.host_key.untrusted', 'host', $2, jsonb_build_object('previous_fingerprint', $3::text))`, userID, r.PathValue("id"), nullableString(previous))
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not record host key trust removal")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not commit host key trust removal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func nullableString(value sql.NullString) any {
	if value.Valid {
		return value.String
	}
	return nil
}

func (h *Handler) diagnoseHost(w http.ResponseWriter, r *http.Request) {
	host, ok := h.ownedSSHHost(w, r)
	if !ok {
		return
	}
	result := h.sessions.Diagnose(r.Context(), host)
	userID, err := h.localUserID(r.Context())
	if err == nil {
		metadata, _ := json.Marshal(result)
		_, _ = h.db.ExecContext(r.Context(), `INSERT INTO audit_events (user_id, action, resource_type, resource_id, metadata) VALUES ($1, 'ssh.connection.diagnosed', 'host', $2, $3::jsonb)`, userID, r.PathValue("id"), string(metadata))
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) hostSecurityEvents(w http.ResponseWriter, r *http.Request) {
	userID, err := h.localUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "local user is not initialized")
		return
	}
	var exists bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM hosts WHERE id = $1 AND user_id = $2)`, r.PathValue("id"), userID).Scan(&exists); err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify host ownership")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "host not found")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id, action, previous_fingerprint, current_fingerprint, created_at FROM (
			SELECT id, action, previous_fingerprint, current_fingerprint, created_at FROM host_key_history WHERE user_id = $1 AND host_id = $2
			UNION ALL
			SELECT id, action, metadata->>'previous_fingerprint', COALESCE(metadata->>'current_fingerprint', metadata->>'fingerprint'), created_at FROM audit_events WHERE user_id = $1 AND resource_type = 'host' AND resource_id = $2::text AND action IN ('ssh.host_key.probed', 'ssh.connection.diagnosed')
		) events ORDER BY created_at DESC LIMIT 50`, userID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load security history")
		return
	}
	defer rows.Close()
	type event struct {
		ID                  int64     `json:"id"`
		Action              string    `json:"action"`
		PreviousFingerprint *string   `json:"previous_fingerprint"`
		CurrentFingerprint  *string   `json:"current_fingerprint"`
		CreatedAt           time.Time `json:"created_at"`
	}
	items := make([]event, 0)
	for rows.Next() {
		var item event
		if err := rows.Scan(&item.ID, &item.Action, &item.PreviousFingerprint, &item.CurrentFingerprint, &item.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read security history")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read security history")
		return
	}
	writeJSON(w, http.StatusOK, items)
}
