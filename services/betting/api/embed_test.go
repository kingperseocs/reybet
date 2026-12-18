package api

import (
	"bytes"
	"testing"
)

func TestOpenAPISpec_EstaIncrustado(t *testing.T) {
	if len(OpenAPISpec) == 0 {
		t.Fatal("el contrato está vacío: ¿falta openapi.yaml junto a embed.go?")
	}
	if !bytes.HasPrefix(OpenAPISpec, []byte("openapi: 3.1")) {
		t.Errorf("el contrato debería empezar con \"openapi: 3.1\"; empieza con %q", OpenAPISpec[:min(len(OpenAPISpec), 20)])
	}
}
