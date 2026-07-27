package backend

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const mcpKeychainPrefix = "stock-analysis-desktop.mcp."

var mcpReadOperations = map[string]bool{
	"search": true, "quotes": true, "kline": true, "fundamentals": true,
	"money_flow": true, "news": true, "announcements": true,
}

type MCPProvider struct {
	ID                    string   `json:"id"`
	Name                  string   `json:"name"`
	MCPURL                string   `json:"mcpUrl"`
	OAuthIssuer           string   `json:"oauthIssuer"`
	AuthorizationEndpoint string   `json:"authorizationEndpoint,omitempty"`
	TokenEndpoint         string   `json:"tokenEndpoint,omitempty"`
	RegistrationEndpoint  string   `json:"registrationEndpoint,omitempty"`
	Scope                 string   `json:"scope"`
	Enabled               bool     `json:"enabled"`
	Connected             bool     `json:"connected"`
	ConnectedAt           string   `json:"connectedAt,omitempty"`
	TokenExpiresAt        string   `json:"tokenExpiresAt,omitempty"`
	LastStatus            string   `json:"lastStatus"`
	LastError             string   `json:"lastError,omitempty"`
	Capabilities          []string `json:"capabilities"`
	ReadOnly              bool     `json:"readOnly"`
	UpdatedAt             string   `json:"updatedAt"`
}

type mcpProviderRecord struct {
	MCPProvider
	ClientID    string
	RedirectURI string
}

type mcpOAuthMetadata struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RegistrationEndpoint  string   `json:"registration_endpoint"`
	ScopesSupported       []string `json:"scopes_supported"`
}

type mcpClientRegistration struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

type mcpTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
}

type MCPOAuthStartResult struct {
	ProviderID       string `json:"providerId"`
	AuthorizationURL string `json:"authorizationUrl"`
	Scope            string `json:"scope"`
	ExpiresAt        string `json:"expiresAt"`
}

type MCPTestResult struct {
	ProviderID string   `json:"providerId"`
	OK         bool     `json:"ok"`
	Status     string   `json:"status"`
	LatencyMS  int64    `json:"latencyMs"`
	Tools      []string `json:"tools"`
	Message    string   `json:"message"`
	CheckedAt  string   `json:"checkedAt"`
}

type MCPQueryRequest struct {
	Operation string   `json:"operation"`
	AssetID   string   `json:"assetId,omitempty"`
	AssetIDs  []string `json:"assetIds,omitempty"`
	Keyword   string   `json:"keyword,omitempty"`
	Period    string   `json:"period,omitempty"`
	Start     string   `json:"start,omitempty"`
	End       string   `json:"end,omitempty"`
	Force     bool     `json:"force,omitempty"`
}

type MCPQueryResult struct {
	Operation string          `json:"operation"`
	Provider  string          `json:"provider"`
	Source    string          `json:"source"`
	Payload   json.RawMessage `json:"payload"`
	Facts     []CanonicalFact `json:"facts"`
	Conflicts []CanonicalFact `json:"conflicts"`
	Cached    bool            `json:"cached"`
	FetchedAt string          `json:"fetchedAt"`
}

type CanonicalFactSource struct {
	Provider  string `json:"provider"`
	Value     string `json:"value"`
	DataTime  string `json:"dataTime,omitempty"`
	FetchedAt string `json:"fetchedAt"`
}

type CanonicalFact struct {
	AssetID   string                `json:"assetId"`
	Operation string                `json:"operation"`
	Key       string                `json:"key"`
	Value     string                `json:"value"`
	DataTime  string                `json:"dataTime,omitempty"`
	Conflict  bool                  `json:"conflict"`
	Sources   []CanonicalFactSource `json:"sources"`
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type mcpRPCEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    any    `json:"data,omitempty"`
	} `json:"error,omitempty"`
}

