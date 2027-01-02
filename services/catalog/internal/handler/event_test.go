package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kingperseocs/reybet/services/catalog/internal/domain"
	"github.com/kingperseocs/reybet/services/catalog/internal/service"
)

const testAdminKey = "clave-de-prueba-con-mas-de-32-caracteres"

// fakeRepo guarda los partidos en memoria. El servicio y el dominio son los de verdad.
type fakeRepo struct {
	events   []domain.Event
	err      error
	gotLimit int
}

func (f *fakeRepo) Create(_ context.Context, event domain.Event) error {
	if f.err != nil {
		return f.err
	}
	f.events = append(f.events, event)
	return nil
}

func (f *fakeRepo) ListUpcoming(_ context.Context, _ time.Time, limit int) ([]domain.Event, error) {
	f.gotLimit = limit
	return f.events, f.err
}

func newTestMux(repo *fakeRepo) *http.ServeMux {
	logger := slog.New(slog.DiscardHandler)
	h := NewEventHandler(service.NewEventService(repo), logger)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /events", h.List)
	mux.Handle("POST /events", RequireAdminKey(testAdminKey, logger)(http.HandlerFunc(h.Create)))
	return mux
}

func call(t *testing.T, repo *fakeRepo, method, path, adminKey, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Admin-Key", adminKey)
	rec := httptest.NewRecorder()
	newTestMux(repo).ServeHTTP(rec, req)
	return rec
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var resp errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("leer respuesta: %v", err)
	}
	return resp.Error.Code
}

// eventBody arma el JSON de un partido que empieza dentro de una hora.
func eventBody(home, away, markets string) string {
	startsAt := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	return `{"home_team":"` + home + `","away_team":"` + away + `","starts_at":"` + startsAt + `","markets":` + markets + `}`
}

const goalsMarket = `[{"type":"total_goals_2_5","odds":{"over":1850,"under":1950}}]`

func TestCreate(t *testing.T) {
	repo := &fakeRepo{}
	rec := call(t, repo, http.MethodPost, "/events", testAdminKey, eventBody("Tigres", "Pumas", goalsMarket))
	if rec.Code != http.StatusCreated {
		t.Fatalf("estado = %d, se esperaba 201: %s", rec.Code, rec.Body)
	}

	var got eventResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("leer respuesta: %v", err)
	}
	if len(repo.events) != 1 || got.ID != repo.events[0].ID {
		t.Fatalf("respuesta = %+v, guardado = %+v", got, repo.events)
	}
	if got.HomeTeam != "Tigres" || len(got.Markets) != 1 || got.Markets[0].Selections[0].OddsMilli != 1_850 {
		t.Errorf("respuesta = %+v", got)
	}
}

func TestCreate_Errores(t *testing.T) {
	valid := eventBody("Tigres", "Pumas", goalsMarket)
	tests := []struct {
		name       string
		adminKey   string
		body       string
		repoErr    error
		wantStatus int
		wantCode   string
	}{
		{"sin clave", "", valid, nil, http.StatusUnauthorized, "unauthorized"},
		{"clave equivocada", "otra-clave", valid, nil, http.StatusUnauthorized, "unauthorized"},
		{"JSON roto", testAdminKey, `{"home_team":`, nil, http.StatusBadRequest, "invalid_json"},
		{"campo desconocido", testAdminKey, `{"equipo":"Tigres"}`, nil, http.StatusBadRequest, "invalid_json"},
		{"el mismo equipo", testAdminKey, eventBody("Tigres", "Tigres", goalsMarket), nil, http.StatusUnprocessableEntity, "invalid_teams"},
		{"sin fecha", testAdminKey, `{"home_team":"Tigres","away_team":"Pumas"}`, nil, http.StatusUnprocessableEntity, "invalid_start"},
		{"sin mercados", testAdminKey, eventBody("Tigres", "Pumas", `[]`), nil, http.StatusUnprocessableEntity, "invalid_markets"},
		{"la casa pierde", testAdminKey, eventBody("Tigres", "Pumas",
			`[{"type":"total_goals_2_5","odds":{"over":2100,"under":2100}}]`), nil, http.StatusUnprocessableEntity, "odds_against_house"},
		{"se cae Mongo", testAdminKey, valid, errors.New("sin conexión"), http.StatusInternalServerError, "internal_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{err: tt.repoErr}
			rec := call(t, repo, http.MethodPost, "/events", tt.adminKey, tt.body)
			if code := errorCode(t, rec); rec.Code != tt.wantStatus || code != tt.wantCode {
				t.Errorf("respuesta = %d %s, se esperaba %d %s", rec.Code, code, tt.wantStatus, tt.wantCode)
			}
			if len(repo.events) != 0 {
				t.Error("guardó un partido que debía rechazar")
			}
		})
	}
}

func TestList(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		repoErr    error
		wantStatus int
		wantLimit  int
	}{
		{"sin limit usa 20", "", nil, http.StatusOK, 20},
		{"limit mayor que el máximo", "?limit=500", nil, http.StatusOK, 100},
		{"limit inválido", "?limit=abc", nil, http.StatusBadRequest, 0},
		{"limit cero", "?limit=0", nil, http.StatusBadRequest, 0},
		{"se cae Mongo", "", errors.New("sin conexión"), http.StatusInternalServerError, 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{err: tt.repoErr}
			rec := call(t, repo, http.MethodGet, "/events"+tt.query, "", "")
			if rec.Code != tt.wantStatus || repo.gotLimit != tt.wantLimit {
				t.Errorf("estado = %d, limit = %d; se esperaba %d y %d", rec.Code, repo.gotLimit, tt.wantStatus, tt.wantLimit)
			}
			// Sin partidos, la lista debe ser [] y no null.
			if rec.Code == http.StatusOK && strings.TrimSpace(rec.Body.String()) != `{"data":[]}` {
				t.Errorf("respuesta = %s", rec.Body)
			}
		})
	}
}
