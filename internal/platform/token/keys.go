package token

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
)

// LoadPrivateKey lee una clave privada RSA en formato PEM (PKCS#8),
// como la que genera "go run ./cmd/keygen".
func LoadPrivateKey(path string) (*rsa.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("leer clave privada: %w", err)
	}
	return ParsePrivateKeyPEM(data)
}

// ParsePrivateKeyPEM convierte el texto PEM en una clave privada RSA.
func ParsePrivateKeyPEM(data []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("la clave privada no está en formato PEM")
	}
	if block.Type != "PRIVATE KEY" {
		return nil, fmt.Errorf("se esperaba un bloque PEM \"PRIVATE KEY\" (PKCS#8) y llegó %q", block.Type)
	}

	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("decodificar clave privada: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("la clave privada no es RSA")
	}
	return key, nil
}
