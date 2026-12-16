package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/url"
	"slices"
	"strings"
	"time"

	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/pg"
)

// Error is an OAuth error answer (RFC 6749 §5.2): a code from the spec and
// a description for developers.
type Error struct {
	Code        string `json:"error"`
	Description string `json:"error_description,omitempty"`
	// Status is the HTTP status (400 unless said otherwise).
	Status int `json:"-"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Description }

func oauthError(code, description string) *Error {
	return &Error{Code: code, Description: description, Status: 400}
}

// Registration is what an app sends to register itself (RFC 7591).
type Registration struct {
	RedirectURIs            []string `json:"redirect_uris"`
	ClientName              string   `json:"client_name"`
	ClientURI               string   `json:"client_uri"`
	LogoURI                 string   `json:"logo_uri"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	Scope                   string   `json:"scope"`
	SoftwareID              string   `json:"software_id"`
	SoftwareVersion         string   `json:"software_version"`
}

// Registered is the answer to a registration: the app's id and, for an app
// that can keep a secret, its secret (shown once; only its hash is kept).
type Registered struct {
	ClientID                string   `json:"client_id"`
	ClientSecret            string   `json:"client_secret,omitempty"`
	ClientSecretExpiresAt   *int     `json:"client_secret_expires_at,omitempty"`
	Scope                   string   `json:"scope"`
	ClientIDIssuedAt        int64    `json:"client_id_issued_at"`
	ClientName              string   `json:"client_name,omitempty"`
	ClientURI               string   `json:"client_uri,omitempty"`
	LogoURI                 string   `json:"logo_uri,omitempty"`
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	ApplicationType         string   `json:"application_type"`
	DPoPBoundAccessTokens   bool     `json:"dpop_bound_access_tokens"`
	Resources               []string `json:"resources"`
}

var authMethods = []string{"none", "client_secret_basic", "client_secret_post"}

// Register stores a new app. Anyone may register (that is how AI apps
// connect); nothing is reachable until the person presses Allow.
func (s *Server) Register(ctx context.Context, in Registration) (*Registered, error) {
	if len(in.RedirectURIs) == 0 {
		return nil, oauthError("invalid_redirect_uri", "redirect_uris is required")
	}
	native := false
	for _, uri := range in.RedirectURIs {
		kind, err := redirectKind(uri)
		if err != nil {
			return nil, err
		}
		native = native || kind != "web"
	}
	method := in.TokenEndpointAuthMethod
	if method == "" {
		method = "client_secret_basic"
	}
	if !slices.Contains(authMethods, method) {
		return nil, oauthError("invalid_client_metadata", "token_endpoint_auth_method must be none, client_secret_basic or client_secret_post")
	}
	grants := in.GrantTypes
	if len(grants) == 0 {
		grants = []string{"authorization_code"}
	}
	for _, g := range grants {
		if g != "authorization_code" && g != "refresh_token" {
			return nil, oauthError("invalid_client_metadata", "grant_types may only be authorization_code and refresh_token")
		}
	}
	responses := in.ResponseTypes
	if len(responses) == 0 {
		responses = []string{"code"}
	}
	if len(responses) != 1 || responses[0] != "code" {
		return nil, oauthError("invalid_client_metadata", "response_types may only be code")
	}
	scopes := Scopes
	if in.Scope != "" {
		scopes = strings.Fields(in.Scope)
		for _, sc := range scopes {
			if !slices.Contains(Scopes, sc) {
				return nil, oauthError("invalid_client_metadata", "unknown scope "+sc)
			}
		}
	}
	appType := "web"
	if native {
		appType = "native"
	}

	var secret, secretHash *string
	if method != "none" {
		plain := randomLetters(32)
		hashed := HashToken(plain)
		secret, secretHash = &plain, &hashed
	}
	now := time.Now()
	client := models.OAuthClient{
		Name:         nonEmpty(limit(in.ClientName, 200)),
		URI:          nonEmpty(limit(in.ClientURI, 500)),
		LogoURI:      nonEmpty(limit(in.LogoURI, 500)),
		SecretHash:   secretHash,
		AuthMethod:   method,
		RedirectURIs: pg.Strings(in.RedirectURIs),
		GrantTypes:   pg.Strings(grants),
		Scopes:       pg.Strings(scopes),
	}
	if err := model.Create(ctx, &client); err != nil {
		return nil, err
	}
	clientID := client.ID.String()
	out := &Registered{
		ClientID:                clientID,
		Scope:                   strings.Join(scopes, " "),
		ClientIDIssuedAt:        now.Unix(),
		ClientName:              in.ClientName,
		ClientURI:               in.ClientURI,
		LogoURI:                 in.LogoURI,
		RedirectURIs:            in.RedirectURIs,
		TokenEndpointAuthMethod: method,
		GrantTypes:              grants,
		ResponseTypes:           responses,
		ApplicationType:         appType,
		Resources:               []string{s.Resource},
	}
	if secret != nil {
		zero := 0
		out.ClientSecret, out.ClientSecretExpiresAt = *secret, &zero
	}
	return out, nil
}

