package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type oauthRegisterInput struct {
	ClientName              string          `json:"client_name"`
	RedirectURIs            []string        `json:"redirect_uris"`
	TokenEndpointAuthMethod string          `json:"token_endpoint_auth_method"`
	GrantTypes              []string        `json:"grant_types"`
	ResponseTypes           []string        `json:"response_types"`
	ApplicationType         string          `json:"application_type"`
	Scope                   string          `json:"scope"`
	ClientURI               string          `json:"client_uri"`
	LogoURI                 string          `json:"logo_uri"`
	Contacts                []string        `json:"contacts"`
	TOSURI                  string          `json:"tos_uri"`
	PolicyURI               string          `json:"policy_uri"`
	JWKSURI                 string          `json:"jwks_uri"`
	SoftwareID              string          `json:"software_id"`
	SoftwareVersion         string          `json:"software_version"`
	SoftwareStatement       string          `json:"software_statement"`
	JWKS                    json.RawMessage `json:"jwks"`
}
type oauthHostOption struct {
	ID       string
	Name     string
	Hostname string
}
type oauthTokenInput struct {
	GrantType    string `json:"grant_type"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri"`
	ClientID     string `json:"client_id"`
	CodeVerifier string `json:"code_verifier"`
	RefreshToken string `json:"refresh_token"`
	Resource     string `json:"resource"`
}