func (a *App) GetMCPProviders() ([]MCPProvider, error) {
	rows, err := a.db.Query(`SELECT id, name, mcp_url, coalesce(oauth_issuer,''), coalesce(authorization_endpoint,''),
		coalesce(token_endpoint,''), coalesce(registration_endpoint,''), coalesce(client_id,''), coalesce(redirect_uri,''),
		scope, enabled, coalesce(connected_at,''), coalesce(token_expires_at,''), last_status, coalesce(last_error,''), updated_at
		FROM mcp_providers ORDER BY CASE id WHEN 'westock_mcp' THEN 1 ELSE 2 END`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	providers := []MCPProvider{}
	for rows.Next() {
		var record mcpProviderRecord
		var enabled int
		if err := rows.Scan(&record.ID, &record.Name, &record.MCPURL, &record.OAuthIssuer,
			&record.AuthorizationEndpoint, &record.TokenEndpoint, &record.RegistrationEndpoint,
			&record.ClientID, &record.RedirectURI, &record.Scope, &enabled, &record.ConnectedAt,
			&record.TokenExpiresAt, &record.LastStatus, &record.LastError, &record.UpdatedAt); err != nil {
			return nil, err
		}
		record.Enabled = enabled == 1
		record.ReadOnly = true
		record.Capabilities = []string{"证券搜索", "批量行情", "K线", "财务", "资金流", "新闻", "公告"}
		record.Connected = record.Enabled && record.ClientID != "" && keychainSecretConfigured(mcpTokenService(record.ID, "access"))
		if !record.Connected && record.LastStatus == "connected" {
			record.LastStatus = "token_missing"
		}
		providers = append(providers, record.MCPProvider)
	}
	return providers, rows.Err()
}

func (a *App) mcpProvider(id string) (mcpProviderRecord, error) {
	var record mcpProviderRecord
	var enabled int
	err := a.db.QueryRow(`SELECT id, name, mcp_url, coalesce(oauth_issuer,''), coalesce(authorization_endpoint,''),
		coalesce(token_endpoint,''), coalesce(registration_endpoint,''), coalesce(client_id,''), coalesce(redirect_uri,''),
		scope, enabled, coalesce(connected_at,''), coalesce(token_expires_at,''), last_status, coalesce(last_error,''), updated_at
		FROM mcp_providers WHERE id=?`, strings.TrimSpace(id)).Scan(
		&record.ID, &record.Name, &record.MCPURL, &record.OAuthIssuer, &record.AuthorizationEndpoint,
		&record.TokenEndpoint, &record.RegistrationEndpoint, &record.ClientID, &record.RedirectURI,
		&record.Scope, &enabled, &record.ConnectedAt, &record.TokenExpiresAt, &record.LastStatus, &record.LastError, &record.UpdatedAt)
	if err != nil {
		return mcpProviderRecord{}, err
	}
	record.Enabled = enabled == 1
	return record, nil
}

func mcpTokenService(providerID, kind string) string {
	return mcpKeychainPrefix + providerID + "." + kind
}

func randomURLSafe(bytesCount int) (string, error) {
	raw := make([]byte, bytesCount)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (a *App) StartMCPOAuth(ctx context.Context, providerID, callbackBase string) (MCPOAuthStartResult, error) {
	provider, err := a.mcpProvider(providerID)
	if err != nil {
		return MCPOAuthStartResult{}, err
	}
	if !provider.Enabled {
		return MCPOAuthStartResult{}, errors.New("MCP provider is disabled")
	}
	metadata, err := a.discoverMCPOAuth(ctx, provider)
	if err != nil {
		a.updateMCPStatus(provider.ID, "oauth_discovery_failed", err)
		return MCPOAuthStartResult{}, err
	}
	callbackBase = strings.TrimRight(strings.TrimSpace(callbackBase), "/")
	if callbackBase == "" {
		callbackBase = "http://127.0.0.1:8765"
	}
	redirectURI := callbackBase + "/api/mcp/oauth/callback"
	clientID := provider.ClientID
	if clientID == "" || provider.RedirectURI != redirectURI {
		registration, registerErr := a.registerMCPClient(ctx, provider, metadata, redirectURI)
		if registerErr != nil {
			a.updateMCPStatus(provider.ID, "registration_failed", registerErr)
			return MCPOAuthStartResult{}, registerErr
		}
		clientID = registration.ClientID
		if registration.ClientSecret != "" {
			if err := saveKeychainSecret(mcpTokenService(provider.ID, "client-secret"), registration.ClientSecret); err != nil {
				return MCPOAuthStartResult{}, err
			}
		}
	}
	verifier, err := randomURLSafe(48)
	if err != nil {
		return MCPOAuthStartResult{}, err
	}
	state, err := randomURLSafe(32)
	if err != nil {
		return MCPOAuthStartResult{}, err
	}
	expiresAt := time.Now().Add(10 * time.Minute)
	if _, err := a.db.Exec(`INSERT INTO mcp_oauth_sessions(state, provider_id, code_verifier, redirect_uri, created_at, expires_at)
		VALUES(?,?,?,?,?,?)`, state, provider.ID, verifier, redirectURI, nowString(), expiresAt.Format(time.RFC3339)); err != nil {
		return MCPOAuthStartResult{}, err
	}
	if _, err := a.db.Exec(`UPDATE mcp_providers SET oauth_issuer=?, authorization_endpoint=?, token_endpoint=?, registration_endpoint=?,
		client_id=?, redirect_uri=?, last_status='authorization_pending', last_error=NULL, updated_at=? WHERE id=?`,
		metadata.Issuer, metadata.AuthorizationEndpoint, metadata.TokenEndpoint, metadata.RegistrationEndpoint,
		clientID, redirectURI, nowString(), provider.ID); err != nil {
		return MCPOAuthStartResult{}, err
	}
	values := url.Values{}
	values.Set("response_type", "code")
	values.Set("client_id", clientID)
	values.Set("redirect_uri", redirectURI)
	values.Set("scope", provider.Scope)
	values.Set("state", state)
	values.Set("code_challenge", pkceChallenge(verifier))
	values.Set("code_challenge_method", "S256")
	values.Set("resource", provider.MCPURL)
	authURL := metadata.AuthorizationEndpoint
	separator := "?"
	if strings.Contains(authURL, "?") {
		separator = "&"
	}
	return MCPOAuthStartResult{ProviderID: provider.ID, AuthorizationURL: authURL + separator + values.Encode(), Scope: provider.Scope, ExpiresAt: expiresAt.Format(time.RFC3339)}, nil
}

func (a *App) discoverMCPOAuth(ctx context.Context, provider mcpProviderRecord) (mcpOAuthMetadata, error) {
	metadata := mcpOAuthMetadata{Issuer: provider.OAuthIssuer, AuthorizationEndpoint: provider.AuthorizationEndpoint, TokenEndpoint: provider.TokenEndpoint, RegistrationEndpoint: provider.RegistrationEndpoint}
	candidates := []string{}
	if provider.OAuthIssuer != "" {
		candidates = append(candidates, strings.TrimRight(provider.OAuthIssuer, "/")+"/.well-known/oauth-authorization-server")
	}
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, provider.MCPURL, nil)
	request.Header.Set("Accept", "application/json, text/event-stream")
	if response, err := a.client.Do(request); err == nil {
		_ = response.Body.Close()
		if location := bearerParameter(response.Header.Get("WWW-Authenticate"), "resource_metadata"); location != "" {
			var protected struct {
				AuthorizationServers []string `json:"authorization_servers"`
			}
			if a.requestJSON(ctx, http.MethodGet, location, nil, nil, &protected) == nil {
				for _, issuer := range protected.AuthorizationServers {
					candidates = append([]string{strings.TrimRight(issuer, "/") + "/.well-known/oauth-authorization-server"}, candidates...)
				}
			}
		}
	}
	for _, endpoint := range uniqueStrings(candidates) {
		var discovered mcpOAuthMetadata
		if err := a.requestJSON(ctx, http.MethodGet, endpoint, nil, nil, &discovered); err == nil && discovered.AuthorizationEndpoint != "" && discovered.TokenEndpoint != "" {
			metadata = discovered
			break
		}
	}
	if metadata.AuthorizationEndpoint == "" || metadata.TokenEndpoint == "" || metadata.RegistrationEndpoint == "" {
		if provider.ID == "westock_mcp" {
			metadata = mcpOAuthMetadata{Issuer: "https://stockbuddy.qq.com", AuthorizationEndpoint: "https://stockbuddy.qq.com/cgi/cgi-bin/openai/mcp/oauth/authorize", TokenEndpoint: "https://stockbuddy.qq.com/cgi/cgi-bin/openai/mcp/oauth/token", RegistrationEndpoint: "https://stockbuddy.qq.com/cgi/cgi-bin/openai/mcp/oauth/register", ScopesSupported: []string{"read", "write"}}
		} else if provider.ID == "tdx_mcp" {
			metadata.Issuer = "https://auth.tdx.com.cn"
			if discovered, err := a.discoverOAuthAtKnownIssuer(ctx, metadata.Issuer); err == nil {
				metadata = discovered
			}
		}
	}
	if metadata.AuthorizationEndpoint == "" || metadata.TokenEndpoint == "" || metadata.RegistrationEndpoint == "" {
		return mcpOAuthMetadata{}, errors.New("OAuth metadata is incomplete; authorization, token and registration endpoints are required")
	}
	if len(metadata.ScopesSupported) > 0 && !containsString(metadata.ScopesSupported, provider.Scope) {
		return mcpOAuthMetadata{}, fmt.Errorf("provider does not advertise required read-only scope %s", provider.Scope)
	}
	return metadata, nil
}

func (a *App) discoverOAuthAtKnownIssuer(ctx context.Context, issuer string) (mcpOAuthMetadata, error) {
	for _, suffix := range []string{"/.well-known/oauth-authorization-server", "/.well-known/openid-configuration"} {
		var metadata mcpOAuthMetadata
		if err := a.requestJSON(ctx, http.MethodGet, strings.TrimRight(issuer, "/")+suffix, nil, nil, &metadata); err == nil && metadata.AuthorizationEndpoint != "" {
			return metadata, nil
		}
	}
	return mcpOAuthMetadata{}, errors.New("OAuth metadata discovery failed")
}

func bearerParameter(header, name string) string {
	for _, part := range strings.Split(header, ",") {
		pair := strings.SplitN(strings.TrimSpace(part), "=", 2)
		key := ""
		if len(pair) == 2 {
			key = strings.TrimSpace(pair[0])
			if fields := strings.Fields(key); len(fields) > 0 {
				key = fields[len(fields)-1]
			}
		}
		if len(pair) == 2 && strings.EqualFold(key, name) {
			return strings.Trim(strings.TrimSpace(pair[1]), `"`)
		}
	}
	return ""
}

func (a *App) registerMCPClient(ctx context.Context, provider mcpProviderRecord, metadata mcpOAuthMetadata, redirectURI string) (mcpClientRegistration, error) {
	payload := map[string]any{
		"client_name": "知行股析", "redirect_uris": []string{redirectURI},
		"grant_types":    []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"}, "token_endpoint_auth_method": "none",
		"scope": provider.Scope,
	}
	body, _ := json.Marshal(payload)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, metadata.RegistrationEndpoint, bytes.NewReader(body))
	if err != nil {
		return mcpClientRegistration{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := a.client.Do(request)
	if err != nil {
		return mcpClientRegistration{}, err
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return mcpClientRegistration{}, fmt.Errorf("dynamic client registration http %d: %s", response.StatusCode, strings.TrimSpace(string(data)))
	}
	var registration mcpClientRegistration
	if err := json.Unmarshal(data, &registration); err != nil || registration.ClientID == "" {
		return mcpClientRegistration{}, errors.New("dynamic client registration returned no client_id")
	}
	return registration, nil
}

func (a *App) CompleteMCPOAuth(ctx context.Context, state, code string) error {
	var providerID, verifier, redirectURI, expiresAt string
	if err := a.db.QueryRow(`SELECT provider_id, code_verifier, redirect_uri, expires_at FROM mcp_oauth_sessions WHERE state=?`, state).Scan(&providerID, &verifier, &redirectURI, &expiresAt); err != nil {
		return errors.New("OAuth state is invalid or already used")
	}
	defer a.db.Exec(`DELETE FROM mcp_oauth_sessions WHERE state=?`, state)
	if isExpired(expiresAt) {
		return errors.New("OAuth authorization session expired")
	}
	provider, err := a.mcpProvider(providerID)
	if err != nil {
		return err
	}
	values := url.Values{}
	values.Set("grant_type", "authorization_code")
	values.Set("client_id", provider.ClientID)
	values.Set("code", code)
	values.Set("code_verifier", verifier)
	values.Set("redirect_uri", redirectURI)
	values.Set("resource", provider.MCPURL)
	token, err := a.requestMCPToken(ctx, provider, values)
	if err != nil {
		a.updateMCPStatus(provider.ID, "token_exchange_failed", err)
		return err
	}
	if err := a.storeMCPTokens(provider.ID, token); err != nil {
		return err
	}
	expires := time.Now().Add(tokenLifetime(token.ExpiresIn)).Format(time.RFC3339)
	_, err = a.db.Exec(`UPDATE mcp_providers SET connected_at=?, token_expires_at=?, last_status='connected', last_error=NULL, updated_at=? WHERE id=?`, nowString(), expires, nowString(), provider.ID)
	return err
}

func (a *App) requestMCPToken(ctx context.Context, provider mcpProviderRecord, values url.Values) (mcpTokenResponse, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, provider.TokenEndpoint, strings.NewReader(values.Encode()))
	if err != nil {
		return mcpTokenResponse{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	if secret, err := loadKeychainSecret(mcpTokenService(provider.ID, "client-secret")); err == nil && secret != "" {
		request.SetBasicAuth(provider.ClientID, secret)
	}
	response, err := a.client.Do(request)
	if err != nil {
		return mcpTokenResponse{}, err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return mcpTokenResponse{}, fmt.Errorf("OAuth token endpoint http %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	var token mcpTokenResponse
	if err := json.Unmarshal(body, &token); err != nil || token.AccessToken == "" {
		return mcpTokenResponse{}, errors.New("OAuth token response contains no access_token")
	}
	return token, nil
}

func (a *App) storeMCPTokens(providerID string, token mcpTokenResponse) error {
	if err := saveKeychainSecret(mcpTokenService(providerID, "access"), token.AccessToken); err != nil {
		return err
	}
	if token.RefreshToken != "" {
		if err := saveKeychainSecret(mcpTokenService(providerID, "refresh"), token.RefreshToken); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) mcpAccessToken(ctx context.Context, provider mcpProviderRecord) (string, error) {
	accessToken, err := loadKeychainSecret(mcpTokenService(provider.ID, "access"))
	if err != nil {
		return "", errors.New("MCP provider is not connected")
	}
	if provider.TokenExpiresAt == "" || !expiresSoon(provider.TokenExpiresAt, time.Minute) {
		return accessToken, nil
	}
	refreshToken, err := loadKeychainSecret(mcpTokenService(provider.ID, "refresh"))
	if err != nil {
		return "", errors.New("MCP access token expired and no refresh token is available")
	}
	values := url.Values{}
	values.Set("grant_type", "refresh_token")
	values.Set("refresh_token", refreshToken)
	values.Set("client_id", provider.ClientID)
	values.Set("scope", provider.Scope)
	values.Set("resource", provider.MCPURL)
	token, err := a.requestMCPToken(ctx, provider, values)
	if err != nil {
		return "", err
	}
	if token.RefreshToken == "" {
		token.RefreshToken = refreshToken
	}
	if err := a.storeMCPTokens(provider.ID, token); err != nil {
		return "", err
	}
	expires := time.Now().Add(tokenLifetime(token.ExpiresIn)).Format(time.RFC3339)
	_, _ = a.db.Exec(`UPDATE mcp_providers SET token_expires_at=?, last_status='connected', last_error=NULL, updated_at=? WHERE id=?`, expires, nowString(), provider.ID)
	return token.AccessToken, nil
}

func expiresSoon(value string, within time.Duration) bool {
	parsed, err := time.Parse(time.RFC3339, value)
	return err == nil && time.Until(parsed) <= within
}

func (a *App) DisconnectMCP(providerID string) error {
	provider, err := a.mcpProvider(providerID)
	if err != nil {
		return err
	}
	for _, kind := range []string{"access", "refresh", "client-secret"} {
		if err := deleteKeychainSecret(mcpTokenService(provider.ID, kind)); err != nil {
			return err
		}
	}
	_, err = a.db.Exec(`UPDATE mcp_providers SET client_id=NULL, redirect_uri=NULL, connected_at=NULL, token_expires_at=NULL,
		last_status='disconnected', last_error=NULL, updated_at=? WHERE id=?`, nowString(), provider.ID)
	return err
}

func (a *App) TestMCP(ctx context.Context, providerID string) (MCPTestResult, error) {
	started := time.Now()
	provider, err := a.mcpProvider(providerID)
	result := MCPTestResult{ProviderID: providerID, CheckedAt: nowString()}
	if err != nil {
		return result, err
	}
	tools, err := a.mcpListTools(ctx, provider)
	result.LatencyMS = time.Since(started).Milliseconds()
	if err != nil {
		result.Status, result.Message = "error", err.Error()
		a.updateMCPStatus(provider.ID, "error", err)
		return result, err
	}
	for _, tool := range tools {
		result.Tools = append(result.Tools, tool.Name)
	}
	sort.Strings(result.Tools)
	result.OK, result.Status = true, "connected"
	result.Message = fmt.Sprintf("只读连接正常，远端返回 %d 个工具；应用仅允许七类读取能力。", len(tools))
	a.updateMCPStatus(provider.ID, "connected", nil)
	return result, nil
}

func (a *App) QueryMCP(ctx context.Context, input MCPQueryRequest) (MCPQueryResult, error) {
	input.Operation = strings.ToLower(strings.TrimSpace(input.Operation))
	if !mcpReadOperations[input.Operation] {
		return MCPQueryResult{}, errors.New("operation is not in the MCP read-only allowlist")
	}
	if err := a.validateMCPScope(input); err != nil {
		return MCPQueryResult{}, err
	}
	cacheKey := mcpCacheKey(input)
	providers, err := a.connectedMCPProviderRecords()
	if err != nil {
		return MCPQueryResult{}, err
	}
	var reasons []string
	for _, provider := range providers {
		payload, callErr := a.callMappedMCPTool(ctx, provider, input)
		if callErr != nil {
			reasons = append(reasons, provider.Name+": "+callErr.Error())
			continue
		}
		facts, conflicts, factErr := a.persistCanonicalFacts(provider.ID, input.Operation, defaultString(input.AssetID, strings.Join(input.AssetIDs, ",")), payload)
		if factErr != nil {
			reasons = append(reasons, provider.Name+" fact normalization: "+factErr.Error())
		}
		_ = a.saveMCPResponseCache(provider.ID, input.Operation, cacheKey, payload, mcpTTL(input.Operation))
		return MCPQueryResult{Operation: input.Operation, Provider: provider.ID, Source: provider.Name, Payload: payload, Facts: facts, Conflicts: conflicts, Cached: false, FetchedAt: nowString()}, nil
	}
	if cached, ok := a.loadAnyMCPResponseCache(input.Operation, cacheKey); ok {
		cached.Source = staleSource(cached.Source)
		cached.Cached = true
		return cached, nil
	}
	if fallback, ok := a.existingRealCacheForMCP(input); ok {
		return fallback, nil
	}
	if len(reasons) == 0 {
		return MCPQueryResult{}, errors.New("no connected MCP provider; connect Tencent WeStock or TDX in Settings")
	}
	return MCPQueryResult{}, errors.New(strings.Join(reasons, "; "))
}

func (a *App) connectedMCPProviderRecords() ([]mcpProviderRecord, error) {
	providers := []mcpProviderRecord{}
	for _, id := range []string{"westock_mcp", "tdx_mcp"} {
		provider, err := a.mcpProvider(id)
		if err != nil {
			return nil, err
		}
		if provider.Enabled && provider.ClientID != "" && keychainSecretConfigured(mcpTokenService(provider.ID, "access")) {
			providers = append(providers, provider)
		}
	}
	return providers, nil
}

func (a *App) validateMCPScope(input MCPQueryRequest) error {
	if input.Operation == "search" {
		if strings.TrimSpace(input.Keyword) == "" {
			return errors.New("search keyword is required")
		}
		return nil
	}
	ids := append([]string{}, input.AssetIDs...)
	if input.AssetID != "" {
		ids = append(ids, input.AssetID)
	}
	if len(ids) == 0 {
		return errors.New("assetId or assetIds is required")
	}
	current := ""
	_ = a.db.QueryRow(`SELECT value_json FROM settings WHERE key='mcp_current_asset'`).Scan(&current)
	current = strings.Trim(current, `"`)
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		var count int
		_ = a.db.QueryRow(`SELECT COUNT(1) FROM assets WHERE id=? AND (
			id IN (SELECT asset_id FROM watchlist_items) OR id IN (SELECT asset_id FROM positions))`, id).Scan(&count)
		if count == 0 && id != current {
			if len(ids) != 1 {
				return fmt.Errorf("%s is not in watchlist, positions, or current-view scope", id)
			}
			payload, _ := json.Marshal(id)
			_, err := a.db.Exec(`INSERT INTO settings(key, value_json, updated_at) VALUES('mcp_current_asset', ?, ?)
				ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at`, string(payload), nowString())
			if err != nil {
				return err
			}
			current = id
		}
	}
	return nil
}

func (a *App) callMappedMCPTool(ctx context.Context, provider mcpProviderRecord, input MCPQueryRequest) (json.RawMessage, error) {
	tools, sessionID, token, err := a.mcpInitializeAndList(ctx, provider)
	if err != nil {
		return nil, err
	}
	candidates := mcpToolCandidates(provider.ID, input.Operation)
	var selected *mcpTool
	for _, candidate := range candidates {
		for index := range tools {
			if tools[index].Name == candidate {
				selected = &tools[index]
				break
			}
		}
		if selected != nil {
			break
		}
	}
	if selected == nil {
		return nil, fmt.Errorf("provider does not expose a supported %s tool", input.Operation)
	}
	arguments := buildMCPToolArguments(provider.ID, *selected, input, a)
	result, _, err := a.mcpRPC(ctx, provider, token, sessionID, 3, "tools/call", map[string]any{"name": selected.Name, "arguments": arguments})
	if err != nil {
		return nil, err
	}
	return unwrapMCPToolResult(result)
}

func (a *App) mcpListTools(ctx context.Context, provider mcpProviderRecord) ([]mcpTool, error) {
	tools, _, _, err := a.mcpInitializeAndList(ctx, provider)
	return tools, err
}

func (a *App) mcpInitializeAndList(ctx context.Context, provider mcpProviderRecord) ([]mcpTool, string, string, error) {
	token, err := a.mcpAccessToken(ctx, provider)
	if err != nil {
		return nil, "", "", err
	}
	_, sessionID, err := a.mcpRPC(ctx, provider, token, "", 1, "initialize", map[string]any{
		"protocolVersion": "2025-03-26", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "stock-analysis-desktop", "version": "0.1.0"},
	})
	if err != nil {
		return nil, "", "", err
	}
	if _, _, err := a.mcpRPC(ctx, provider, token, sessionID, nil, "notifications/initialized", map[string]any{}); err != nil {
		return nil, "", "", err
	}
	result, _, err := a.mcpRPC(ctx, provider, token, sessionID, 2, "tools/list", map[string]any{})
	if err != nil {
		return nil, "", "", err
	}
	var list struct {
		Tools []mcpTool `json:"tools"`
	}
	if err := json.Unmarshal(result, &list); err != nil {
		return nil, "", "", err
	}
	return list.Tools, sessionID, token, nil
}

func (a *App) mcpRPC(ctx context.Context, provider mcpProviderRecord, token, sessionID string, id any, method string, params any) (json.RawMessage, string, error) {
	payload := map[string]any{"jsonrpc": "2.0", "method": method}
	if id != nil {
		payload["id"] = id
	}
	if params != nil {
		payload["params"] = params
	}
	body, _ := json.Marshal(payload)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, provider.MCPURL, bytes.NewReader(body))
	if err != nil {
		return nil, sessionID, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("MCP-Protocol-Version", "2025-03-26")
	if sessionID != "" {
		request.Header.Set("Mcp-Session-Id", sessionID)
	}
	response, err := a.client.Do(request)
	if err != nil {
		return nil, sessionID, err
	}
	defer response.Body.Close()
	if value := response.Header.Get("Mcp-Session-Id"); value != "" {
		sessionID = value
	}
	data, err := readMCPResponse(response)
	if err != nil {
		return nil, sessionID, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, sessionID, fmt.Errorf("MCP http %d: %s", response.StatusCode, strings.TrimSpace(string(data)))
	}
	if id == nil {
		return json.RawMessage(`{}`), sessionID, nil
	}
	var envelope mcpRPCEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, sessionID, fmt.Errorf("invalid MCP JSON-RPC response: %w", err)
	}
	if envelope.Error != nil {
		return nil, sessionID, fmt.Errorf("MCP error %d: %s", envelope.Error.Code, envelope.Error.Message)
	}
	return envelope.Result, sessionID, nil
}

func readMCPResponse(response *http.Response) ([]byte, error) {
	contentType := strings.ToLower(response.Header.Get("Content-Type"))
	if !strings.Contains(contentType, "text/event-stream") {
		return io.ReadAll(io.LimitReader(response.Body, 8<<20))
	}
	scanner := bufio.NewScanner(io.LimitReader(response.Body, 8<<20))
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "data:") {
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if data != "" && data != "[DONE]" {
				return []byte(data), nil
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("MCP SSE response contained no data event")
}

func unwrapMCPToolResult(result json.RawMessage) (json.RawMessage, error) {
	var wrapper struct {
		IsError           bool            `json:"isError"`
		StructuredContent json.RawMessage `json:"structuredContent"`
		Content           []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(result, &wrapper); err != nil {
		return result, nil
	}
	if wrapper.IsError {
		return nil, errors.New("MCP tool returned isError=true")
	}
	if len(wrapper.StructuredContent) > 0 && string(wrapper.StructuredContent) != "null" {
		return wrapper.StructuredContent, nil
	}
	for _, block := range wrapper.Content {
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			var parsed any
			if json.Unmarshal([]byte(block.Text), &parsed) == nil {
				encoded, _ := json.Marshal(parsed)
				return encoded, nil
			}
			encoded, _ := json.Marshal(map[string]string{"text": block.Text})
			return encoded, nil
		}
	}
	return result, nil
}

func mcpToolCandidates(providerID, operation string) []string {
	if providerID == "westock_mcp" {
		return map[string][]string{
			"search": {"data_search"}, "quotes": {"data_quote"}, "kline": {"data_kline"},
			"fundamentals": {"data_finance"}, "money_flow": {"data_fund_flow"},
			"news": {"data_news"}, "announcements": {"data_notice"},
		}[operation]
	}
	return map[string][]string{
		"search": {"tdx_lookup_stock"}, "quotes": {"tdx_quotes"}, "kline": {"tdx_kline"},
		"fundamentals": {"tdx_indicator_select", "wenda_report_query"},
		"money_flow":   {"tdx_indicator_select"}, "news": {"wenda_news_query"},
		"announcements": {"wenda_notice_query"},
	}[operation]
}

func buildMCPToolArguments(providerID string, tool mcpTool, input MCPQueryRequest, app *App) map[string]any {
	properties, _ := tool.InputSchema["properties"].(map[string]any)
	arguments := map[string]any{}
	assets := []Asset{}
	for _, id := range append([]string{input.AssetID}, input.AssetIDs...) {
		if id == "" {
			continue
		}
		if asset, err := app.assetByID(id); err == nil {
			assets = append(assets, asset)
		}
	}
	codes := make([]string, 0, len(assets))
	for _, asset := range assets {
		codes = append(codes, mcpSecurityCode(providerID, asset))
	}
	for name, rawSchema := range properties {
		schema, _ := rawSchema.(map[string]any)
		kind := str(schema["type"])
		lower := strings.ToLower(name)
		switch {
		case strings.Contains(lower, "keyword") || lower == "query" || lower == "search":
			arguments[name] = defaultString(input.Keyword, firstCode(codes))
		case strings.Contains(lower, "codes") || strings.Contains(lower, "symbols") || lower == "stocks":
			if kind == "array" {
				arguments[name] = codes
			} else {
				arguments[name] = strings.Join(codes, ",")
			}
		case lower == "code" || strings.Contains(lower, "stock_code") || strings.Contains(lower, "security_code") || lower == "symbol":
			arguments[name] = firstCode(codes)
		case strings.Contains(lower, "period") || strings.Contains(lower, "frequency") || strings.Contains(lower, "kline_type"):
			arguments[name] = normalizeMCPPeriod(input.Period)
		case strings.Contains(lower, "start") || strings.Contains(lower, "begin"):
			arguments[name] = input.Start
		case strings.Contains(lower, "end"):
			arguments[name] = input.End
		case strings.Contains(lower, "count") || strings.Contains(lower, "limit"):
			arguments[name] = 320
		case strings.Contains(lower, "question"):
			arguments[name] = mcpQuestion(input.Operation, assets)
		}
	}
	return arguments
}

func mcpSecurityCode(providerID string, asset Asset) string {
	if providerID == "westock_mcp" {
		switch strings.ToUpper(asset.Exchange) {
		case "SH":
			return "sh" + asset.Code
		case "SZ", "BJ":
			return "sz" + asset.Code
		case "HK":
			return "hk" + asset.Code
		default:
			return "us" + asset.Code
		}
	}
	return asset.Code
}

func normalizeMCPPeriod(period string) string {
	switch strings.ToLower(strings.TrimSpace(period)) {
	case "周线", "week", "weekly":
		return "week"
	case "月线", "month", "monthly":
		return "month"
	case "15m", "30m", "60m":
		return strings.ToLower(period)
	default:
		return "day"
	}
}

func mcpQuestion(operation string, assets []Asset) string {
	name := "证券"
	if len(assets) > 0 {
		name = assets[0].Name + "（" + assets[0].Code + "）"
	}
	return map[string]string{
		"fundamentals":  "查询" + name + "最新财务与基本面指标",
		"money_flow":    "查询" + name + "近期资金流向",
		"news":          "查询" + name + "近期相关新闻",
		"announcements": "查询" + name + "近期公告",
	}[operation]
}

func firstCode(codes []string) string {
	if len(codes) == 0 {
		return ""
	}
	return codes[0]
}

func mcpCacheKey(input MCPQueryRequest) string {
	copyInput := input
	copyInput.Force = false
	payload, _ := json.Marshal(copyInput)
	sum := sha256.Sum256(payload)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func mcpTTL(operation string) time.Duration {
	switch operation {
	case "quotes":
		return 30 * time.Second
	case "kline", "money_flow":
		return 30 * time.Minute
	case "news", "announcements":
		return 2 * time.Hour
	default:
		return 12 * time.Hour
	}
}

func (a *App) saveMCPResponseCache(providerID, operation, key string, payload json.RawMessage, ttl time.Duration) error {
	now := nowString()
	_, err := a.db.Exec(`INSERT INTO mcp_response_cache(provider_id, operation, cache_key, payload_json, fetched_at, expires_at)
		VALUES(?,?,?,?,?,?) ON CONFLICT(provider_id,operation,cache_key) DO UPDATE SET payload_json=excluded.payload_json,
		fetched_at=excluded.fetched_at, expires_at=excluded.expires_at`, providerID, operation, key, string(payload), now, time.Now().Add(ttl).Format(time.RFC3339))
	return err
}

func (a *App) loadAnyMCPResponseCache(operation, key string) (MCPQueryResult, bool) {
	var providerID, payload, fetchedAt string
	err := a.db.QueryRow(`SELECT provider_id, payload_json, fetched_at FROM mcp_response_cache
		WHERE operation=? AND cache_key=? ORDER BY fetched_at DESC LIMIT 1`, operation, key).Scan(&providerID, &payload, &fetchedAt)
	if err != nil {
		return MCPQueryResult{}, false
	}
	facts, _ := a.GetCanonicalFacts("", operation)
	return MCPQueryResult{Operation: operation, Provider: providerID, Source: providerID + " cache", Payload: json.RawMessage(payload), Facts: facts, Cached: true, FetchedAt: fetchedAt}, true
}

func (a *App) existingRealCacheForMCP(input MCPQueryRequest) (MCPQueryResult, bool) {
	var payload any
	source := "local real-data cache"
	switch input.Operation {
	case "search":
		assets, err := a.searchLocalAssets(input.Keyword, "")
		if err != nil || len(assets) == 0 {
			return MCPQueryResult{}, false
		}
		payload = assets
	case "quotes":
		quotes := map[string]Quote{}
		for _, id := range append([]string{input.AssetID}, input.AssetIDs...) {
			if quote, ok := a.cachedQuote(id); ok {
				quote.Cached = true
				quote.Source = staleSource(quote.Source)
				quotes[id] = quote
			}
		}
		if len(quotes) == 0 {
			return MCPQueryResult{}, false
		}
		payload = QuoteBatchResult{Quotes: quotes, Source: source, FetchedAt: nowString()}
	case "kline":
		rows, _ := a.cachedKLines(input.AssetID, defaultString(input.Period, "日线"), input.Start, input.End)
		if len(rows) == 0 {
			return MCPQueryResult{}, false
		}
		for index := range rows {
			rows[index].Cached = true
			rows[index].Source = staleSource(rows[index].Source)
		}
		payload = rows
	case "fundamentals", "money_flow":
		dimension := "基本面"
		if input.Operation == "money_flow" {
			dimension = "资金面"
		}
		cached, found, _, _ := a.loadEvidenceCache(input.AssetID, dimension)
		if !found || len(cached.Evidence) == 0 {
			return MCPQueryResult{}, false
		}
		payload = cached
	case "news", "announcements":
		kind := "新闻"
		if input.Operation == "announcements" {
			kind = "公告"
		}
		rows, err := a.db.Query(`SELECT id, asset_id, type, coalesce(event_type,''), title, summary, impact, url, source,
			coalesce(published_at,''), coalesce(relevance,0), coalesce(dedup_key,'') FROM research_items WHERE asset_id=? AND type=? ORDER BY published_at DESC LIMIT 30`, input.AssetID, kind)
		if err != nil {
			return MCPQueryResult{}, false
		}
		defer rows.Close()
		items := []ResearchItem{}
		for rows.Next() {
			var item ResearchItem
			if rows.Scan(&item.ID, &item.AssetID, &item.Type, &item.EventType, &item.Title, &item.Summary, &item.Impact, &item.URL, &item.Source, &item.PublishedAt, &item.Relevance, &item.DedupKey) == nil {
				items = append(items, item)
			}
		}
		if len(items) == 0 {
			return MCPQueryResult{}, false
		}
		payload = items
	default:
		return MCPQueryResult{}, false
	}
	encoded, _ := json.Marshal(payload)
	return MCPQueryResult{Operation: input.Operation, Provider: "local_cache", Source: source, Payload: encoded, Cached: true, FetchedAt: nowString(), Facts: []CanonicalFact{}, Conflicts: []CanonicalFact{}}, true
}

func (a *App) persistCanonicalFacts(providerID, operation, assetID string, payload json.RawMessage) ([]CanonicalFact, []CanonicalFact, error) {
	var value any
	if err := json.Unmarshal(payload, &value); err != nil {
		return nil, nil, err
	}
	flat := map[string]string{}
	flattenCanonicalFacts("", value, flat)
	if len(flat) == 0 {
		return []CanonicalFact{}, []CanonicalFact{}, nil
	}
	now := nowString()
	tx, err := a.db.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	for path, factValue := range flat {
		key := canonicalFactKey(operation, path, factValue)
		normalized := normalizeFactValue(factValue)
		if _, err := tx.Exec(`INSERT INTO canonical_facts(asset_id, operation, fact_key, fact_value, normalized_value, updated_at)
			VALUES(?,?,?,?,?,?) ON CONFLICT(asset_id,operation,fact_key) DO UPDATE SET updated_at=excluded.updated_at`, assetID, operation, key, factValue, normalized, now); err != nil {
			return nil, nil, err
		}
		if _, err := tx.Exec(`INSERT INTO canonical_fact_sources(asset_id, operation, fact_key, provider_id, fact_value, normalized_value, fetched_at)
			VALUES(?,?,?,?,?,?,?) ON CONFLICT(asset_id,operation,fact_key,provider_id) DO UPDATE SET fact_value=excluded.fact_value,
			normalized_value=excluded.normalized_value, fetched_at=excluded.fetched_at`, assetID, operation, key, providerID, factValue, normalized, now); err != nil {
			return nil, nil, err
		}
		var variants int
		if err := tx.QueryRow(`SELECT COUNT(DISTINCT normalized_value) FROM canonical_fact_sources WHERE asset_id=? AND operation=? AND fact_key=?`, assetID, operation, key).Scan(&variants); err != nil {
			return nil, nil, err
		}
		if _, err := tx.Exec(`UPDATE canonical_facts SET conflict=?, fact_value=?, normalized_value=?, updated_at=? WHERE asset_id=? AND operation=? AND fact_key=?`, boolInt(variants > 1), factValue, normalized, now, assetID, operation, key); err != nil {
			return nil, nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	facts, err := a.GetCanonicalFacts(assetID, operation)
	if err != nil {
		return nil, nil, err
	}
	conflicts := []CanonicalFact{}
	for _, fact := range facts {
		if fact.Conflict {
			conflicts = append(conflicts, fact)
		}
	}
	return facts, conflicts, nil
}

func flattenCanonicalFacts(path string, value any, output map[string]string) {
	switch typed := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			next := key
			if path != "" {
				next = path + "." + key
			}
			flattenCanonicalFacts(next, typed[key], output)
		}
	case []any:
		for index, item := range typed {
			flattenCanonicalFacts(fmt.Sprintf("%s[%d]", path, index), item, output)
		}
	case string:
		if strings.TrimSpace(typed) != "" {
			output[path] = strings.TrimSpace(typed)
		}
	case float64:
		output[path] = strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		output[path] = strconv.FormatBool(typed)
	}
}

func canonicalFactKey(operation, path, value string) string {
	lower := strings.ToLower(path)
	aliases := map[string][]string{
		"pe": {"pe", "pe_ttm", "pettm"}, "pb": {"pb", "pb_mrq"}, "roe": {"roe"},
		"revenue": {"revenue", "totaloperatereve"}, "net_profit": {"netprofit", "net_profit", "parentnetprofit"},
		"main_net_inflow": {"mainnet", "main_net", "mainforce"}, "close": {"close", "price", "current"},
	}
	for alias, candidates := range aliases {
		for _, candidate := range candidates {
			if strings.Contains(lower, candidate) {
				return alias
			}
		}
	}
	if operation == "news" || operation == "announcements" {
		if strings.Contains(lower, "title") || strings.Contains(lower, "name") {
			sum := sha256.Sum256([]byte(normalizeFactValue(value)))
			return "event:" + base64.RawURLEncoding.EncodeToString(sum[:8])
		}
	}
	replacer := strings.NewReplacer("[", ".", "]", "", "_", "", "-", "")
	parts := strings.Split(replacer.Replace(lower), ".")
	if len(parts) > 2 {
		parts = parts[len(parts)-2:]
	}
	return strings.Join(parts, ".")
}

func normalizeFactValue(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.NewReplacer(",", "", "%", "", "亿元", "", "万元", "", "元", "", " ", "").Replace(value)
	if number, err := strconv.ParseFloat(value, 64); err == nil {
		return strconv.FormatFloat(number, 'f', 6, 64)
	}
	return value
}

func (a *App) GetCanonicalFacts(assetID, operation string) ([]CanonicalFact, error) {
	query := `SELECT asset_id, operation, fact_key, fact_value, coalesce(data_time,''), conflict FROM canonical_facts WHERE 1=1`
	args := []any{}
	if assetID != "" {
		query += " AND asset_id=?"
		args = append(args, assetID)
	}
	if operation != "" {
		query += " AND operation=?"
		args = append(args, operation)
	}
	query += " ORDER BY operation, fact_key"
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	facts := []CanonicalFact{}
	for rows.Next() {
		var fact CanonicalFact
		var conflict int
		if err := rows.Scan(&fact.AssetID, &fact.Operation, &fact.Key, &fact.Value, &fact.DataTime, &conflict); err != nil {
			return nil, err
		}
		fact.Conflict = conflict == 1
		facts = append(facts, fact)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	// SQLite is intentionally configured with a single connection. Load the
	// parent facts first, then query their sources after releasing that row set.
	for index := range facts {
		fact := &facts[index]
		sourceRows, err := a.db.Query(`SELECT provider_id, fact_value, coalesce(data_time,''), fetched_at FROM canonical_fact_sources
			WHERE asset_id=? AND operation=? AND fact_key=? ORDER BY provider_id`, fact.AssetID, fact.Operation, fact.Key)
		if err != nil {
			return nil, err
		}
		for sourceRows.Next() {
			var source CanonicalFactSource
			if sourceRows.Scan(&source.Provider, &source.Value, &source.DataTime, &source.FetchedAt) == nil {
				fact.Sources = append(fact.Sources, source)
			}
		}
		if err := sourceRows.Err(); err != nil {
			sourceRows.Close()
			return nil, err
		}
		sourceRows.Close()
	}
	return facts, nil
}

func (a *App) updateMCPStatus(providerID, status string, statusErr error) {
	detail := any(nil)
	if statusErr != nil {
		detail = statusErr.Error()
	}
	_, _ = a.db.Exec(`UPDATE mcp_providers SET last_status=?, last_error=?, updated_at=? WHERE id=?`, status, detail, nowString(), providerID)
}

func (a *App) handleMCPProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	providers, err := a.GetMCPProviders()
	writeResult(w, providers, err)
}

func (a *App) handleMCPOAuthStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	var payload struct {
		ProviderID string `json:"providerId"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid MCP OAuth request", err.Error(), false)
		return
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	result, err := a.StartMCPOAuth(r.Context(), payload.ProviderID, scheme+"://"+r.Host)
	writeResult(w, result, err)
}

func (a *App) handleMCPOAuthCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if providerErr := r.URL.Query().Get("error"); providerErr != "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>连接失败</title><p>授权失败：%s</p>", html.EscapeString(providerErr))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := a.CompleteMCPOAuth(ctx, r.URL.Query().Get("state"), r.URL.Query().Get("code")); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>连接失败</title><p>连接失败：%s</p>", html.EscapeString(err.Error()))
		return
	}
	_, _ = io.WriteString(w, `<!doctype html><meta charset=utf-8><title>连接成功</title><p>金融 MCP 已只读连接，可以关闭此窗口。</p><script>setTimeout(()=>window.close(),1200)</script>`)
}

func (a *App) handleMCPTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	var payload struct {
		ProviderID string `json:"providerId"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid MCP test request", err.Error(), false)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	result, err := a.TestMCP(ctx, payload.ProviderID)
	writeResult(w, result, err)
}

func (a *App) handleMCPDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	var payload struct {
		ProviderID string `json:"providerId"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid MCP disconnect request", err.Error(), false)
		return
	}
	err := a.DisconnectMCP(payload.ProviderID)
	writeResult(w, err == nil, err)
}

func (a *App) handleMCPQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	var payload MCPQueryRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid MCP query", err.Error(), false)
		return
	}
	payload.Operation = strings.ToLower(strings.TrimSpace(payload.Operation))
	if !mcpReadOperations[payload.Operation] {
		writeHTTPError(w, http.StatusBadRequest, "mcp_read_only", "operation is not allowed", "only search, quotes, kline, fundamentals, money_flow, news and announcements are available", false)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	result, err := a.QueryMCP(ctx, payload)
	writeResult(w, result, err)
}

func (a *App) handleMCPFacts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	facts, err := a.GetCanonicalFacts(r.URL.Query().Get("assetId"), r.URL.Query().Get("operation"))
	writeResult(w, facts, err)
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func tokenLifetime(expiresIn int) time.Duration {
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	return time.Duration(expiresIn) * time.Second
}
