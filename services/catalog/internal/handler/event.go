package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/kingperseocs/reybet/services/catalog/internal/domain"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
	maxBodyBytes    = 1 << 20 // 1 MB
)

// EventService es lo que el handler necesita del catálogo.
type EventService interface {
	Create(ctx context.Context, homeTeam, awayTeam string, startsAt time.Time, markets []domain.NewMarket) (domain.Event, error)
	ListUpcoming(ctx context.Context, limit int) ([]domain.Event, error)
}

type EventHandler struct {
	svc    EventService
	logger *slog.Logger
}

func NewEventHandler(svc EventService, logger *slog.Logger) *EventHandler {
	return &EventHandler{svc: svc, logger: logger}
}

type createEventRequest struct {
	HomeTeam string                `json:"home_team"`
	AwayTeam string                `json:"away_team"`
	StartsAt time.Time             `json:"starts_at"`
	Markets  []createMarketRequest `json:"markets"`
}

type createMarketRequest struct {
	Type string           `json:"type"`
	Odds map[string]int64 `json:"odds"`
}

// Las respuestas tienen la misma forma que GET /events de betting.
type eventResponse struct {
	ID       string           `json:"id"`
	HomeTeam string           `json:"home_team"`
	AwayTeam string           `json:"away_team"`
	StartsAt time.Time        `json:"starts_at"`
	Markets  []marketResponse `json:"markets"`
}

type marketResponse struct {
	ID         string              `json:"id"`
	Type       string              `json:"type"`
	Status     string              `json:"status"`
	Selections []selectionResponse `json:"selections"`
}

type selectionResponse struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	OddsMilli int64  `json:"odds_milli"`
}

type eventsPage struct {
	Data []eventResponse `json:"data"`
}

// Create atiende POST /events. Solo para administradores.
func (h *EventHandler) Create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	var req createEventRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid_json", "el cuerpo debe ser un JSON válido")
		return
	}

	markets := make([]domain.NewMarket, 0, len(req.Markets))
	for _, m := range req.Markets {
		markets = append(markets, domain.NewMarket{Type: domain.MarketType(m.Type), Odds: m.Odds})
	}

	event, err := h.svc.Create(r.Context(), req.HomeTeam, req.AwayTeam, req.StartsAt, markets)
	if err != nil {
		h.writeCreateError(w, err)
		return
	}
	h.logger.Info("partido creado", "event_id", event.ID)
	writeJSON(w, h.logger, http.StatusCreated, toEventResponse(event))
}

// List atiende GET /events?limit=20. Es pública.
func (h *EventHandler) List(w http.ResponseWriter, r *http.Request) {
	limit := defaultPageSize
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			writeError(w, h.logger, http.StatusBadRequest, "invalid_limit", "limit debe ser un número entero mayor que 0")
			return
		}
		limit = min(n, maxPageSize)
	}

	events, err := h.svc.ListUpcoming(r.Context(), limit)
	if err != nil {
		writeInternalError(w, h.logger, "listar partidos", err)
		return
	}

	page := eventsPage{Data: make([]eventResponse, 0, len(events))}
	for _, event := range events {
		page.Data = append(page.Data, toEventResponse(event))
	}
	writeJSON(w, h.logger, http.StatusOK, page)
}

// writeCreateError traduce cada regla rota del dominio a un código que el cliente puede entender.
func (h *EventHandler) writeCreateError(w http.ResponseWriter, err error) {
	codes := []struct {
		target error
		code   string
	}{
		{domain.ErrInvalidTeams, "invalid_teams"},
		{domain.ErrInvalidStart, "invalid_start"},
		{domain.ErrInvalidMarkets, "invalid_markets"},
		{domain.ErrMarketDuplicate, "duplicate_market"},
		{domain.ErrInvalidOdds, "invalid_odds"},
		{domain.ErrOddsAgainstUs, "odds_against_house"},
	}
	for _, c := range codes {
		if errors.Is(err, c.target) {
			writeError(w, h.logger, http.StatusUnprocessableEntity, c.code, err.Error())
			return
		}
	}
	writeInternalError(w, h.logger, "crear partido", err)
}

func toEventResponse(event domain.Event) eventResponse {
	resp := eventResponse{
		ID:       event.ID,
		HomeTeam: event.HomeTeam,
		AwayTeam: event.AwayTeam,
		StartsAt: event.StartsAt,
		Markets:  make([]marketResponse, 0, len(event.Markets)),
	}
	for _, m := range event.Markets {
		market := marketResponse{
			ID:         m.ID,
			Type:       string(m.Type),
			Status:     string(m.Status),
			Selections: make([]selectionResponse, 0, len(m.Selections)),
		}
		for _, s := range m.Selections {
			market.Selections = append(market.Selections, selectionResponse(s))
		}
		resp.Markets = append(resp.Markets, market)
	}
	return resp
}
