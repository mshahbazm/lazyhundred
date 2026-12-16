package oauth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/pg"
	"uuid"
)

// TokenRequest is a token endpoint request: the form fields, and the app's
// credentials from HTTP Basic if it sent them.
type TokenRequest struct {
	GrantType    string
	Code         string
	RedirectURI  string
	CodeVerifier string
	RefreshToken string
	Scope        string
	Resources    []string
	ClientID     string
	ClientSecret string
	// Basic says the credentials came in the Authorization header.
	Basic bool
	// DPoP says the app sent a DPoP proof: refused, we issue bearer tokens only.
	DPoP bool
}

// Tokens is the token endpoint's answer (RFC 6749 §5.1).
type Tokens struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope"`
	IDToken      string `json:"id_token,omitempty"`
}

// Token answers the token endpoint: an authorization code or a refresh token
// for new tokens.
func (s *Server) Token(ctx context.Context, in TokenRequest) (*Tokens, error) {
	if in.DPoP {
		return nil, oauthError("invalid_request", "DPoP is not supported: use a bearer token")
	}
	for _, resource := range in.Resources {
		if resource != "" && !sameResource(resource, s.Resource) {
			return nil, oauthError("invalid_target", "the only resource is "+s.Resource)
		}
	}
	client, err := authenticate(ctx, in)
	if err != nil {
		return nil, err
	}
	switch in.GrantType {
	case "authorization_code":
		return s.exchangeCode(ctx, client, in)
	case "refresh_token":
		return s.refresh(ctx, client, in)
	}
	return nil, oauthError("unsupported_grant_type", "grant_type must be authorization_code or refresh_token")
}

// authenticate finds the app and checks its secret, if it has one.
func authenticate(ctx context.Context, in TokenRequest) (*Client, error) {
	client, err := FindClient(ctx, in.ClientID)
	if err != nil {
		return nil, err
	}
	bad := &Error{Code: "invalid_client", Description: "unknown client or wrong secret", Status: 401}
	if client == nil {
		return nil, bad
	}
	if client.public() {
		if in.ClientSecret != "" {
			return nil, bad
		}
		return client, nil
	}
	if (client.AuthMethod == "client_secret_basic") != in.Basic || !client.checkSecret(in.ClientSecret) {
		return nil, bad
	}
	return client, nil
}

func (s *Server) exchangeCode(ctx context.Context, client *Client, in TokenRequest) (*Tokens, error) {
	if !client.allows("authorization_code") {
		return nil, oauthError("unauthorized_client", "the app did not register authorization_code")
	}
	invalid := oauthError("invalid_grant", "the code is wrong, used or expired")
	if in.Code == "" {
		return nil, invalid
	}
	// A code works once: the first exchange spends it (atomically, so two
	// racing can't both pass), whatever comes of the checks below.
	key := codeKey(in.Code)
	pending, found, err := cache.Get[pendingCode](ctx, key)
	if err != nil || !found {
		return nil, cmpErr(err, invalid)
	}
	if first, err := cache.Add(ctx, "spent:"+key, true, CodeLifetime); err != nil || !first {
		return nil, cmpErr(err, invalid)
	}
	if err := cache.Forget(ctx, key); err != nil {
		return nil, err
	}
	redirectOK := pending.RedirectURI == in.RedirectURI || (!pending.RedirectGiven && in.RedirectURI == "")
	if pending.ClientID != client.ClientID || !redirectOK || !pkceMatches(pending.CodeChallenge, in.CodeVerifier) {
		return nil, invalid
	}
	user, err := model.Find[models.User](ctx, uuid.MustParse(pending.UserID))
	if db.IsNotFound(err) {
		return nil, invalid
	} else if err != nil {
		return nil, err
	}
	// Disconnected since the code was given: no tokens (and none to revive
	// later, should the person connect the app again).
	if allowed, err := allowedSince(ctx, user.ID, client.ID, pending.AuthTime); err != nil || !allowed {
		return nil, cmpErr(err, invalid)
	}
	return s.issue(ctx, client, &user, pending.Scopes, pending.AuthTime, pending.Nonce)
}

// pkceMatches checks a code verifier against its S256 challenge (RFC 7636).
func pkceMatches(challenge, verifier string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}

// reuseGrace is how long after a refresh the old refresh token may be sent
// again without that counting as theft (an app retrying a refresh whose
// answer it lost): it is refused, but the new token stays good.
const reuseGrace = 30 * time.Second

