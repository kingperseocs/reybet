package domain

import (
	"errors"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 27, 15, 0, 0, 0, time.UTC)

func result(home, draw, away int64) NewMarket {
	return NewMarket{Type: MatchResult, Odds: map[string]int64{"home": home, "draw": draw, "away": away}}
}

func goals(over, under int64) NewMarket {
	return NewMarket{Type: TotalGoals, Odds: map[string]int64{"over": over, "under": under}}
}

func TestNewEvent(t *testing.T) {
	event, err := NewEvent("  Tigres ", "Cóndores", now.Add(time.Hour), now, []NewMarket{
		result(2_100, 3_200, 3_500), goals(1_850, 1_950),
	})
	if err != nil {
		t.Fatalf("NewEvent: %v", err)
	}
	if event.HomeTeam != "Tigres" || event.Status != EventScheduled || len(event.Markets) != 2 {
		t.Errorf("partido = %+v", event)
	}

	// Las selecciones salen siempre en el mismo orden, aunque un map de Go no lo tenga.
	var codes string
	ids := map[string]bool{event.ID: true}
	for _, m := range event.Markets {
		ids[m.ID] = true
		for _, s := range m.Selections {
			ids[s.ID] = true
			codes += s.Code + " "
		}
	}
	if want := "home draw away over under "; codes != want {
		t.Errorf("orden = %q, se esperaba %q", codes, want)
	}
	if len(ids) != 8 { // 1 partido + 2 mercados + 5 selecciones
		t.Errorf("ids distintos = %d, se esperaban 8", len(ids))
	}
}

func TestNewEvent_Invalido(t *testing.T) {
	later := now.Add(time.Hour)
	ok := []NewMarket{result(2_100, 3_200, 3_500)}

	tests := []struct {
		name       string
		home, away string
		startsAt   time.Time
		markets    []NewMarket
		wantErr    error
	}{
		{"sin equipo visitante", "Tigres", " ", later, ok, ErrInvalidTeams},
		{"el mismo equipo", "Tigres", "tigres", later, ok, ErrInvalidTeams},
		{"empieza justo ahora", "Tigres", "Pumas", now, ok, ErrInvalidStart},
		{"sin mercados", "Tigres", "Pumas", later, nil, ErrInvalidMarkets},
		{"mercado desconocido", "Tigres", "Pumas", later, []NewMarket{{Type: "corners"}}, ErrInvalidMarkets},
		{"mercado repetido", "Tigres", "Pumas", later, []NewMarket{goals(1_850, 1_950), goals(1_900, 1_900)}, ErrMarketDuplicate},
		{"falta una cuota", "Tigres", "Pumas", later,
			[]NewMarket{{Type: TotalGoals, Odds: map[string]int64{"over": 1_850}}}, ErrInvalidMarkets},
		{"código equivocado", "Tigres", "Pumas", later,
			[]NewMarket{{Type: TotalGoals, Odds: map[string]int64{"over": 1_850, "home": 1_950}}}, ErrInvalidMarkets},
		{"cuota de 1.000", "Tigres", "Pumas", later, []NewMarket{goals(1_000, 1_950)}, ErrInvalidOdds},
		{"cuota demasiado alta", "Tigres", "Pumas", later, []NewMarket{goals(1_010, 100_001)}, ErrInvalidOdds},
		{"la casa siempre pierde", "Tigres", "Pumas", later, []NewMarket{goals(2_100, 2_100)}, ErrOddsAgainstUs},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewEvent(tt.home, tt.away, tt.startsAt, now, tt.markets); !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, se esperaba %v", err, tt.wantErr)
			}
		})
	}
}

// Cuotas justas: la casa no gana ni pierde. Se aceptan, y el cálculo con enteros no falla por redondeo.
func TestNewEvent_CuotasJustas(t *testing.T) {
	for _, m := range []NewMarket{goals(2_000, 2_000), result(3_000, 3_000, 3_000), result(100_000, 100_000, 1_001)} {
		if _, err := NewEvent("Tigres", "Pumas", now.Add(time.Hour), now, []NewMarket{m}); err != nil {
			t.Errorf("%v: %v", m.Odds, err)
		}
	}
}
