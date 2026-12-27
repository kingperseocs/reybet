package service

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

// fakeSettlerDeps hace de base y de wallet, y anota en orden lo que le piden.
type fakeSettlerDeps struct {
	plan    domain.SettlementPlan
	planErr error
	payErr  error
	saveErr error
	calls   []string
}

func (f *fakeSettlerDeps) PlanSettlement(context.Context, string) (domain.SettlementPlan, error) {
	return f.plan, f.planErr
}

func (f *fakeSettlerDeps) PayBet(_ context.Context, userID, _ string, _ domain.Settlement) error {
	f.calls = append(f.calls, "pagar a "+userID)
	return f.payErr
}

func (f *fakeSettlerDeps) SaveSettlement(_ context.Context, _ string, s domain.Settlement) error {
	f.calls = append(f.calls, "anotar "+string(s.Status))
	return f.saveErr
}

func TestBetSettler(t *testing.T) {
	errDown := errors.New("servicio caído")
	plan := func(status domain.BetStatus, payout int64, ready bool) domain.SettlementPlan {
		return domain.SettlementPlan{
			UserID:     "ana",
			Settlement: domain.Settlement{Status: status, PayoutCents: payout},
			Ready:      ready,
		}
	}

	tests := []struct {
		name       string
		deps       fakeSettlerDeps
		wantCalls  []string
		wantStatus domain.BetStatus
		wantErr    error
	}{
		{"ganada: paga y luego anota", fakeSettlerDeps{plan: plan(domain.BetWon, 4_200, true)},
			[]string{"pagar a ana", "anotar won"}, domain.BetWon, nil},
		{"anulada: devuelve y luego anota", fakeSettlerDeps{plan: plan(domain.BetVoid, 2_000, true)},
			[]string{"pagar a ana", "anotar void"}, domain.BetVoid, nil},
		{"perdida: solo anota", fakeSettlerDeps{plan: plan(domain.BetLost, 0, true)},
			[]string{"anotar lost"}, domain.BetLost, nil},
		{"falta un partido: no hace nada", fakeSettlerDeps{plan: plan(domain.BetPending, 0, false)},
			nil, domain.BetPending, nil},
		{"ya estaba cerrada: no hace nada", fakeSettlerDeps{plan: plan(domain.BetWon, 0, false)},
			nil, domain.BetWon, nil},
		{"wallet caído: no anota", fakeSettlerDeps{plan: plan(domain.BetWon, 4_200, true), payErr: errDown},
			[]string{"pagar a ana"}, "", errDown},
		{"pagó, pero no se pudo anotar", fakeSettlerDeps{plan: plan(domain.BetWon, 4_200, true), saveErr: errDown},
			[]string{"pagar a ana", "anotar won"}, "", errDown},
		{"la apuesta no existe", fakeSettlerDeps{planErr: domain.ErrBetNotFound},
			nil, "", domain.ErrBetNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewBetSettler(&tt.deps, &tt.deps).SettleBet(context.Background(), "b1")

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, se esperaba %v", err, tt.wantErr)
			}
			if got.Status != tt.wantStatus {
				t.Errorf("estado = %q, se esperaba %q", got.Status, tt.wantStatus)
			}
			if !slices.Equal(tt.deps.calls, tt.wantCalls) {
				t.Errorf("pasos = %q, se esperaban %q", tt.deps.calls, tt.wantCalls)
			}
		})
	}
}
