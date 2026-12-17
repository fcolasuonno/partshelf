package service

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
	"net/url"
	"strings"
	"time"
)

const (
	oauthCodeTTL         = 5 * time.Minute
	oauthAccessTokenTTL  = 24 * time.Hour
	oauthRefreshTokenTTL = 30 * 24 * time.Hour
	DefaultMCPScope      = "mcp:tools"
)

var (
	ErrOAuthInvalidClient  = errors.New("invalid_client")
	ErrOAuthInvalidRequest = errors.New("invalid_request")
	ErrOAuthInvalidGrant   = errors.New("invalid_grant")
)

type OAuthClient struct {
	ClientID                string   `json:"client_id"`
	ClientSecret            string   `json:"client_secret,omitempty"`
	ClientSecretHash        string   `json:"-"`
	ClientName              string   `json:"client_name,omitempty"`
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	CreatedAt               int64    `json:"client_id_issued_at,omitempty"`
	IsStatic                bool     `json:"-"`
}

type OAuthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope,omitempty"`
}

type OAuthService struct {
	db           *sql.DB
	staticID     string
	staticSecret string
}

func NewOAuthService(db *sql.DB, staticClientID, staticClientSecret string) *OAuthService {
	return &OAuthService{
		db:           db,
		staticID:     strings.TrimSpace(staticClientID),
		staticSecret: strings.TrimSpace(staticClientSecret),
	}
}

func (s *OAuthService) RegisterClient(ctx context.Context, clientName string, redirectURIs []string, authMethod string) (*OAuthClient, error) {
	if len(redirectURIs) == 0 {
		return nil, fmt.Errorf("%w: redirect_uris is required", ErrOAuthInvalidRequest)
	}
	cleanURIs := make([]string, 0, len(redirectURIs))
	for _, raw := range redirectURIs {
		raw = strings.TrimSpace(raw)
		if !isValidRedirectURI(raw) {
			return nil, fmt.Errorf("%w: invalid redirect_uri %q", ErrOAuthInvalidRequest, raw)
		}
		cleanURIs = append(cleanURIs, raw)
	}

	authMethod = strings.TrimSpace(authMethod)
	if authMethod == "" {
		authMethod = "none"
	}
	switch authMethod {
	case "none", "client_secret_post", "client_secret_basic":
	default:
		return nil, fmt.Errorf("%w: unsupported token_endpoint_auth_method", ErrOAuthInvalidRequest)
	}

	clientID, err := randomPrefixedToken("ps_client_", 16)
	if err != nil {
		return nil, err
	}

	var clientSecret, secretHash string
	if authMethod != "none" {
		clientSecret, err = randomPrefixedToken("ps_secret_", 24)
		if err != nil {
			return nil, err
		}
		secretHash = hashToken(clientSecret)
	}

	urisJSON, err := json.Marshal(cleanURIs)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO oauth_clients (client_id, client_secret_hash, client_name, redirect_uris_json, token_endpoint_auth_method, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, clientID, secretHash, strings.TrimSpace(clientName), string(urisJSON), authMethod, now); err != nil {
		return nil, err
	}

	return &OAuthClient{
		ClientID:                clientID,
		ClientSecret:            clientSecret,
		ClientSecretHash:        secretHash,
		ClientName:              strings.TrimSpace(clientName),
		RedirectURIs:            cleanURIs,
		TokenEndpointAuthMethod: authMethod,
		CreatedAt:               now.Unix(),
	}, nil
}

