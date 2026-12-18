package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/kingperseocs/reybet/services/betting/internal/platform/token"
)

// jwksProvider es lo único que este handler necesita: alguien que entregue las claves públicas.
type jwksProvider interface {
	JWKS() token.JWKSet
}

// JWKS publica las claves públicas en GET /.well-known/jwks.json.
// Otros servicios las descargan para verificar los tokens sin conocer la clave privada.
func JWKS(provider jwksProvider, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// Los clientes pueden guardarlo 5 minutos: no hace falta pedirlo en cada request.
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.WriteHeader(http.StatusOK)

		if err := json.NewEncoder(w).Encode(provider.JWKS()); err != nil {
			// El status ya se envió: solo queda registrarlo.
			logger.Error("escribir JWKS", "error", err)
		}
	}
}
