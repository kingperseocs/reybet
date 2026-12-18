package handler

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kingperseocs/reybet/services/betting/internal/platform/token"
)

type fakeJWKSProvider struct{ set token.JWKSet }

func (f fakeJWKSProvider) JWKS() token.JWKSet { return f.set }

func TestJWKSHandler(t *testing.T) {
	provider := fakeJWKSProvider{set: token.JWKSet{Keys: []token.JWK{
		{KeyType: "RSA", Use: "sig", Algorithm: "RS256", KeyID: "reybet-2026-12", Modulus: "abc", Exponent: "AQAB"},
	}}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	req := httptest.NewRequest(http.MethodGet, "/.well-known/jwks.json", nil)
	rec := httptest.NewRecorder()
	JWKS(provider, logger).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=300" {
		t.Errorf("Cache-Control = %q", cc)
	}

	var got token.JWKSet
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decodificar JSON: %v", err)
	}
	if len(got.Keys) != 1 || got.Keys[0].KeyID != "reybet-2026-12" || got.Keys[0].Exponent != "AQAB" {
		t.Errorf("keys = %+v", got.Keys)
	}
}
