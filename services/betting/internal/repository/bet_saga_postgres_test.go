//go:build integration

package repository_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
	"github.com/kingperseocs/reybet/services/betting/internal/repository"
)

// Un usuario de identity: no existe en la tabla users de betting.
const identityUser = "33333333-3333-3333-3333-333333333333"

func TestBetSaga_CreateAwaiting(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	repo := repository.NewBetPostgres(pool)
	match := createMatch(t, pool, "Alianza Lima", "Universitario")
	picks := []domain.BetPick{{SelectionID: match.home, OddsMilli: 2_100}}

	first, created, err := repo.CreateAwaiting(ctx, identityUser, 2_000, picks, "apuesta-1")
	if err != nil {
		t.Fatalf("CreateAwaiting: %v", err)
	}
	if !created || first.Status != domain.BetAwaitingPayment || first.PotentialReturnCents != 4_200 {
		t.Errorf("created = %v, apuesta = %+v", created, first)
	}

	// Reintento: la misma apuesta.
	again, created, err := repo.CreateAwaiting(ctx, identityUser, 2_000, picks, "apuesta-1")
	if err != nil || created || again.ID != first.ID {
		t.Errorf("reintento: created = %v, id = %s, err = %v", created, again.ID, err)
	}

	// Misma clave con otro monto, o con otra selección: conflicto.
	if _, _, err := repo.CreateAwaiting(ctx, identityUser, 5_000, picks, "apuesta-1"); !errors.Is(err, domain.ErrIdempotencyConflict) {
		t.Errorf("otro monto: error = %v, se esperaba ErrIdempotencyConflict", err)
	}
	other := []domain.BetPick{{SelectionID: match.draw, OddsMilli: 3_200}}
	if _, _, err := repo.CreateAwaiting(ctx, identityUser, 2_000, other, "apuesta-1"); !errors.Is(err, domain.ErrIdempotencyConflict) {
		t.Errorf("otra selección: error = %v, se esperaba ErrIdempotencyConflict", err)
	}
	if n := countBets(t, pool); n != 1 {
		t.Errorf("apuestas guardadas = %d, se esperaba 1", n)
	}
}

func TestBetSaga_CreateAwaiting_Concurrente(t *testing.T) {
	pool := newTestPool(t)
	repo := repository.NewBetPostgres(pool)
	match := createMatch(t, pool, "Alianza Lima", "Universitario")
	picks := []domain.BetPick{{SelectionID: match.home, OddsMilli: 2_100}}

	var wg sync.WaitGroup
	var mu sync.Mutex
	createdCount := 0
	for range 10 {
		wg.Go(func() {
			_, created, err := repo.CreateAwaiting(context.Background(), identityUser, 2_000, picks, "doble-clic")
			if err != nil {
				t.Errorf("CreateAwaiting: %v", err)
			}
			mu.Lock()
			defer mu.Unlock()
			if created {
				createdCount++
			}
		})
	}
	wg.Wait()

	if n := countBets(t, pool); createdCount != 1 || n != 1 {
		t.Errorf("created = %d, guardadas = %d; se esperaba 1 y 1", createdCount, n)
	}
}

func TestBetSaga_ResolverPago(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	repo := repository.NewBetPostgres(pool)
	match := createMatch(t, pool, "Alianza Lima", "Universitario")
	picks := []domain.BetPick{{SelectionID: match.home, OddsMilli: 2_100}}

	tests := []struct {
		name string
		mark func(context.Context, string) error
		want domain.BetStatus
	}{
		{"cobrada", repo.MarkPaid, domain.BetPending},
		{"rechazada", repo.MarkRejected, domain.BetRejected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bet, _, err := repo.CreateAwaiting(ctx, identityUser, 2_000, picks, tt.name)
			if err != nil {
				t.Fatalf("CreateAwaiting: %v", err)
			}
			if err := tt.mark(ctx, bet.ID); err != nil {
				t.Fatalf("resolver pago: %v", err)
			}

			// Ya resuelta: nadie puede cambiarla otra vez.
			for _, mark := range []func(context.Context, string) error{repo.MarkPaid, repo.MarkRejected} {
				if err := mark(ctx, bet.ID); !errors.Is(err, domain.ErrBetNotAwaitingPayment) {
					t.Errorf("segundo cambio: error = %v, se esperaba ErrBetNotAwaitingPayment", err)
				}
			}
			var status string
			if err := pool.QueryRow(ctx, "SELECT status FROM bets WHERE id = $1", bet.ID).Scan(&status); err != nil {
				t.Fatalf("leer estado: %v", err)
			}
			if status != string(tt.want) {
				t.Errorf("estado = %q, se esperaba %q", status, tt.want)
			}
		})
	}
}
