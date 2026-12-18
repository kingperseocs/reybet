package token

import (
	"crypto/rsa"
	"encoding/base64"
	"math/big"
	"sort"
)

// JWK es una clave pública en formato JSON Web Key (RFC 7517).
// Solo trae la parte PÚBLICA de la clave: publicarla es seguro.
type JWK struct {
	KeyType   string `json:"kty"`
	Use       string `json:"use"`
	Algorithm string `json:"alg"`
	KeyID     string `json:"kid"`
	Modulus   string `json:"n"`
	Exponent  string `json:"e"`
}

type JWKSet struct {
	Keys []JWK `json:"keys"`
}

func (m *JWTManager) JWKS() JWKSet {
	set := JWKSet{Keys: make([]JWK, 0, len(m.publicKeys))}
	for kid, pub := range m.publicKeys {
		set.Keys = append(set.Keys, rsaToJWK(kid, pub))
	}
	sort.Slice(set.Keys, func(i, j int) bool { return set.Keys[i].KeyID < set.Keys[j].KeyID })
	return set
}

func rsaToJWK(kid string, pub *rsa.PublicKey) JWK {
	return JWK{
		KeyType:   "RSA",
		Use:       "sig",
		Algorithm: "RS256",
		KeyID:     kid,
		// base64url SIN relleno "=": así lo exige el estándar JWK.
		Modulus:  base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		Exponent: base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
}
