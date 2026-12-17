// Package token emite y valida los JWT de acceso con RS256:
// la clave privada firma y la clave pública verifica.
package token

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ErrInvalidToken se devuelve para cualquier token que no se pueda aceptar.
// No se dice el motivo exacto a propósito: así un atacante no aprende qué falló.
var ErrInvalidToken = errors.New("token inválido o venció")

const issuer = "reyperseobet-backend"

// minKeyBits es el tamaño mínimo aceptado para la clave RSA.
const minKeyBits = 2048

// JWTManager firma tokens con la clave privada y los verifica con las claves públicas.
type JWTManager struct {
	privateKey *rsa.PrivateKey
	keyID      string
	// publicKeys guarda las claves públicas por su kid. Hoy hay una sola; con varias
	// se puede rotar la clave sin invalidar de golpe los tokens que ya se emitieron.
	publicKeys map[string]*rsa.PublicKey
	ttl        time.Duration
	now        func() time.Time
}

// NewJWTManager crea el manager. keyID (kid) identifica la clave dentro del token
// para que quien lo verifique sepa con qué clave pública hacerlo.
func NewJWTManager(privateKey *rsa.PrivateKey, keyID string, ttl time.Duration) (*JWTManager, error) {
	if privateKey == nil {
		return nil, errors.New("la clave privada es obligatoria")
	}
	if bits := privateKey.N.BitLen(); bits < minKeyBits {
		return nil, fmt.Errorf("la clave RSA tiene %d bits; el mínimo es %d", bits, minKeyBits)
	}
	if keyID == "" {
		return nil, errors.New("el kid de la clave es obligatorio")
	}
	if ttl <= 0 {
		return nil, errors.New("la duración del token debe ser mayor que cero")
	}

	return &JWTManager{
		privateKey: privateKey,
		keyID:      keyID,
		publicKeys: map[string]*rsa.PublicKey{keyID: &privateKey.PublicKey},
		ttl:        ttl,
		now:        time.Now,
	}, nil
}

// Issue firma un token para el usuario y devuelve también cuándo vence.
func (m *JWTManager) Issue(userID string) (string, time.Time, error) {
	now := m.now()
	expiresAt := now.Add(m.ttl)

	claims := jwt.RegisteredClaims{
		Subject:   userID,
		Issuer:    issuer,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = m.keyID // va en la cabecera: se lee ANTES de verificar la firma

	signed, err := tok.SignedString(m.privateKey)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("firmar token: %w", err)
	}
	return signed, expiresAt, nil
}

// Parse verifica el token y devuelve el id del usuario (claim "sub").
func (m *JWTManager) Parse(tokenString string) (string, error) {
	claims := &jwt.RegisteredClaims{}

	_, err := jwt.ParseWithClaims(tokenString, claims, m.publicKeyFor,
		// Solo RS256. Esto bloquea el ataque de "confusión de algoritmo": un token
		// con alg HS256 firmado usando la clave PÚBLICA (que es pública) como secreto.
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(m.now),
	)
	if err != nil {
		return "", ErrInvalidToken
	}
	if claims.Subject == "" {
		return "", ErrInvalidToken
	}
	return claims.Subject, nil
}

// publicKeyFor elige la clave pública según el kid de la cabecera del token.
func (m *JWTManager) publicKeyFor(t *jwt.Token) (any, error) {
	kid, ok := t.Header["kid"].(string)
	if !ok || kid == "" {
		return nil, errors.New("el token no trae kid")
	}
	key, ok := m.publicKeys[kid]
	if !ok {
		return nil, fmt.Errorf("kid desconocido: %q", kid)
	}
	return key, nil
}
