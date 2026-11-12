package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"math/big"

	"github.com/golang-jwt/jwt/v5"
)

// signingKey is the tenant's token signing key. It lives only in memory, so restarting the
// stand-in rotates it. Keycloak fetches the keys again when a token names an unknown key ID,
// but not more often than its minimum refresh interval allows.
type signingKey struct {
	private *rsa.PrivateKey
	kid     string
}

func newSigningKey() (signingKey, error) {
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return signingKey{}, fmt.Errorf("generating signing key: %w", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if err != nil {
		return signingKey{}, fmt.Errorf("encoding public key: %w", err)
	}
	sum := sha256.Sum256(der)
	return signingKey{private: private, kid: base64.RawURLEncoding.EncodeToString(sum[:20])}, nil
}

func (k signingKey) sign(claims jwt.Claims) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = k.kid
	return token.SignedString(k.private)
}

type jwk struct {
	KeyType   string `json:"kty"`
	Use       string `json:"use"`
	KeyID     string `json:"kid"`
	Algorithm string `json:"alg"`
	Modulus   string `json:"n"`
	Exponent  string `json:"e"`
}

// jwks is the public half, as served at /discovery/v2.0/keys.
func (k signingKey) jwks() map[string][]jwk {
	public := k.private.PublicKey
	return map[string][]jwk{"keys": {{
		KeyType:   "RSA",
		Use:       "sig",
		KeyID:     k.kid,
		Algorithm: "RS256",
		Modulus:   base64.RawURLEncoding.EncodeToString(public.N.Bytes()),
		Exponent:  base64.RawURLEncoding.EncodeToString(big.NewInt(int64(public.E)).Bytes()),
	}}}
}
