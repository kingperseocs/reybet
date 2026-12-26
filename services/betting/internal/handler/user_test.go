package handler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
	"github.com/kingperseocs/reybet/services/betting/internal/service"
)

// fakeRegisterer guarda lo que recibió y devuelve un usuario armado con esos datos,
// como haría el servicio real después de guardarlo.
type fakeRegisterer struct {
	got service.RegisterInput
}

func (f *fakeRegisterer) Register(_ context.Context, in service.RegisterInput) (domain.User, error) {
	f.got = in
	return domain.User{
		ID:           "11111111-1111-1111-1111-111111111111",
		DocumentType: in.DocumentType,
		FirstName:    in.FirstName,
		LastName:     in.LastName,
		Email:        in.Email,
		Status:       "active",
		CreatedAt:    time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC),
	}, nil
}

func TestUserHandler_Register_DevuelveTodosLosCampos(t *testing.T) {
	fake := &fakeRegisterer{}
	h := NewUserHandler(fake, slog.New(slog.NewTextHandler(io.Discard, nil)))

	// Datos ficticios.
	body := `{
		"document_type": "DNI",
		"document_number": "12345678",
		"first_name": "Usuario",
		"last_name": "De Prueba",
		"birth_date": "1995-01-15",
		"email": "prueba@example.com",
		"phone": "912345678",
		"password": "ClaveDePrueba123!"
	}`
	req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Register(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, se esperaba 201. Cuerpo: %s", rec.Code, rec.Body.String())
	}

	// 1. El handler le pasó al servicio lo que llegó en el JSON.
	if fake.got.FirstName != "Usuario" {
		t.Errorf("el servicio recibió FirstName = %q, se esperaba %q", fake.got.FirstName, "Usuario")
	}

	// 2. La respuesta trae TODOS los campos con su valor.
	//    Se decodifica a un map para ver exactamente qué claves salieron en el JSON.
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("la respuesta no es JSON: %v", err)
	}

	want := map[string]string{
		"id":            "11111111-1111-1111-1111-111111111111",
		"document_type": "DNI",
		"first_name":    "Usuario", // el campo que faltaba
		"last_name":     "De Prueba",
		"email":         "prueba@example.com",
		"status":        "active",
	}
	for field, value := range want {
		if got[field] != value {
			t.Errorf("%s = %v, se esperaba %q", field, got[field], value)
		}
	}
	if _, ok := got["created_at"]; !ok {
		t.Error("falta created_at en la respuesta")
	}

	// 3. Nunca deben salir datos sensibles.
	for _, forbidden := range []string{"password", "password_hash", "document_number", "phone"} {
		if _, ok := got[forbidden]; ok {
			t.Errorf("la respuesta NO debe incluir %q", forbidden)
		}
	}
}

// Con una fecha mal escrita, el handler debe responder 422 y NO registrar al usuario.
func TestUserHandler_Register_FechaInvalidaNoRegistra(t *testing.T) {
	fake := &fakeRegisterer{}
	h := NewUserHandler(fake, slog.New(slog.NewTextHandler(io.Discard, nil)))

	body := `{"email": "prueba@example.com", "birth_date": "15/01/1995"}`
	req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Register(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, se esperaba 422", rec.Code)
	}
	if fake.got.Email != "" {
		t.Error("se registró al usuario a pesar de la fecha inválida")
	}
}
