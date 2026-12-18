package token

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testKeyID = "test-key"

// Generar claves RSA es lento (~100 ms): se generan una sola vez para todo el paquete.
var (
	keysOnce           sync.Once
	testKey, otherKey  *rsa.PrivateKey
	errTestKeyGenerate error
)

func testKeys(t *testing.T) (*rsa.PrivateKey, *rsa.PrivateKey) {
	t.Helper()
	keysOnce.Do(func() {
		testKey, errTestKeyGenerate = rsa.GenerateKey(rand.Reader, 2048)
		if errTestKeyGenerate != nil {
			return
		}
		otherKey, errTestKeyGenerate = rsa.GenerateKey(rand.Reader, 2048)
	})
	if errTestKeyGenerate != nil {
		t.Fatalf("generar claves de prueba: %v", errTestKeyGenerate)
	}
	return testKey, otherKey
}

func newTestManager(t *testing.T, key *rsa.PrivateKey, kid string, now time.Time) *JWTManager {
	t.Helper()
	m, err := NewJWTManager(key, kid, 15*time.Minute)
	if err != nil {
		t.Fatalf("crear manager: %v", err)
	}
	m.now = func() time.Time { return now }
	return m
}

func TestJWT_EmitirYValidar(t *testing.T) {
	key, _ := testKeys(t)
	m := newTestManager(t, key, testKeyID, time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC))

	tok, _, err := m.Issue("user-123")
	if err != nil {
		t.Fatalf("emitir: %v", err)
	}

	userID, err := m.Parse(tok)
	if err != nil {
		t.Fatalf("validar: %v", err)
	}
	if userID != "user-123" {
		t.Errorf("userID = %q, se esperaba %q", userID, "user-123")
	}
}

func TestJWT_CabeceraConAlgYKid(t *testing.T) {
	key, _ := testKeys(t)
	m := newTestManager(t, key, testKeyID, time.Now())

	tok, _, err := m.Issue("user-123")
	if err != nil {
		t.Fatalf("emitir: %v", err)
	}

	parsed, _, err := jwt.NewParser().ParseUnverified(tok, &jwt.RegisteredClaims{})
	if err != nil {
		t.Fatalf("leer cabecera: %v", err)
	}
	if alg := parsed.Header["alg"]; alg != "RS256" {
		t.Errorf("alg = %v, se esperaba RS256", alg)
	}
	if kid := parsed.Header["kid"]; kid != testKeyID {
		t.Errorf("kid = %v, se esperaba %q", kid, testKeyID)
	}
}

func TestJWT_Rechazos(t *testing.T) {
	key, other := testKeys(t)
	issuedAt := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)

	verifier := newTestManager(t, key, testKeyID, issuedAt)
	tok, _, err := verifier.Issue("user-123")
	if err != nil {
		t.Fatalf("emitir: %v", err)
	}

	// Mismo kid pero OTRA clave privada: la firma no coincide.
	forged, _, err := newTestManager(t, other, testKeyID, issuedAt).Issue("user-123")
	if err != nil {
		t.Fatalf("emitir con otra clave: %v", err)
	}

	// Un kid que el verificador no conoce.
	unknownKid, _, err := newTestManager(t, key, "otra-clave", issuedAt).Issue("user-123")
	if err != nil {
		t.Fatalf("emitir con otro kid: %v", err)
	}

	// Ataque de confusión de algoritmo: HS256 usando la clave PÚBLICA como secreto.
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("codificar clave pública: %v", err)
	}
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	hsTok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   "user-123",
		Issuer:    issuer,
		ExpiresAt: jwt.NewNumericDate(issuedAt.Add(time.Hour)),
	})
	hsTok.Header["kid"] = testKeyID
	algConfusion, err := hsTok.SignedString(pubPEM)
	if err != nil {
		t.Fatalf("firmar HS256: %v", err)
	}

	parts := strings.Split(tok, ".")
	tampered := parts[0] + "." + parts[1] + "x." + parts[2]

	tests := []struct {
		name  string
		token string
		now   time.Time
	}{
		{"vencido (16 minutos después)", tok, issuedAt.Add(16 * time.Minute)},
		{"firmado con otra clave", forged, issuedAt},
		{"kid desconocido", unknownKid, issuedAt},
		{"HS256 con la clave pública (confusión de algoritmo)", algConfusion, issuedAt},
		{"payload modificado", tampered, issuedAt},
		{"texto basura", "esto.no.es-un-jwt", issuedAt},
		{"vacío", "", issuedAt},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestManager(t, key, testKeyID, tt.now)
			_, err := m.Parse(tt.token)
			if !errors.Is(err, ErrInvalidToken) {
				t.Errorf("err = %v, se esperaba ErrInvalidToken", err)
			}
		})
	}
}

func TestNewJWTManager_Validaciones(t *testing.T) {
	key, _ := testKeys(t)
	small, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("generar clave de 1024 bits: %v", err)
	}

	tests := []struct {
		name string
		key  *rsa.PrivateKey
		kid  string
		ttl  time.Duration
	}{
		{"sin clave", nil, testKeyID, time.Minute},
		{"clave de 1024 bits", small, testKeyID, time.Minute},
		{"sin kid", key, "", time.Minute},
		{"duración cero", key, testKeyID, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewJWTManager(tt.key, tt.kid, tt.ttl); err == nil {
				t.Error("se esperaba un error")
			}
		})
	}
}

func TestLoadPrivateKey(t *testing.T) {
	key, _ := testKeys(t)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("codificar: %v", err)
	}
	path := filepath.Join(t.TempDir(), "jwt_private.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatalf("escribir: %v", err)
	}

	loaded, err := LoadPrivateKey(path)
	if err != nil {
		t.Fatalf("cargar: %v", err)
	}
	if !loaded.Equal(key) {
		t.Error("la clave cargada no es la misma que se guardó")
	}
}

func TestParsePrivateKeyPEM_Invalidos(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{"no es PEM", []byte("hola")},
		{"PEM de otro tipo", pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: []byte("x")})},
		{"PEM con bytes basura", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("x")})},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ParsePrivateKeyPEM(tt.data); err == nil {
				t.Error("se esperaba un error")
			}
		})
	}
}