func randomURLToken(bytes int) (string, error) {
	b := make([]byte, bytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func hashToken(value string) []byte { sum := sha256.Sum256([]byte(value)); return sum[:] }
func (h *Handler) publicOrigin(r *http.Request) string {
	if h.mcpPublicOrigin != "" {
		return h.mcpPublicOrigin
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
func validOAuthRedirect(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	if u.Scheme != "http" {
		return false
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	return strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
}
func validPKCE(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 || challenge == "" {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:]) == challenge
}
func (h *Handler) sessionUser(r *http.Request) (string, error) {
	c, err := r.Cookie("momken_session")
	if err != nil || c.Value == "" {
		return "", errors.New("not authenticated")
	}
	var id string
	err = h.db.QueryRowContext(r.Context(), `SELECT user_id::text FROM web_sessions WHERE id_hash=$1 AND expires_at>now()`, hashToken(c.Value)).Scan(&id)
	return id, err
}
func secureRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

const webSessionLifetime = 30 * 24 * time.Hour

func (h *Handler) setSession(w http.ResponseWriter, r *http.Request, userID string) error {
	token, err := randomURLToken(32)
	if err != nil {
		return err
	}
	expiresAt := time.Now().UTC().Add(webSessionLifetime)
	_, err = h.db.ExecContext(r.Context(), `INSERT INTO web_sessions(id_hash,user_id,expires_at) VALUES($1,$2,$3)`, hashToken(token), userID, expiresAt)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: "momken_session", Value: token, Path: "/", HttpOnly: true, Secure: secureRequest(r), SameSite: http.SameSiteLaxMode, MaxAge: int(webSessionLifetime.Seconds())})
	return nil
}

func registrationPolicyFromEnv() (mode, inviteCode string) {
	mode = strings.ToLower(strings.TrimSpace(os.Getenv("REGISTRATION_MODE")))
	if mode == "" {
		mode = "open"
	}
	switch mode {
	case "open", "invite_only", "closed":
	default:
		mode = "closed"
	}
	return mode, os.Getenv("REGISTRATION_INVITE_CODE")
}

func (h *Handler) registrationInfo(w http.ResponseWriter, _ *http.Request) {
	mode, inviteCode := registrationPolicyFromEnv()
	enabled := mode == "open" || (mode == "invite_only" && strings.TrimSpace(inviteCode) != "")
	writeJSON(w, http.StatusOK, map[string]any{
		"mode": mode, "enabled": enabled, "invite_required": mode == "invite_only",
	})
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	mode, inviteCode := registrationPolicyFromEnv()
	if mode == "closed" {
		writeError(w, http.StatusForbidden, "new account registration is currently closed")
		return
	}
	if mode == "invite_only" && strings.TrimSpace(inviteCode) == "" {
		writeError(w, http.StatusServiceUnavailable, "invitation registration is not configured")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var input struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
		InviteCode  string `json:"invite_code"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid registration details")
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	parsedEmail, emailErr := mail.ParseAddress(email)
	if emailErr != nil || parsedEmail.Address != email || len(email) > 254 {
		writeError(w, http.StatusBadRequest, "enter a valid email address")
		return
	}
	if len(input.Password) < 12 || len(input.Password) > 72 {
		writeError(w, http.StatusBadRequest, "password must be between 12 and 72 bytes")
		return
	}
	displayName := strings.TrimSpace(input.DisplayName)
	if displayName == "" {
		displayName = email
	}
	if len(displayName) > 80 {
		writeError(w, http.StatusBadRequest, "display name must not exceed 80 characters")
		return
	}
	if mode == "invite_only" && subtle.ConstantTimeCompare([]byte(input.InviteCode), []byte(inviteCode)) != 1 {
		writeError(w, http.StatusForbidden, "a valid invitation code is required")
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create account")
		return
	}
	var userID string
	err = h.db.QueryRowContext(r.Context(), "INSERT INTO users(email,display_name,password_hash) VALUES($1,$2,$3) RETURNING id::text", email, displayName, passwordHash).Scan(&userID)
	if err != nil {
		var state interface{ SQLState() string }
		if errors.As(err, &state) && state.SQLState() == "23505" {
			writeError(w, http.StatusConflict, "an account with this email already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not create account")
		return
	}
	if err := h.setSession(w, r, userID); err != nil {
		_, _ = h.db.ExecContext(r.Context(), "DELETE FROM users WHERE id=$1", userID)
		writeError(w, http.StatusInternalServerError, "could not start account session")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"authenticated": true, "email": email, "name": displayName,
	})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		writeError(w, 400, "invalid credentials")
		return
	}
	var id string
	var hash []byte
	err := h.db.QueryRowContext(r.Context(), `SELECT id::text,password_hash FROM users WHERE lower(email)=lower($1)`, strings.TrimSpace(in.Email)).Scan(&id, &hash)
	if err != nil || len(hash) == 0 || bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil {
		writeError(w, 401, "email or password is incorrect")
		return
	}
	if err := h.setSession(w, r, id); err != nil {
		writeError(w, 500, "could not create session")
		return
	}
	writeJSON(w, 200, map[string]any{"authenticated": true, "email": strings.TrimSpace(in.Email)})
}

// sameOriginWebRequest protects cookie-authenticated state changes from CSRF.
// Browser requests must provide an exact Origin or Referer matching the configured public origin.
func (h *Handler) sameOriginWebRequest(r *http.Request) bool {
	if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
		return false
	}
	candidate := r.Header.Get("Origin")
	if candidate == "" {
		candidate = r.Header.Get("Referer")
	}
	if candidate == "" || strings.EqualFold(candidate, "null") {
		return false
	}
	got, err := url.Parse(candidate)
	if err != nil || got.Scheme == "" || got.Host == "" || got.User != nil {
		return false
	}
	if r.Header.Get("Origin") != "" && ((got.Path != "" && got.Path != "/") || got.RawQuery != "" || got.Fragment != "") {
		return false
	}
	want, err := url.Parse(h.publicOrigin(r))
	if err != nil || want.Scheme == "" || want.Host == "" {
		return false
	}
	return strings.EqualFold(got.Scheme, want.Scheme) && strings.EqualFold(got.Host, want.Host)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if !h.sameOriginWebRequest(r) {
		writeError(w, http.StatusForbidden, "cross-origin request rejected")
		return
	}
	if c, err := r.Cookie("momken_session"); err == nil {
		_, _ = h.db.ExecContext(r.Context(), `DELETE FROM web_sessions WHERE id_hash=$1`, hashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: "momken_session", Value: "", Path: "/", HttpOnly: true, Secure: secureRequest(r), SameSite: http.SameSiteLaxMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}
func (h *Handler) authMe(w http.ResponseWriter, r *http.Request) {
	id, err := h.sessionUser(r)
	if err != nil {
		writeError(w, 401, "authentication required")
		return
	}
	var email, name string
	if err := h.db.QueryRowContext(r.Context(), `SELECT email,display_name FROM users WHERE id=$1`, id).Scan(&email, &name); err != nil {
		writeError(w, 401, "authentication required")
		return
	}
	writeJSON(w, 200, map[string]any{"authenticated": true, "email": email, "name": name})
}
func (h *Handler) webSessionGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/v1/") && p != "/api/v1/auth/login" && p != "/api/v1/auth/register" && p != "/api/v1/auth/registration" && p != "/api/v1/auth/logout" && p != "/api/v1/auth/me" {
			userID, err := h.sessionUser(r)
			if err != nil {
				writeError(w, 401, "authentication required")
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), webSessionUserIDContextKey{}, userID))
		}
		next.ServeHTTP(w, r)
	})
}
func (h *Handler) oauthMetadata(w http.ResponseWriter, r *http.Request) {
	origin := h.publicOrigin(r)
	writeJSON(w, 200, map[string]any{"issuer": origin, "authorization_endpoint": origin + "/oauth/authorize", "token_endpoint": origin + "/oauth/token", "registration_endpoint": origin + "/oauth/register", "response_types_supported": []string{"code"}, "grant_types_supported": []string{"authorization_code", "refresh_token"}, "code_challenge_methods_supported": []string{"S256"}, "token_endpoint_auth_methods_supported": []string{"none"}, "scopes_supported": []string{"read", "write", "exec", "offline_access"}, "resource_parameter_supported": true})
}
func (h *Handler) oauthResourceMetadata(w http.ResponseWriter, r *http.Request) {
	origin := h.publicOrigin(r)
	writeJSON(w, 200, map[string]any{"resource": origin + "/mcp", "authorization_servers": []string{origin}, "bearer_methods_supported": []string{"header"}, "scopes_supported": []string{"read", "write", "exec", "offline_access"}})
}
func (h *Handler) oauthRegister(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var in oauthRegisterInput
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || strings.TrimSpace(in.ClientName) == "" || len(in.ClientName) > 100 || len(in.RedirectURIs) == 0 || len(in.RedirectURIs) > 10 {
		writeError(w, 400, "invalid client registration")
		return
	}
	authMethod := in.TokenEndpointAuthMethod
	if authMethod == "" {
		authMethod = "none"
	}
	if authMethod != "none" {
		writeError(w, 400, "only public clients using token_endpoint_auth_method=none are supported")
		return
	}
	grantTypes := in.GrantTypes
	if len(grantTypes) == 0 {
		grantTypes = []string{"authorization_code"}
	}
	for _, grant := range grantTypes {
		if grant != "authorization_code" && grant != "refresh_token" {
			writeError(w, 400, "unsupported OAuth grant type")
			return
		}
	}
	if !containsString(grantTypes, "authorization_code") {
		writeError(w, 400, "authorization_code grant is required")
		return
	}
	responseTypes := in.ResponseTypes
	if len(responseTypes) == 0 {
		responseTypes = []string{"code"}
	}
	if len(responseTypes) != 1 || responseTypes[0] != "code" {
		writeError(w, 400, "only the code response type is supported")
		return
	}
	applicationType := in.ApplicationType
	if applicationType == "" {
		applicationType = "native"
	}
	if applicationType != "native" && applicationType != "web" {
		writeError(w, 400, "application_type must be native or web")
		return
	}
	for _, uri := range in.RedirectURIs {
		if !validOAuthRedirect(uri) {
			writeError(w, 400, "redirect_uri must be HTTPS or localhost loopback")
			return
		}
	}
	id, err := randomURLToken(24)
	if err != nil {
		writeError(w, 500, "could not register client")
		return
	}
	_, err = h.db.ExecContext(r.Context(), `INSERT INTO oauth_clients(client_id,client_name,redirect_uris) VALUES($1,$2,$3)`, id, strings.TrimSpace(in.ClientName), in.RedirectURIs)
	if err != nil {
		writeError(w, 500, "could not register client")
		return
	}
	writeJSON(w, 201, map[string]any{"client_id": id, "client_id_issued_at": time.Now().Unix(), "client_name": in.ClientName, "redirect_uris": in.RedirectURIs, "token_endpoint_auth_method": authMethod, "grant_types": grantTypes, "response_types": responseTypes, "application_type": applicationType})
}
func (h *Handler) oauthAuthorize(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		userID, err := h.sessionUser(r)
		if err != nil {
			http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
			return
		}
		_ = userID
		h.renderOAuthConsent(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	if !h.sameOriginWebRequest(r) {
		writeError(w, http.StatusForbidden, "cross-origin request rejected")
		return
	}
	if _, err := h.sessionUser(r); err != nil {
		writeError(w, 401, "login required")
		return
	}
	if err := r.ParseForm(); err != nil {
		writeError(w, 400, "invalid authorization request")
		return
	}
	clientID := r.Form.Get("client_id")
	redirectURI := r.Form.Get("redirect_uri")
	challenge := r.Form.Get("code_challenge")
	resource := r.Form.Get("resource")
	state := r.Form.Get("state")
	if !validOAuthScopes(r.Form.Get("scope")) {
		writeError(w, 400, "unsupported OAuth scope")
		return
	}
	if resource != h.publicOrigin(r)+"/mcp" {
		writeError(w, 400, "resource must identify this MCP server")
		return
	}
	if r.Form.Get("approve") != "yes" {
		writeError(w, 403, "authorization denied")
		return
	}
	var userID string
	var urisJSON string
	err := h.db.QueryRowContext(r.Context(), `SELECT array_to_json(c.redirect_uris)::text,u.id::text FROM oauth_clients c CROSS JOIN users u WHERE c.client_id=$1 AND u.id=(SELECT user_id FROM web_sessions WHERE id_hash=$2 AND expires_at>now())`, clientID, func() []byte {
		c, _ := r.Cookie("momken_session")
		if c == nil {
			return nil
		}
		return hashToken(c.Value)
	}()).Scan(&urisJSON, &userID)
	var uris []string
	if json.Unmarshal([]byte(urisJSON), &uris) != nil {
		uris = nil
	}
	if err != nil || !containsString(uris, redirectURI) || challenge == "" || len(challenge) > 128 {
		writeError(w, 400, "invalid OAuth client or redirect URI")
		return
	}
	hostIDs := r.Form["host_ids"]
	if len(hostIDs) == 0 || len(hostIDs) > 100 {
		writeError(w, 400, "select at least one device and no more than 100")
		return
	}
	seenHosts := map[string]bool{}
	for _, id := range hostIDs {
		if id == "" || seenHosts[id] {
			writeError(w, 400, "device selection contains invalid or duplicate IDs")
			return
		}
		seenHosts[id] = true
	}
	var ownedCount int
	if err := h.db.QueryRowContext(r.Context(), `SELECT count(*) FROM hosts WHERE user_id=$1 AND id=ANY($2::uuid[])`, userID, hostIDs).Scan(&ownedCount); err != nil || ownedCount != len(hostIDs) {
		writeError(w, 400, "one or more selected devices are not owned by this account")
		return
	}
	code, err := randomURLToken(32)
	if err != nil {
		writeError(w, 500, "could not issue code")
		return
	}
	scopes := normalizeOAuthScope(r.Form.Get("scope"))
	_, err = h.db.ExecContext(r.Context(), `INSERT INTO oauth_authorization_codes(code_hash,client_id,user_id,redirect_uri,code_challenge,scopes,resource_uri,host_ids,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,now()+interval '2 minutes')`, hashToken(code), clientID, userID, redirectURI, challenge, scopes, resource, hostIDs)
	if err != nil {
		writeError(w, 500, "could not issue code")
		return
	}
	dest, _ := url.Parse(redirectURI)
	q := dest.Query()
	q.Set("code", code)
	if state != "" {
		q.Set("state", state)
	}
	dest.RawQuery = q.Encode()
	http.Redirect(w, r, dest.String(), http.StatusFound)
}
func (h *Handler) renderOAuthConsent(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	clientID, redirectURI, challenge := q.Get("client_id"), q.Get("redirect_uri"), q.Get("code_challenge")
	resource := q.Get("resource")
	if resource != h.publicOrigin(r)+"/mcp" {
		writeError(w, 400, "resource must identify this MCP server")
		return
	}
	if q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || !validOAuthRedirect(redirectURI) || challenge == "" || !validOAuthScopes(q.Get("scope")) {
		writeError(w, 400, "OAuth authorization code with PKCE S256 is required")
		return
	}
	var name string
	var urisJSON string
	if err := h.db.QueryRowContext(r.Context(), `SELECT client_name,array_to_json(redirect_uris)::text FROM oauth_clients WHERE client_id=$1`, clientID).Scan(&name, &urisJSON); err != nil {
		writeError(w, 400, "unknown OAuth client or redirect URI")
		return
	}
	var uris []string
	if json.Unmarshal([]byte(urisJSON), &uris) != nil || !containsString(uris, redirectURI) {
		writeError(w, 400, "unknown OAuth client or redirect URI")
		return
	}
	userID, err := h.sessionUser(r)
	if err != nil {
		writeError(w, 401, "login required")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT id::text,name,hostname FROM hosts WHERE user_id=$1 ORDER BY name`, userID)
	if err != nil {
		writeError(w, 500, "could not load your devices")
		return
	}
	hosts := []oauthHostOption{}
	for rows.Next() {
		var item oauthHostOption
		if err := rows.Scan(&item.ID, &item.Name, &item.Hostname); err != nil {
			rows.Close()
			writeError(w, 500, "could not load your devices")
			return
		}
		hosts = append(hosts, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, 500, "could not load your devices")
		return
	}
	rows.Close()
	if len(hosts) == 0 {
		writeError(w, 400, "add an SSH device before connecting an AI agent")
		return
	}
	tmpl := template.Must(template.New("consent").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Connect to Momken Terminal</title><body style="font:16px system-ui;max-width:520px;margin:12vh auto;padding:24px;background:#111;color:#eee;border-radius:18px"><h1>Connect AI agent</h1><p><b>{{.Name}}</b> requests access to your Momken Terminal devices.</p><p>Requested access: {{.Scope}}</p><p>Choose which devices this agent can access:</p><form method="post" action="/oauth/authorize"><fieldset style="border:1px solid #555;padding:12px;border-radius:10px">{{range .Hosts}}<label style="display:block;padding:6px"><input type="checkbox" name="host_ids" value="{{.ID}}" checked> {{.Name}} <small>({{.Hostname}})</small></label>{{end}}</fieldset><input type="hidden" name="client_id" value="{{.ClientID}}"><input type="hidden" name="redirect_uri" value="{{.RedirectURI}}"><input type="hidden" name="code_challenge" value="{{.Challenge}}"><input type="hidden" name="resource" value="{{.Resource}}"><input type="hidden" name="state" value="{{.State}}"><input type="hidden" name="scope" value="{{.Scope}}"><button name="approve" value="yes" style="padding:12px 20px">Approve connection</button></form></body></html>`))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = tmpl.Execute(w, map[string]any{"Name": name, "ClientID": clientID, "RedirectURI": redirectURI, "Challenge": challenge, "Resource": resource, "State": q.Get("state"), "Scope": strings.Join(normalizeOAuthScope(q.Get("scope")), " "), "Hosts": hosts})
}
func validOAuthScopes(raw string) bool {
	for _, scope := range strings.Fields(raw) {
		switch scope {
		case "read", "write", "exec", "offline_access":
		default:
			return false
		}
	}
	return true
}

func normalizeOAuthScope(raw string) []string {
	requested := map[string]bool{}
	for _, scope := range strings.Fields(raw) {
		requested[scope] = true
	}
	if len(requested) == 0 {
		requested["read"] = true
	}
	// Keep OAuth-only refresh permission separate from MCP tool capabilities.
	result := make([]string, 0, 4)
	for _, scope := range []string{"read", "write", "exec", "offline_access"} {
		if requested[scope] {
			result = append(result, scope)
		}
	}
	return result
}
func containsString(items []string, v string) bool {
	for _, x := range items {
		if x == v {
			return true
		}
	}
	return false
}
func oauthMCPScopes(scopes []string) ([]string, error) {
	// offline_access controls refresh-token issuance; it is not an MCP tool scope.
	mcpScopes := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		if scope != "offline_access" {
			mcpScopes = append(mcpScopes, scope)
		}
	}
	if len(mcpScopes) == 0 {
		return []string{}, nil
	}
	return normalizeMCPScopes(mcpScopes)
}

func writeOAuthTokenError(w http.ResponseWriter, status int, code, description string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "error_description": description})
}

func (h *Handler) issueOAuthTokens(ctx context.Context, tx *sql.Tx, userID, clientID, familyID, resource string, scopes, hostIDs []string) (string, string, error) {
	mcpScopes, err := oauthMCPScopes(scopes)
	if err != nil {
		return "", "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO oauth_user_grants(family_id,user_id,client_id,scopes,host_ids) VALUES($1,$2,$3,$4,$5) ON CONFLICT (family_id) DO NOTHING`, familyID, userID, clientID, scopes, hostIDs); err != nil {
		return "", "", err
	}
	accessRandom, err := randomURLToken(32)
	if err != nil {
		return "", "", err
	}
	accessToken := "mcp_" + accessRandom
	name := "OAuth client " + clientID[:min(8, len(clientID))]
	var tokenID string
	err = tx.QueryRowContext(ctx, `INSERT INTO mcp_tokens(user_id,name,token_hash,scopes,host_restrictions_enabled,path_restrictions_enabled,command_restrictions_enabled,require_approval,expires_at,oauth_family_id,oauth_client_id) VALUES($1,$2,$3,$4,TRUE,FALSE,FALSE,FALSE,now()+interval '1 hour',$5,$6) RETURNING id::text`, userID, name, hashToken(accessToken), mcpScopes, familyID, clientID).Scan(&tokenID)
	if err != nil {
		return "", "", err
	}
	for _, hostID := range hostIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO mcp_token_hosts(token_id,host_id) VALUES($1,$2)`, tokenID, hostID); err != nil {
			return "", "", err
		}
	}
	// Refresh credentials are only issued when the user explicitly granted
	// offline_access. The scope is retained across rotations, so this remains
	// true for the lifetime of the authorization family.
	if !containsString(scopes, "offline_access") {
		return accessToken, "", nil
	}
	refreshToken, err := randomURLToken(32)
	if err != nil {
		return "", "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO oauth_refresh_tokens(token_hash,family_id,client_id,user_id,scopes,resource_uri,host_ids,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,now()+interval '30 days')`, hashToken(refreshToken), familyID, clientID, userID, scopes, resource, hostIDs)
	if err != nil {
		return "", "", err
	}
	return accessToken, refreshToken, nil
}

func (h *Handler) oauthToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		writeOAuthTokenError(w, 400, "invalid_request", "invalid token request")
		return
	}
	var in oauthTokenInput
	in.GrantType = r.Form.Get("grant_type")
	in.Code = r.Form.Get("code")
	in.RedirectURI = r.Form.Get("redirect_uri")
	in.ClientID = r.Form.Get("client_id")
	in.CodeVerifier = r.Form.Get("code_verifier")
	in.RefreshToken = r.Form.Get("refresh_token")
	in.Resource = r.Form.Get("resource")
	if in.ClientID == "" {
		writeOAuthTokenError(w, 400, "invalid_client", "client_id is required")
		return
	}

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeOAuthTokenError(w, 500, "server_error", "could not begin token exchange")
		return
	}
	defer tx.Rollback()

	var userID, resource, hostIDsJSON, scopesJSON, familyID string
	var hostIDs []string
	var scopes []string
	switch in.GrantType {
	case "authorization_code":
		if in.Code == "" || in.RedirectURI == "" || len(in.CodeVerifier) < 43 || len(in.CodeVerifier) > 128 {
			writeOAuthTokenError(w, 400, "invalid_grant", "invalid authorization code grant")
			return
		}
		var redirectURI, challenge string
		err = tx.QueryRowContext(r.Context(), `SELECT user_id::text,redirect_uri,code_challenge,array_to_json(scopes)::text,resource_uri,array_to_json(host_ids)::text FROM oauth_authorization_codes WHERE code_hash=$1 AND client_id=$2 AND redirect_uri=$3 AND used_at IS NULL AND expires_at>now() FOR UPDATE`, hashToken(in.Code), in.ClientID, in.RedirectURI).Scan(&userID, &redirectURI, &challenge, &scopesJSON, &resource, &hostIDsJSON)
		if err != nil || in.Resource == "" || in.Resource != resource || !validPKCE(in.CodeVerifier, challenge) {
			writeOAuthTokenError(w, 400, "invalid_grant", "authorization code is invalid, expired or PKCE verification failed")
			return
		}
		if json.Unmarshal([]byte(scopesJSON), &scopes) != nil || json.Unmarshal([]byte(hostIDsJSON), &hostIDs) != nil || len(hostIDs) == 0 {
			writeOAuthTokenError(w, 400, "invalid_grant", "authorization code has invalid grants")
			return
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE oauth_authorization_codes SET used_at=now() WHERE code_hash=$1 AND used_at IS NULL`, hashToken(in.Code)); err != nil {
			writeOAuthTokenError(w, 500, "server_error", "could not consume authorization code")
			return
		}
		if err := tx.QueryRowContext(r.Context(), `SELECT gen_random_uuid()::text`).Scan(&familyID); err != nil {
			writeOAuthTokenError(w, 500, "server_error", "could not create token family")
			return
		}
	case "refresh_token":
		if in.RefreshToken == "" {
			writeOAuthTokenError(w, 400, "invalid_grant", "refresh_token is required")
			return
		}
		var expiresAt time.Time
		var usedAt, revokedAt sql.NullTime
		err = tx.QueryRowContext(r.Context(), `SELECT family_id::text,user_id::text,array_to_json(scopes)::text,resource_uri,array_to_json(host_ids)::text,expires_at,used_at,revoked_at FROM oauth_refresh_tokens WHERE token_hash=$1 AND client_id=$2 FOR UPDATE`, hashToken(in.RefreshToken), in.ClientID).Scan(&familyID, &userID, &scopesJSON, &resource, &hostIDsJSON, &expiresAt, &usedAt, &revokedAt)
		if err != nil {
			writeOAuthTokenError(w, 400, "invalid_grant", "refresh token is invalid or expired")
			return
		}
		if usedAt.Valid {
			_, _ = tx.ExecContext(r.Context(), `UPDATE oauth_refresh_tokens SET revoked_at=COALESCE(revoked_at,now()) WHERE family_id=$1`, familyID)
			_, _ = tx.ExecContext(r.Context(), `UPDATE mcp_tokens SET revoked_at=COALESCE(revoked_at,now()) WHERE oauth_family_id=$1`, familyID)
			if err := tx.Commit(); err != nil {
				writeOAuthTokenError(w, 500, "server_error", "could not revoke reused token family")
				return
			}
			writeOAuthTokenError(w, 400, "invalid_grant", "refresh token reuse detected; authorization must be repeated")
			return
		}
		if revokedAt.Valid || !expiresAt.After(time.Now()) || in.Resource == "" || in.Resource != resource {
			writeOAuthTokenError(w, 400, "invalid_grant", "refresh token is revoked, expired or bound to another resource")
			return
		}
		if json.Unmarshal([]byte(scopesJSON), &scopes) != nil || json.Unmarshal([]byte(hostIDsJSON), &hostIDs) != nil || len(hostIDs) == 0 {
			writeOAuthTokenError(w, 400, "invalid_grant", "refresh token has invalid grants")
			return
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE oauth_refresh_tokens SET used_at=now() WHERE token_hash=$1 AND used_at IS NULL`, hashToken(in.RefreshToken)); err != nil {
			writeOAuthTokenError(w, 500, "server_error", "could not rotate refresh token")
			return
		}
	default:
		writeOAuthTokenError(w, 400, "unsupported_grant_type", "grant_type must be authorization_code or refresh_token")
		return
	}

	// Reject stale device grants before issuing or rotating credentials.
	var validHostCount int
	if err := tx.QueryRowContext(r.Context(), `SELECT count(*) FROM hosts WHERE user_id=$1 AND id=ANY($2::uuid[])`, userID, hostIDs).Scan(&validHostCount); err != nil {
		writeOAuthTokenError(w, 500, "server_error", "could not validate device grants")
		return
	}
	if validHostCount != len(hostIDs) {
		if in.GrantType == "refresh_token" {
			_, _ = tx.ExecContext(r.Context(), `UPDATE oauth_refresh_tokens SET revoked_at=COALESCE(revoked_at,now()) WHERE family_id=$1`, familyID)
			_, _ = tx.ExecContext(r.Context(), `UPDATE mcp_tokens SET revoked_at=COALESCE(revoked_at,now()) WHERE oauth_family_id=$1`, familyID)
		}
		if err := tx.Commit(); err != nil {
			writeOAuthTokenError(w, 500, "server_error", "could not finalize invalid device grant")
			return
		}
		writeOAuthTokenError(w, 400, "invalid_grant", "one or more authorized devices no longer exist; authorization must be repeated")
		return
	}
	accessToken, refreshToken, err := h.issueOAuthTokens(r.Context(), tx, userID, in.ClientID, familyID, resource, scopes, hostIDs)
	if err != nil {
		writeOAuthTokenError(w, 500, "server_error", "could not issue OAuth tokens")
		return
	}
	if err := tx.Commit(); err != nil {
		writeOAuthTokenError(w, 500, "server_error", "could not finalize OAuth token exchange")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	response := map[string]any{"access_token": accessToken, "token_type": "Bearer", "expires_in": 3600, "scope": strings.Join(scopes, " "), "resource": resource}
	if refreshToken != "" {
		response["refresh_token"] = refreshToken
		response["refresh_token_expires_in"] = 30 * 24 * 3600
	}
	writeJSON(w, 200, response)
}

func (h *Handler) bootstrapAdminPassword(email, password string) error {
	if password == "" {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = h.db.Exec(`UPDATE users SET password_hash=$1 WHERE lower(email)=lower($2) AND password_hash IS NULL`, hash, email)
	return err
}
func (h *Handler) oauthAuthorizeHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		h.oauthAuthorize(w, r)
		return
	}
	h.oauthAuthorize(w, r)
}