// redirectKind checks a redirect address an app registers: https, http to
// this computer (loopback), or an app's own scheme (cursor://…). It answers
// "web", "loopback" or "app".
func redirectKind(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Fragment != "" {
		return "", oauthError("invalid_redirect_uri", "each redirect_uri must be an absolute address without a #fragment")
	}
	switch u.Scheme {
	case "https":
		if u.Host == "" {
			return "", oauthError("invalid_redirect_uri", "an https redirect_uri needs a host")
		}
		if isLoopback(u.Hostname()) {
			return "loopback", nil
		}
		return "web", nil
	case "http":
		if !isLoopback(u.Hostname()) {
			return "", oauthError("invalid_redirect_uri", "http redirect_uris must be on this computer (localhost, 127.0.0.1 or [::1])")
		}
		return "loopback", nil
	case "javascript", "data", "file", "vbscript":
		return "", oauthError("invalid_redirect_uri", "that redirect_uri scheme is not allowed")
	}
	return "app", nil
}

func isLoopback(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// Client is a registered app, as the flows need it.
type Client struct {
	models.OAuthClient
	// ClientID is the id as the app sends it.
	ClientID string
}

// FindClient returns a registered app, or nil (an id that isn't one of ours
// is simply unknown).
func FindClient(ctx context.Context, clientID string) (*Client, error) {
	id, err := uuid.Parse(clientID)
	if err != nil {
		return nil, nil
	}
	row, err := model.Find[models.OAuthClient](ctx, id)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &Client{OAuthClient: row, ClientID: row.ID.String()}, nil
}

// DisplayName is the name the app registered with, trimmed to 80 characters; "" when none.
func (c *Client) DisplayName() string {
	if c.Name == nil {
		return ""
	}
	return limit(strings.TrimSpace(*c.Name), 80)
}

// allows reports whether the app registered this grant type.
func (c *Client) allows(grant string) bool {
	return slices.Contains(c.GrantTypes, grant)
}

// scopes is what the app may ask for.
func (c *Client) scopes() []string {
	return c.Scopes
}

// public reports an app that keeps no secret (it proves itself by PKCE alone).
func (c *Client) public() bool {
	return c.AuthMethod == "none" || c.SecretHash == nil
}

// checkSecret compares a presented secret with the stored hash in constant time.
func (c *Client) checkSecret(secret string) bool {
	if c.SecretHash == nil || secret == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(HashToken(secret)), []byte(*c.SecretHash)) == 1
}

// UnusedClientAge is how long a registered app nobody allowed is kept: a
// sign-in left half done, or a "Don't allow", can still be finished in that time.
const UnusedClientAge = 30 * 24 * time.Hour

// SweepUnusedClients deletes registered apps no one ever allowed, older than
// UnusedClientAge, and says how many. `allowed_at` marks an app once allowed
// (Disconnect stamps it too), so an app that was in use keeps its id.
func SweepUnusedClients(ctx context.Context, now time.Time) (int64, error) {
	res, err := db.Exec(ctx, `
		delete from app.oauth_clients c
		where c.created_at < ? and c.allowed_at is null
			and not exists (select 1 from app.oauth_consents o where o.client_id = c.id)`,
		now.Add(-UnusedClientAge))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DeleteExpiredRefreshTokens drops refresh tokens past their expiry: each
// refresh leaves a spent one behind, and an expired one is refused anyway, so
// reuse detection doesn't need it.
func DeleteExpiredRefreshTokens(ctx context.Context, now time.Time) (int64, error) {
	res, err := db.Exec(ctx, `delete from app.oauth_refresh_tokens where expires_at < ?`, now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// HashToken is how refresh tokens, codes and client secrets are stored:
// base64url SHA-256 without padding.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// randomLetters is n random letters (secrets, codes and tokens).
func randomLetters(n int) string {
	b := make([]byte, n)
	// Rejection sampling keeps every letter equally likely.
	for i := 0; i < n; {
		var one [1]byte
		if _, err := rand.Read(one[:]); err != nil {
			panic(err)
		}
		if int(one[0]) < 256-256%len(letters) {
			b[i] = letters[int(one[0])%len(letters)]
			i++
		}
	}
	return string(b)
}

// nonEmpty is s, or nil when it is empty.
func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func limit(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
