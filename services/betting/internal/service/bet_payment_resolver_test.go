package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

type fakeResolverDeps struct {
	queue     []domain.UnpaidBet
	chargeErr error
	refundErr error
	failOnce  bool
	calls     []string
}

func (f *fakeResolverDeps) ClaimUnpaid(context.Context) (domain.UnpaidBet, bool, error) {
	if len(f.queue) == 0 {
		return domain.UnpaidBet{}, false, nil
	}
	bet := f.queue[0]
	f.queue = f.queue[1:]
	return bet, true, nil
}

func (f *fakeResolverDeps) ChargeStake(_ context.Context, _, betID string, _ int64) error {
	f.calls = append(f.calls, "cobrar "+betID)
	if f.failOnce {
		f.failOnce = false
		return errors.New("wallet caído")
	}
	return f.chargeErr
}

func (f *fakeResolverDeps) RefundStake(_ context.Context, _, betID string, _ int64) error {
	f.calls = append(f.calls, "devolver "+betID)
	return f.refundErr
}

func (f *fakeResolverDeps) MarkPaid(_ context.Context, betID string) error {
	f.calls = append(f.calls, "aceptar "+betID)
	return nil
}

func (f *fakeResolverDeps) MarkRejected(_ context.Context, betID string) error {
	f.calls = append(f.calls, "rechazar "+betID)
	return nil
}

func TestPaymentResolver(t *testing.T) {
	errDown := errors.New("wallet caído")

	tests := []struct {
		name         string
		matchStarted bool
		chargeErr    error
		refundErr    error
		wantCalls    []string
		wantErr      error
	}{
		{"cobrada a tiempo", false, nil, nil, []string{"cobrar b1", "aceptar b1"}, nil},
		{"sin saldo", false, domain.ErrInsufficientFunds, nil, []string{"cobrar b1", "rechazar b1"}, nil},
		{"sin billetera", false, domain.ErrWalletNotFound, nil, []string{"cobrar b1", "rechazar b1"}, nil},
		{"wallet sigue caído", false, errDown, nil, []string{"cobrar b1"}, errDown},
		{"el partido ya empezó", true, nil, nil, []string{"cobrar b1", "devolver b1", "rechazar b1"}, nil},
		{"ya empezó y no había saldo", true, domain.ErrInsufficientFunds, nil, []string{"cobrar b1", "rechazar b1"}, nil},
		{"falla la devolución", true, nil, errDown, []string{"cobrar b1", "devolver b1"}, errDown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deps := &fakeResolverDeps{
				queue:     []domain.UnpaidBet{{ID: "b1", UserID: "ana-id", StakeCents: 2_000, MatchStarted: tt.matchStarted}},
				chargeErr: tt.chargeErr,
				refundErr: tt.refundErr,
			}
			resolver := NewPaymentResolver(deps, deps, slog.New(slog.NewTextHandler(io.Discard, nil)))

			if err := resolver.ResolveAll(context.Background()); !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, se esperaba %v", err, tt.wantErr)
			}
			if !slices.Equal(deps.calls, tt.wantCalls) {
				t.Errorf("pasos = %q, se esperaban %q", deps.calls, tt.wantCalls)
			}
		})
	}
}

func TestPaymentResolver_VariasApuestas(t *testing.T) {
	bets := []domain.UnpaidBet{{ID: "b1"}, {ID: "b2"}}

	// Con wallet funcionando, las resuelve todas.
	deps := &fakeResolverDeps{queue: slices.Clone(bets)}
	resolver := NewPaymentResolver(deps, deps, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := resolver.ResolveAll(context.Background()); err != nil {
		t.Fatalf("ResolveAll: %v", err)
	}
	if want := []string{"cobrar b1", "aceptar b1", "cobrar b2", "aceptar b2"}; !slices.Equal(deps.calls, want) {
		t.Errorf("pasos = %q, se esperaban %q", deps.calls, want)
	}

	// Con wallet caído, no insiste con la segunda.
	deps = &fakeResolverDeps{queue: slices.Clone(bets), chargeErr: errors.New("wallet caído")}
	resolver = NewPaymentResolver(deps, deps, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := resolver.ResolveAll(context.Background()); err == nil {
		t.Error("se esperaba un error")
	}
	if want := []string{"cobrar b1"}; !slices.Equal(deps.calls, want) {
		t.Errorf("pasos = %q, se esperaban %q", deps.calls, want)
	}
}

func TestPaymentResolver_Run(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		deps := &fakeResolverDeps{
			queue:    []domain.UnpaidBet{{ID: "b1"}, {ID: "b1"}}, // la misma apuesta, una vez por vuelta
			failOnce: true,
		}
		resolver := NewPaymentResolver(deps, deps, slog.New(slog.NewTextHandler(io.Discard, nil)))

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resolver.Run(ctx, 10*time.Second) // termina solo cuando vence ctx

		if want := []string{"cobrar b1", "cobrar b1", "aceptar b1"}; !slices.Equal(deps.calls, want) {
			t.Errorf("pasos = %q, se esperaban %q", deps.calls, want)
		}
	})
}
