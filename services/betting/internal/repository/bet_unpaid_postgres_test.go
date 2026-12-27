//go:build integration

package repository_test

import (
	"context"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
	"github.com/kingperseocs/reybet/services/betting/internal/repository"
)

// createUnpaid guarda una apuesta de S/ 20 sin confirmar.
// Si due es true, ya le toca revisión (como si hubieran pasado los 30 segundos).
func createUnpaid(t *testing.T, pool *pgxpool.Pool, m testMatch, key string, due bool) string {
	t.Helper()
	ctx := context.Background()
	picks := []domain.BetPick{{SelectionID: m.home, OddsMilli: 2_100}}

	bet, _, err := repository.NewBetPostgres(pool).CreateAwaiting(ctx, identityUser, 2_000, picks, key)
	if err != nil {
		t.Fatalf("CreateAwaiting: %v", err)
	}
	if due {
		if _, err := pool.Exec(ctx, "UPDATE bets SET payment_retry_at = now() WHERE id = $1", bet.ID); err != nil {
			t.Fatalf("adelantar la revisión: %v", err)
		}
	}
	return bet.ID
}

func TestClaimUnpaid_ReservaUnaSolaVez(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	repo := repository.NewBetPostgres(pool)
	match := createMatch(t, pool, "Alianza Lima", "Universitario")

	createUnpaid(t, pool, match, "recien-creada", false) // la API todavía puede estar cobrándola
	paid := createUnpaid(t, pool, match, "ya-cobrada", true)
	if err := repo.MarkPaid(ctx, paid); err != nil {
		t.Fatalf("MarkPaid: %v", err)
	}
	want := createUnpaid(t, pool, match, "sin-confirmar", true)

	bet, found, err := repo.ClaimUnpaid(ctx)
	if err != nil {
		t.Fatalf("ClaimUnpaid: %v", err)
	}
	if !found || bet != (domain.UnpaidBet{ID: want, UserID: identityUser, StakeCents: 2_000}) {
		t.Errorf("found = %v, apuesta = %+v", found, bet)
	}

	// Está reservada: la segunda llamada no encuentra nada.
	if bet, found, err := repo.ClaimUnpaid(ctx); err != nil || found {
		t.Errorf("segunda llamada: found = %v, apuesta = %+v, err = %v", found, bet, err)
	}
}

func TestClaimUnpaid_PartidoEmpezado(t *testing.T) {
	changes := map[string]string{
		"ya pasó la hora": "UPDATE events SET starts_at = now() - interval '1 minute'",
		"cancelado":       "UPDATE events SET status = 'cancelled'",
	}
	for name, sql := range changes {
		t.Run(name, func(t *testing.T) {
			pool := newTestPool(t)
			ctx := context.Background()
			createUnpaid(t, pool, createMatch(t, pool, "Alianza Lima", "Universitario"), "clave-1", true)
			if _, err := pool.Exec(ctx, sql); err != nil {
				t.Fatalf("cambiar el partido: %v", err)
			}

			bet, found, err := repository.NewBetPostgres(pool).ClaimUnpaid(ctx)
			if err != nil || !found || !bet.MatchStarted {
				t.Errorf("found = %v, MatchStarted = %v, err = %v", found, bet.MatchStarted, err)
			}
		})
	}
}

// Diez procesos a la vez y cinco apuestas: cada apuesta la toma uno solo.
func TestClaimUnpaid_Concurrente(t *testing.T) {
	pool := newTestPool(t)
	repo := repository.NewBetPostgres(pool)
	match := createMatch(t, pool, "Alianza Lima", "Universitario")
	for _, key := range []string{"a", "b", "c", "d", "e"} {
		createUnpaid(t, pool, match, key, true)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	claims := map[string]int{}
	for range 10 {
		wg.Go(func() {
			for {
				bet, found, err := repo.ClaimUnpaid(context.Background())
				if err != nil {
					t.Errorf("ClaimUnpaid: %v", err)
					return
				}
				if !found {
					return
				}
				mu.Lock()
				claims[bet.ID]++
				mu.Unlock()
			}
		})
	}
	wg.Wait()

	if len(claims) != 5 {
		t.Errorf("apuestas tomadas = %d, se esperaban 5", len(claims))
	}
	for id, n := range claims {
		if n != 1 {
			t.Errorf("apuesta %s: tomada %d veces, se esperaba 1", id, n)
		}
	}
}