func (s *OAuthService) GetClient(ctx context.Context, clientID string) (*OAuthClient, error) {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return nil, ErrOAuthInvalidClient
	}
	if s.staticID != "" && subtle.ConstantTimeCompare([]byte(clientID), []byte(s.staticID)) == 1 {
		method := "none"
		secretHash := ""
		if s.staticSecret != "" {
			method = "client_secret_post"
			secretHash = hashToken(s.staticSecret)
		}
		return &OAuthClient{
			ClientID:                s.staticID,
			ClientSecretHash:        secretHash,
			ClientName:              "Configured OAuth Client",
			TokenEndpointAuthMethod: method,
			IsStatic:                true,
		}, nil
	}

	var secretHash, name, urisJSON, authMethod string
	err := s.db.QueryRowContext(ctx, `
		SELECT client_secret_hash, client_name, redirect_uris_json, token_endpoint_auth_method
		FROM oauth_clients
		WHERE client_id = ?
	`, clientID).Scan(&secretHash, &name, &urisJSON, &authMethod)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrOAuthInvalidClient
	}
	if err != nil {
		return nil, err
	}
	var uris []string
	if err := json.Unmarshal([]byte(urisJSON), &uris); err != nil {
		return nil, err
	}
	return &OAuthClient{
		ClientID:                clientID,
		ClientSecretHash:        secretHash,
		ClientName:              name,
		RedirectURIs:            uris,
		TokenEndpointAuthMethod: authMethod,
	}, nil
}

func (s *OAuthService) ValidateRedirectURI(client *OAuthClient, redirectURI string) bool {
	redirectURI = strings.TrimSpace(redirectURI)
	if !isValidRedirectURI(redirectURI) {
		return false
	}
	if client.IsStatic {
		return isAllowedStaticRedirectURI(redirectURI)
	}
	for _, allowed := range client.RedirectURIs {
		if allowed == redirectURI {
			return true
		}
	}
	return false
}

func (s *OAuthService) VerifyClientSecret(client *OAuthClient, secret string) bool {
	if client.TokenEndpointAuthMethod == "none" && client.ClientSecretHash == "" {
		return true
	}
	if secret == "" || client.ClientSecretHash == "" {
		return false
	}
	gotHash := hashToken(secret)
	return subtle.ConstantTimeCompare([]byte(gotHash), []byte(client.ClientSecretHash)) == 1
}

