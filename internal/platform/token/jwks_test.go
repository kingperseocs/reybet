package token

import (
	"crypto/rsa"
	"encoding/base64"
	"math/big"
	"testing"
	"time"
)

func TestJWKS_PublicaLaClavePublica(t *testing.T) {
	key, _ := testKeys(t)
	m := newTestManager(t, key, testKeyID, time.Now())

	set := m.JWKS()
	if len(set.Keys) != 1 {
		t.Fatalf("len(keys) = %d, se esperaba 1", len(set.Keys))
	}

	jwk := set.Keys[0]
	if jwk.KeyType != "RSA" || jwk.Use != "sig" || jwk.Algorithm != "RS256" || jwk.KeyID != testKeyID {
		t.Errorf("campos = %+v, se esperaba RSA/sig/RS256/%s", jwk, testKeyID)
	}

	// Reconstruir la clave pública desde n y e: debe ser exactamente la misma.
	nBytes, err := base64.RawURLEncoding.DecodeString(jwk.Modulus)
	if err != nil {
		t.Fatalf("decodificar n: %v", err)
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(jwk.Exponent)
	if err != nil {
		t.Fatalf("decodificar e: %v", err)
	}
	rebuilt := &rsa.PublicKey{
		N: new(big.Int).SetBytes(nBytes),
		E: int(new(big.Int).SetBytes(eBytes).Int64()),
	}
	if !rebuilt.Equal(&key.PublicKey) {
		t.Error("la clave reconstruida desde el JWKS no coincide con la pública")
	}

	// El exponente estándar es 65537, que en base64url es "AQAB".
	if jwk.Exponent != "AQAB" {
		t.Errorf("e = %q, se esperaba AQAB", jwk.Exponent)
	}
}
