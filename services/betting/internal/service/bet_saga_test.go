package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

var _ BetRepository = (*BetSaga)(nil) // la saga puede reemplazar a BetPostgres

// fakeSagaBets guarda en memoria el estado de una sola apuesta.
type fakeSagaBets struct {
	exists  bool // la clave ya se usó
	status  domain.BetStatus
	saveErr error
}

func (f *fakeSagaBets) CreateAwaiting(_ context.Context, userID string, stakeCents int64, _ []domain.BetPick, _ string) (domain.Bet, bool, error) {
	created := !f.exists
	if created {
		f.exists, f.status = true, domain.BetAwaitingPayment
	}
	return domain.Bet{ID: "bet-1", UserID: userID, StakeCents: stakeCents, Status: f.status}, created, nil
}

func (f *fakeSagaBets) MarkPaid(ctx context.Context, _ string) error {
	return f.save(ctx, domain.BetPending)
}

func (f *fakeSagaBets) MarkRejected(ctx context.Context, _ string) error {
	return f.save(ctx, domain.BetRejected)
}

func (f *fakeSagaBets) save(ctx context.Context, status domain.BetStatus) error {
	if err := ctx.Err(); err != nil {
		return err // como la base real: con el contexto cancelado no guarda
	}
	if f.saveErr != nil {
		return f.saveErr
	}
	f.status = status
	return nil
}

func (f *fakeSagaBets) ListBets(context.Context, string, domain.BetListFilter, *domain.TxCursor, int) ([]domain.BetTicket, bool, error) {
	return nil, false, nil
}

// fakeCharger cuenta los cobros y devuelve el error indicado.
type fakeCharger struct {
	calls int
	err   error
}

func (f *fakeCharger) ChargeStake(ctx context.Context, _, _ string, _ int64) error {
	f.calls++
	if err := ctx.Err(); err != nil {
		return err
	}
	return f.err
}

func TestBetSaga_PlaceBet(t *testing.T) {
	tests := []struct {
		name       string
		chargeErr  error
		saveErr    error
		wantErr    error
		wantReturn domain.BetStatus // lo que ve el usuario ("" si hay error)
		wantSaved  domain.BetStatus // lo que queda en la base
	}{
		{"wallet cobró", nil, nil, nil, domain.BetPending, domain.BetPending},
		{"sin saldo", domain.ErrInsufficientFunds, nil, domain.ErrInsufficientFunds, "", domain.BetRejected},
		{"sin billetera", domain.ErrWalletNotFound, nil, domain.ErrWalletNotFound, "", domain.BetRejected},
		{"wallet no respondió", errors.New("timeout"), nil, nil, domain.BetAwaitingPayment, domain.BetAwaitingPayment},
		{"cobró, pero no se pudo anotar", nil, errors.New("base caída"), nil, domain.BetAwaitingPayment, domain.BetAwaitingPayment},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bets := &fakeSagaBets{saveErr: tt.saveErr}
			saga := NewBetSaga(bets, &fakeCharger{err: tt.chargeErr}, slog.New(slog.NewTextHandler(io.Discard, nil)))

			bet, _, err := saga.PlaceBet(context.Background(), "ana-id", 2_000, nil, "clave-1")

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, se esperaba %v", err, tt.wantErr)
			}
			if bet.Status != tt.wantReturn {
				t.Errorf("estado devuelto = %q, se esperaba %q", bet.Status, tt.wantReturn)
			}
			if bets.status != tt.wantSaved {
				t.Errorf("estado guardado = %q, se esperaba %q", bets.status, tt.wantSaved)
			}
		})
	}
}

func TestBetSaga_ReintentoNoCobraDeNuevo(t *testing.T) {
	bets, charger := &fakeSagaBets{}, &fakeCharger{}
	saga := NewBetSaga(bets, charger, slog.New(slog.NewTextHandler(io.Discard, nil)))

	for i, wantCreated := range []bool{true, false} {
		bet, created, err := saga.PlaceBet(context.Background(), "ana-id", 2_000, nil, "clave-1")
		if err != nil {
			t.Fatalf("intento %d: %v", i+1, err)
		}
		if created != wantCreated || bet.Status != domain.BetPending {
			t.Errorf("intento %d: created = %v, estado = %q", i+1, created, bet.Status)
		}
	}
	if charger.calls != 1 {
		t.Errorf("cobros = %d, se esperaba 1", charger.calls)
	}
}

// El usuario cierra la app justo después de apostar: el cobro debe terminar igual.
func TestBetSaga_TerminaAunqueElUsuarioSeVaya(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	bets := &fakeSagaBets{}

	bet, _, err := NewBetSaga(bets, &fakeCharger{}, slog.New(slog.NewTextHandler(io.Discard, nil))).
		PlaceBet(ctx, "ana-id", 2_000, nil, "clave-1")

	if err != nil || bet.Status != domain.BetPending || bets.status != domain.BetPending {
		t.Errorf("err = %v, devuelto = %q, guardado = %q; se esperaba pending", err, bet.Status, bets.status)
	}
}