func (s *Server) refresh(ctx context.Context, client *Client, in TokenRequest) (*Tokens, error) {
	if !client.allows("refresh_token") {
		return nil, oauthError("unauthorized_client", "the app did not register refresh_token")
	}
	invalid := oauthError("invalid_grant", "invalid refresh token")
	if in.RefreshToken == "" {
		return nil, invalid
	}
	row, err := model.Query[models.OAuthRefreshToken]().Where("token_hash", "=", HashToken(in.RefreshToken)).First(ctx)
	if db.IsNotFound(err) {
		return nil, invalid
	} else if err != nil {
		return nil, err
	}
	now := time.Now()
	if row.ClientID != client.ID || row.ExpiresAt.Before(now) {
		return nil, invalid
	}
	if row.RevokedAt != nil {
		// A refresh token used twice may be stolen: every token of the family
		// goes, unless it is the app retrying within moments of a refresh.
		if row.RotatedAt == nil || now.Sub(*row.RotatedAt) > reuseGrace {
			if _, err := db.Exec(ctx, `delete from app.oauth_refresh_tokens where client_id = ? and user_id = ?`, row.ClientID, row.UserID); err != nil {
				return nil, err
			}
		}
		return nil, invalid
	}
	scopes := []string(row.Scopes)
	if in.Scope != "" {
		scopes = strings.Fields(in.Scope)
		for _, sc := range scopes {
			if !slices.Contains(row.Scopes, sc) {
				return nil, oauthError("invalid_scope", "scope "+sc+" was not granted")
			}
		}
	}
	// Rotate: the old token is spent only if nobody spent it first.
	res, err := db.Exec(ctx, `update app.oauth_refresh_tokens set revoked_at = ?, rotated_at = ?, updated_at = ? where id = ? and revoked_at is null`, now, now, now, row.ID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, invalid
	}
	user, err := model.Find[models.User](ctx, row.UserID)
	if db.IsNotFound(err) {
		return nil, invalid
	} else if err != nil {
		return nil, err
	}
	// The app must still be allowed, by the consent this token was given
	// under: one from before a Disconnect never works again.
	if allowed, err := allowedSince(ctx, user.ID, client.ID, row.CreatedAt); err != nil || !allowed {
		return nil, cmpErr(err, invalid)
	}
	return s.issue(ctx, client, &user, scopes, row.AuthTime, "") // no nonce on refresh (OIDC Core 12.2)
}

// issue makes the tokens: always an access token for the MCP; an ID token
// with openid; a refresh token with offline_access, for an app that
// registered the refresh grant. nonce is the authorize request's, for the
// ID token.
func (s *Server) issue(ctx context.Context, client *Client, user *models.User, scopes []string, authTime time.Time, nonce string) (*Tokens, error) {
	now := time.Now()
	access, err := s.keys.sign(ctx, "at+jwt", accessClaims{
		Iss:      s.Issuer,
		Sub:      user.ID.String(),
		Aud:      audience{s.Resource},
		Azp:      client.ClientID,
		ClientID: client.ClientID,
		Scope:    strings.Join(scopes, " "),
		Iat:      now.Unix(),
		Exp:      now.Add(AccessTokenLifetime).Unix(),
		Jti:      randomLetters(32),
	})
	if err != nil {
		return nil, err
	}
	out := &Tokens{AccessToken: access, TokenType: "Bearer", ExpiresIn: int(AccessTokenLifetime.Seconds()), Scope: strings.Join(scopes, " ")}
	if slices.Contains(scopes, "openid") {
		if out.IDToken, err = s.idToken(ctx, client, user, scopes, authTime, now, nonce); err != nil {
			return nil, err
		}
	}
	if slices.Contains(scopes, "offline_access") && client.allows("refresh_token") {
		token := randomLetters(32)
		row := models.OAuthRefreshToken{
			UserID:    user.ID,
			ClientID:  client.ID,
			TokenHash: HashToken(token),
			Scopes:    pg.Strings(scopes),
			AuthTime:  authTime,
			ExpiresAt: now.Add(RefreshTokenLifetime),
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := model.Create(ctx, &row); err != nil {
			return nil, err
		}
		out.RefreshToken = token
	}
	return out, nil
}

// idToken is the OpenID Connect ID token: who signed in, for the app itself.
func (s *Server) idToken(ctx context.Context, client *Client, user *models.User, scopes []string, authTime, now time.Time, nonce string) (string, error) {
	claims := map[string]any{
		"iss":       s.Issuer,
		"sub":       user.ID.String(),
		"aud":       client.ClientID,
		"azp":       client.ClientID,
		"iat":       now.Unix(),
		"exp":       now.Add(AccessTokenLifetime).Unix(),
		"auth_time": authTime.Unix(),
	}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	if slices.Contains(scopes, "email") {
		// Every address on an account was proven at sign-in (a code sent
		// to it, or Google's word).
		claims["email"], claims["email_verified"] = user.Email, true
	}
	if slices.Contains(scopes, "profile") {
		claims["name"] = user.Name
		if user.Image != nil {
			claims["picture"] = *user.Image
		}
	}
	return s.keys.sign(ctx, "JWT", claims)
}

// Revoke ends a refresh token (RFC 7009). An unknown token is no error: the
// answer never says whether a token existed. Access tokens live an hour and
// end at once with Disconnect, so revoking one is a no-op.
func (s *Server) Revoke(ctx context.Context, in TokenRequest, token string) error {
	client, err := authenticate(ctx, in)
	if err != nil {
		return err
	}
	if token == "" {
		return oauthError("invalid_request", "token is required")
	}
	_, err = db.Exec(ctx, `update app.oauth_refresh_tokens set revoked_at = now(), updated_at = now() where token_hash = ? and client_id = ? and revoked_at is null`,
		HashToken(token), client.ID)
	return err
}

// cmpErr is err when there is one, else the refusal.
func cmpErr(err error, refusal *Error) error {
	if err != nil {
		return err
	}
	return refusal
}

// AsError returns err as an OAuth error, if it is one.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
