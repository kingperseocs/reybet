//go:build integration

package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
	"github.com/kingperseocs/reybet/services/betting/internal/repository"
)

func TestPlanSettlement(t *testing.T) {
	tests := []struct {
		name       string
		play       bool // ¿se jugó el partido?
		home, away int
		want       domain.SettlementPlan
	}{
		{"ganada", true, 2, 1, domain.SettlementPlan{
			UserID: identityUser, Ready: true,
			Settlement: domain.Settlement{Status: domain.BetWon, PayoutCents: 4_200},
		}},
		{"perdida", true, 0, 0, domain.SettlementPlan{
			UserID: identityUser, Ready: true,
			Settlement: domain.Settlement{Status: domain.BetLost},
		}},
		{"el partido no se jugó", false, 0, 0, domain.SettlementPlan{
			UserID:     identityUser,
			Settlement: domain.Settlement{Status: domain.BetPending},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := newTestPool(t)
			ctx := context.Background()
			settlements := repository.NewSettlementPostgres(pool)
			match := createMatch(t, pool, "Alianza Lima", "Universitario")
			betID := createUnpaid(t, pool, match, "clave-1", false) // S/ 20 al local, cuota 2.10
			if err := repository.NewBetPostgres(pool).MarkPaid(ctx, betID); err != nil {
				t.Fatalf("MarkPaid: %v", err)
			}
			if tt.play {
				if err := settlements.RecordResult(ctx, eventIDOf(t, pool, match), tt.home, tt.away); err != nil {
					t.Fatalf("RecordResult: %v", err)
				}
			}

			plan, err := settlements.PlanSettlement(ctx, betID)
			if err != nil {
				t.Fatalf("PlanSettlement: %v", err)
			}
			if plan != tt.want {
				t.Errorf("plan = %+v, se esperaba %+v", plan, tt.want)
			}
			// Calcular no cambia la apuesta.
			if status, _ := betState(t, pool, betID); status != "pending" {
				t.Errorf("estado = %q, se esperaba pending", status)
			}
		})
	}
}

func TestPlanSettlement_ApuestaInexistente(t *testing.T) {
	repo := repository.NewSettlementPostgres(newTestPool(t))
	_, err := repo.PlanSettlement(context.Background(), "00000000-0000-0000-0000-000000000000")
	if !errors.Is(err, domain.ErrBetNotFound) {
		t.Errorf("error = %v, se esperaba ErrBetNotFound", err)
	}
}

func TestSaveSettlement(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	repo := repository.NewSettlementPostgres(pool)
	betID := createUnpaid(t, pool, createMatch(t, pool, "Alianza Lima", "Universitario"), "clave-1", false)
	if err := repository.NewBetPostgres(pool).MarkPaid(ctx, betID); err != nil {
		t.Fatalf("MarkPaid: %v", err)
	}

	won := domain.Settlement{Status: domain.BetWon, PayoutCents: 4_200}
	for range 2 { // la segunda vez no cambia nada ni falla
		if err := repo.SaveSettlement(ctx, betID, won); err != nil {
			t.Fatalf("SaveSettlement: %v", err)
		}
	}
	status, payout := betState(t, pool, betID)
	if status != "won" || payout == nil || *payout != 4_200 {
		t.Errorf("estado = %q, pago = %v; se esperaba won y 4200", status, payout)
	}

	// Ya está cerrada: no queda nada por hacer.
	plan, err := repo.PlanSettlement(ctx, betID)
	if err != nil || plan.Ready || plan.Settlement.Status != domain.BetWon {
		t.Errorf("plan = %+v, err = %v; se esperaba Ready = false y won", plan, err)
	}
}