func (s *OAuthService) CreateAuthCode(ctx context.Context, clientID, redirectURI, codeChallenge, codeChallengeMethod, scope, resource string) (string, error) {
	code, err := randomPrefixedToken("ps_code_", 24)
	if err != nil {
		return "", err
	}
	expiresAt := time.Now().UTC().Add(oauthCodeTTL)
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO oauth_codes (code_hash, client_id, redirect_uri, code_challenge, code_challenge_method, scope, resource, expires_at, used)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)
	`, hashToken(code), clientID, redirectURI, codeChallenge, codeChallengeMethod, scope, resource, expiresAt)
	if err != nil {
		return "", err
	}
	return code, nil
}

func (s *OAuthService) ExchangeAuthCode(ctx context.Context, client *OAuthClient, code, redirectURI, codeVerifier string) (*OAuthTokenResponse, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, ErrOAuthInvalidGrant
	}
	codeHash := hashToken(code)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var storedClientID, storedRedirectURI, challenge, challengeMethod, scope, resource string
	var expiresAt time.Time
	var used int
	err = tx.QueryRowContext(ctx, `
		SELECT client_id, redirect_uri, code_challenge, code_challenge_method, scope, resource, expires_at, used
		FROM oauth_codes
		WHERE code_hash = ?
	`, codeHash).Scan(&storedClientID, &storedRedirectURI, &challenge, &challengeMethod, &scope, &resource, &expiresAt, &used)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrOAuthInvalidGrant
	}
	if err != nil {
		return nil, err
	}

	if used != 0 || time.Now().UTC().After(expiresAt) {
		return nil, ErrOAuthInvalidGrant
	}
	if storedClientID != client.ClientID || storedRedirectURI != redirectURI {
		return nil, ErrOAuthInvalidGrant
	}
	if challenge != "" || client.TokenEndpointAuthMethod == "none" {
		if !verifyPKCE(challenge, challengeMethod, codeVerifier) {
			return nil, ErrOAuthInvalidGrant
		}
	}

	res, err := tx.ExecContext(ctx, `UPDATE oauth_codes SET used = 1 WHERE code_hash = ? AND used = 0`, codeHash)
	if err != nil {
		return nil, err
	}
	affected, _ := res.RowsAffected()
	if affected != 1 {
		return nil, ErrOAuthInvalidGrant
	}

	tokResp, err := s.issueTokenPairTx(ctx, tx, client.ClientID, scope, resource)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return tokResp, nil
}

func (s *OAuthService) RefreshAccessToken(ctx context.Context, client *OAuthClient, refreshToken string) (*OAuthTokenResponse, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return nil, ErrOAuthInvalidGrant
	}
	refreshHash := hashToken(refreshToken)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var storedClientID, scope, resource string
	var expiresAt time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT client_id, scope, resource, expires_at
		FROM oauth_tokens
		WHERE token_hash = ? AND token_type = 'refresh'
	`, refreshHash).Scan(&storedClientID, &scope, &resource, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrOAuthInvalidGrant
	}
	if err != nil {
		return nil, err
	}
	if storedClientID != client.ClientID || time.Now().UTC().After(expiresAt) {
		return nil, ErrOAuthInvalidGrant
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM oauth_tokens WHERE token_hash = ?`, refreshHash); err != nil {
		return nil, err
	}

	tokResp, err := s.issueTokenPairTx(ctx, tx, client.ClientID, scope, resource)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return tokResp, nil
}

func (s *OAuthService) ValidateAccessToken(ctx context.Context, token string) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}
	var expiresAt time.Time
	err := s.db.QueryRowContext(ctx, `
		SELECT expires_at
		FROM oauth_tokens
		WHERE token_hash = ? AND token_type = 'access'
	`, hashToken(token)).Scan(&expiresAt)
	if err != nil {
		return false
	}
	return time.Now().UTC().Before(expiresAt)
}

func (s *OAuthService) issueTokenPairTx(ctx context.Context, tx *sql.Tx, clientID, scope, resource string) (*OAuthTokenResponse, error) {
	accessToken, err := randomPrefixedToken("ps_at_", 32)
	if err != nil {
		return nil, err
	}
	refreshToken, err := randomPrefixedToken("ps_rt_", 32)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	accessExp := now.Add(oauthAccessTokenTTL)
	refreshExp := now.Add(oauthRefreshTokenTTL)

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO oauth_tokens (token_hash, token_type, client_id, scope, resource, expires_at, created_at)
		VALUES (?, 'access', ?, ?, ?, ?, ?)
	`, hashToken(accessToken), clientID, scope, resource, accessExp, now); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO oauth_tokens (token_hash, token_type, client_id, scope, resource, expires_at, created_at)
		VALUES (?, 'refresh', ?, ?, ?, ?, ?)
	`, hashToken(refreshToken), clientID, scope, resource, refreshExp, now); err != nil {
		return nil, err
	}

	if strings.TrimSpace(scope) == "" {
		scope = DefaultMCPScope
	}
	return &OAuthTokenResponse{
		AccessToken:  accessToken,
		TokenType:    "Bearer",
		ExpiresIn:    int64(oauthAccessTokenTTL.Seconds()),
		RefreshToken: refreshToken,
		Scope:        scope,
	}, nil
}

func verifyPKCE(challenge, method, verifier string) bool {
	if challenge == "" || verifier == "" {
		return false
	}
	if method != "" && method != "S256" {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(computed), []byte(challenge)) == 1
}

func isValidRedirectURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	if u.Scheme == "http" {
		host := strings.ToLower(u.Hostname())
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	}
	return false
}

func isAllowedStaticRedirectURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "https" && host == "oauth-redirect.googleusercontent.com" {
		return true
	}
	if u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1") {
		return true
	}
	return false
}

func randomPrefixedToken(prefix string, numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
