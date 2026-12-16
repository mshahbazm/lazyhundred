package oauth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// Signing keys live in app.oauth_keys: Ed25519 (alg EdDSA), the key id is the
// row's id, the public key is a JWK, and the private key is a JWK encrypted
// with APP_KEY by the framework (crypt.Encrypted). The newest key signs; a
// new one is made when there is none.

// jwk is the JSON Web Key form of an Ed25519 key (RFC 8037).
type jwk struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	D   string `json:"d,omitempty"`
}

// publicKey is a verifying key with its id.
type publicKey struct {
	ID  string
	Key ed25519.PublicKey
	JWK json.RawMessage
}

// keyRing holds the keys in memory; it reads app.oauth_keys again when a
// token names a key it doesn't have (one another process made).
type keyRing struct {
	mu      sync.Mutex
	public  map[string]publicKey
	order   []string // newest first, for the JWKS document
	signing *signingKey
	loaded  time.Time
}

type signingKey struct {
	ID  string
	Key ed25519.PrivateKey
}

type keyRow struct {
	ID        string `db:"id"`
	PublicKey string `db:"public_key"`
}

// reloadEvery bounds how stale the ring may get; an unknown key id reloads at once (at most this often too).
const reloadEvery = time.Minute

// load reads the public keys (never the private ones: those only for signing).
func (k *keyRing) load(ctx context.Context) error {
	rows, err := db.Select[keyRow](ctx, `select id::text as id, public_key from app.oauth_keys order by created_at desc, id desc`)
	if err != nil {
		return err
	}
	public := make(map[string]publicKey, len(rows))
	order := make([]string, 0, len(rows))
	for _, row := range rows {
		var key jwk
		if err := json.Unmarshal([]byte(row.PublicKey), &key); err != nil || key.Kty != "OKP" || key.Crv != "Ed25519" {
			continue
		}
		x, err := base64.RawURLEncoding.DecodeString(key.X)
		if err != nil || len(x) != ed25519.PublicKeySize {
			continue
		}
		doc, _ := json.Marshal(map[string]string{"kty": key.Kty, "crv": key.Crv, "x": key.X, "alg": "EdDSA", "use": "sig", "kid": row.ID})
		public[row.ID] = publicKey{ID: row.ID, Key: ed25519.PublicKey(x), JWK: doc}
		order = append(order, row.ID)
	}
	k.public, k.order, k.loaded = public, order, time.Now()
	return nil
}

// verifier returns the public key with this id, reloading once if it is unknown.
func (k *keyRing) verifier(ctx context.Context, kid string) (ed25519.PublicKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if key, ok := k.public[kid]; ok {
		return key.Key, nil
	}
	if time.Since(k.loaded) < reloadEvery && k.public != nil {
		return nil, errUnknownKey
	}
	if err := k.load(ctx); err != nil {
		return nil, err
	}
	if key, ok := k.public[kid]; ok {
		return key.Key, nil
	}
	return nil, errUnknownKey
}

var errUnknownKey = errors.New("oauth: unknown signing key")

// jwks is the public key set (RFC 7517) apps verify our tokens with.
func (k *keyRing) jwks(ctx context.Context) ([]json.RawMessage, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.public == nil || time.Since(k.loaded) > reloadEvery {
		if err := k.load(ctx); err != nil {
			return nil, err
		}
	}
	keys := make([]json.RawMessage, 0, len(k.order))
	for _, id := range k.order {
		keys = append(keys, k.public[id].JWK)
	}
	return keys, nil
}

// signer returns the key new tokens are signed with: the newest, made (and
// stored) when there is none.
func (k *keyRing) signer(ctx context.Context) (*signingKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.signing != nil && time.Since(k.loaded) < reloadEvery {
		return k.signing, nil
	}
	row, err := model.Query[models.OAuthKey]().OrderByDesc("created_at").OrderByDesc("id").First(ctx)
	var key *signingKey
	switch {
	case db.IsNotFound(err):
		key, err = create(ctx)
	case err == nil:
		key, err = open(row)
	}
	if err != nil {
		return nil, err
	}
	if err := k.load(ctx); err != nil {
		return nil, err
	}
	k.signing = key
	return key, nil
}

// open reads a stored private key (the framework decrypted it on load).
func open(row models.OAuthKey) (*signingKey, error) {
	var key jwk
	if err := json.Unmarshal([]byte(row.PrivateKey.Value), &key); err != nil || key.Crv != "Ed25519" {
		return nil, fmt.Errorf("oauth: key %s is not an Ed25519 key", row.ID)
	}
	seed, err := base64.RawURLEncoding.DecodeString(key.D)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("oauth: key %s: bad private key", row.ID)
	}
	return &signingKey{ID: row.ID.String(), Key: ed25519.NewKeyFromSeed(seed)}, nil
}

// create makes a key and stores it, the private half encrypted.
func create(ctx context.Context) (*signingKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	x := base64.RawURLEncoding.EncodeToString(pub)
	public, _ := json.Marshal(jwk{Kty: "OKP", Crv: "Ed25519", X: x})
	private, _ := json.Marshal(jwk{Kty: "OKP", Crv: "Ed25519", X: x, D: base64.RawURLEncoding.EncodeToString(priv.Seed())})
	row := models.OAuthKey{PublicKey: string(public), PrivateKey: crypt.NewEncrypted(string(private))}
	if err := model.Create(ctx, &row); err != nil {
		return nil, err
	}
	return &signingKey{ID: row.ID.String(), Key: priv}, nil
}
