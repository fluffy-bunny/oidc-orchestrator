package oauth2

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jws"
)

// IClaims is a flexible key-value bag for JWT claims.
type IClaims interface {
	Get(key string) interface{}
	Set(key string, value interface{})
	Claims() map[string]interface{}
}

type mapClaims struct {
	data map[string]interface{}
}

// NewClaims returns an empty IClaims instance.
func NewClaims() IClaims {
	return &mapClaims{data: make(map[string]interface{})}
}

func (c *mapClaims) Get(key string) interface{} {
	v := c.data[key]
	// Wrap nested maps so callers can type-assert to IClaims.
	if m, ok := v.(map[string]interface{}); ok {
		return &mapClaims{data: m}
	}
	return v
}

func (c *mapClaims) Set(key string, value interface{}) {
	// Store IClaims as its underlying map so it round-trips through JSON correctly.
	if ic, ok := value.(IClaims); ok {
		c.data[key] = ic.Claims()
		return
	}
	c.data[key] = value
}

func (c *mapClaims) Claims() map[string]interface{} {
	return c.data
}

// PublicJwk is the public JWK representation served by the JWKS endpoint.
type PublicJwk struct {
	Alg string `json:"alg"`
	Crv string `json:"crv"`
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Use string `json:"use"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

// JWKSKeys is the JSON body returned by the JWKS endpoint.
type JWKSKeys struct {
	Keys []PublicJwk `json:"keys"`
}

// SigningKey holds a loaded EC signing key pair.
type SigningKey struct {
	Kid        string
	PublicJwk  PublicJwk
	privateJwk jwk.Key
	publicJwk  jwk.Key
}

// defaultKey is the package-level signing key set by LoadSigningKey.
var defaultKey *SigningKey

// LoadSigningKey reads the first key entry from the JSON file at path and
// registers it as the default key for MintToken / ValidateToken.
func LoadSigningKey(path string) (*SigningKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("LoadSigningKey read %s: %w", path, err)
	}

	type entry struct {
		Kid        string          `json:"kid"`
		PublicJwkF PublicJwk       `json:"public_jwk"`
		PrivateJwk json.RawMessage `json:"private_jwk"`
	}
	var entries []entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("LoadSigningKey parse: %w", err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("LoadSigningKey: no keys found in %s", path)
	}
	e := entries[0]

	privJwk, err := jwk.ParseKey(e.PrivateJwk)
	if err != nil {
		return nil, fmt.Errorf("LoadSigningKey parse private jwk: %w", err)
	}
	if err := privJwk.Set(jwk.KeyIDKey, e.Kid); err != nil {
		return nil, fmt.Errorf("LoadSigningKey set kid: %w", err)
	}
	if err := privJwk.Set(jwk.AlgorithmKey, jwa.ES256); err != nil {
		return nil, fmt.Errorf("LoadSigningKey set alg: %w", err)
	}

	pubJwk, err := jwk.PublicKeyOf(privJwk)
	if err != nil {
		return nil, fmt.Errorf("LoadSigningKey public key: %w", err)
	}

	sk := &SigningKey{
		Kid:        e.Kid,
		PublicJwk:  e.PublicJwkF,
		privateJwk: privJwk,
		publicJwk:  pubJwk,
	}
	defaultKey = sk
	return sk, nil
}

// MintToken serialises c as JSON and returns a compact JWS signed with ES256.
func MintToken(c IClaims) (string, error) {
	if defaultKey == nil {
		return "", fmt.Errorf("MintToken: signing key not loaded – call LoadSigningKey first")
	}
	payload, err := json.Marshal(c.Claims())
	if err != nil {
		return "", err
	}
	signed, err := jws.Sign(payload, jws.WithKey(jwa.ES256, defaultKey.privateJwk))
	if err != nil {
		return "", err
	}
	return string(signed), nil
}

// ValidateToken verifies the ES256 signature of tokenStr and returns its claims.
func ValidateToken(_ context.Context, tokenStr string) (IClaims, error) {
	if defaultKey == nil {
		return nil, fmt.Errorf("ValidateToken: signing key not loaded – call LoadSigningKey first")
	}
	payload, err := jws.Verify([]byte(tokenStr), jws.WithKey(jwa.ES256, defaultKey.publicJwk))
	if err != nil {
		return nil, err
	}
	var m map[string]interface{}
	if err := json.Unmarshal(payload, &m); err != nil {
		return nil, err
	}
	return &mapClaims{data: m}, nil
}
