package oauth

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Compact JWS with EdDSA only: the one algorithm our keys use, so nothing
// else (none, HS256 with a public key…) is ever accepted.

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ,omitempty"`
	Kid string `json:"kid"`
}

var errBadToken = errors.New("oauth: invalid token")

// sign makes a JWT of claims with the current signing key.
func (k *keyRing) sign(ctx context.Context, typ string, claims any) (string, error) {
	key, err := k.signer(ctx)
	if err != nil {
		return "", err
	}
	header, _ := json.Marshal(jwtHeader{Alg: "EdDSA", Typ: typ, Kid: key.ID})
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signing := b64(header) + "." + b64(payload)
	return signing + "." + b64(ed25519.Sign(key.Key, []byte(signing))), nil
}

// verify checks a JWT's signature against our keys and decodes its claims.
// The caller checks what the claims must say.
func (k *keyRing) verify(ctx context.Context, token string, claims any) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return errBadToken
	}
	var header jwtHeader
	if err := unb64JSON(parts[0], &header); err != nil || header.Alg != "EdDSA" || header.Kid == "" {
		return errBadToken
	}
	key, err := k.verifier(ctx, header.Kid)
	if errors.Is(err, errUnknownKey) {
		return errBadToken
	} else if err != nil {
		return err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !ed25519.Verify(key, []byte(parts[0]+"."+parts[1]), sig) {
		return errBadToken
	}
	if err := unb64JSON(parts[1], claims); err != nil {
		return errBadToken
	}
	return nil
}

// LooksLikeJWT tells an AI app's access token (a JWT) from the extension's
// bearer tokens (lht_…, no dots).
func LooksLikeJWT(token string) bool {
	return strings.Count(token, ".") == 2 && strings.HasPrefix(token, "eyJ")
}

// accessClaims are an access token's claims (RFC 9068).
type accessClaims struct {
	Iss      string   `json:"iss"`
	Sub      string   `json:"sub"`
	Aud      audience `json:"aud"`
	Azp      string   `json:"azp,omitempty"`
	ClientID string   `json:"client_id,omitempty"`
	Scope    string   `json:"scope,omitempty"`
	Iat      int64    `json:"iat"`
	Exp      int64    `json:"exp"`
	Jti      string   `json:"jti,omitempty"`
}

// audience is a JWT "aud": one string or a list.
type audience []string

func (a audience) MarshalJSON() ([]byte, error) {
	if len(a) == 1 {
		return json.Marshal(a[0])
	}
	return json.Marshal([]string(a))
}

func (a *audience) UnmarshalJSON(data []byte) error {
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		*a = audience{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return err
	}
	*a = many
	return nil
}

func (a audience) has(v string) bool {
	for _, s := range a {
		if s == v {
			return true
		}
	}
	return false
}

// TokenClaims is who an access token acts for.
type TokenClaims struct {
	UserID   string
	ClientID string
	IssuedAt time.Time
}

// VerifyAccessToken checks an AI app's access token: our signature, our
// issuer, for the MCP, not expired, naming its app. It says nothing about
// whether the person still allows the app (Agent does).
func (s *Server) VerifyAccessToken(ctx context.Context, token string, now time.Time) (*TokenClaims, error) {
	var c accessClaims
	if err := s.keys.verify(ctx, token, &c); err != nil {
		return nil, err
	}
	if c.Iss != s.Issuer || !c.Aud.has(s.Resource) || c.Exp <= now.Unix() || c.Sub == "" || c.Azp == "" {
		return nil, errBadToken
	}
	client := c.Azp
	if client == "" {
		client = c.ClientID
	}
	return &TokenClaims{UserID: c.Sub, ClientID: client, IssuedAt: time.Unix(c.Iat, 0)}, nil
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func unb64JSON(s string, v any) error {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}
