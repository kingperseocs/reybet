package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error", err)
	}
}

func run() error {
	dir := flag.String("dir", "keys", "carpeta dodne se guardan las claves")
	bits := flag.Int("bits", 2048, "tamaño de la clave RSA en bits (mínimo 2048)")

	if *bits < 2048 {
		return errors.New("la clave RSA debe tener al menos 2048 bits")
	}

	privPath := filepath.Join(*dir, "jwt_private.pem")
	pubPath := filepath.Join(*dir, "jwt_public.pem")
	// No pisar una clave existente: todos los tokens emitidos con ella dejarían de ser válidos.
	if _, err := os.Stat(privPath); err == nil {
		return fmt.Errorf("%s ya existe; si de verdad quieres reemplazarla, bórrala a mano", privPath)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("revisar %s: %w", privPath, err)
	}

	key, err := rsa.GenerateKey(rand.Reader, *bits)
	if err != nil {
		return fmt.Errorf("generar clave RSA: %w", err)
	}

	// PKCS#8 para la privada y PKIX para la pública: son los formatos estándar
	// que también leen Java/Spring, Node, OpenSSL, etc.
	privDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return fmt.Errorf("codificar clave privada: %w", err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return fmt.Errorf("codificar clave pública: %w", err)
	}

	if err := os.MkdirAll(*dir, 0o700); err != nil {
		return fmt.Errorf("crear carpeta %s: %w", *dir, err)
	}
	if err := writePEM(privPath, "PRIVATE KEY", privDER, 0o600); err != nil {
		return err
	}
	if err := writePEM(pubPath, "PUBLIC KEY", pubDER, 0o644); err != nil {
		return err
	}

	fmt.Println("claves creadas:")
	fmt.Println("  privada:", privPath, "(firma los tokens; no la compartas)")
	fmt.Println("  pública:", pubPath, "(verifica los tokens; se puede publicar)")
	return nil
}

// writePEM crea el archivo (falla si ya existe, por O_EXCL) y escribe el bloque PEM.
func writePEM(path, blockType string, der []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return fmt.Errorf("crear %s: %w", path, err)
	}
	if err := pem.Encode(f, &pem.Block{Type: blockType, Bytes: der}); err != nil {
		return errors.Join(fmt.Errorf("escribir %s: %w", path, err), f.Close())
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("cerrar %s: %w", path, err)
	}
	return nil
}
