//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kingperseocs/reybet/services/wallet/internal/domain"
)

// Datos ficticios.
const (
	testUserID = "11111111-1111-1111-1111-111111111111"
	testBetID  = "22222222-2222-2222-2222-222222222222"
)

// newTestRepo conecta a TEST_DATABASE_URL, vacía las tablas y crea una billetera con saldo.
func newTestRepo(t *testing.T, balance int64) *WalletPostgres {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL no está definida")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("conectar: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, `TRUNCATE wallet_transactions, wallets`); err != nil {
		t.Fatalf("limpiar tablas: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO wallets (user_id, balance_cents) VALUES ($1, $2)`, testUserID, balance); err != nil {
		t.Fatalf("crear billetera: %v", err)
	}
	return NewWalletPostgres(pool)
}

func stake(amount int64, key string) domain.Movement {
	return domain.Movement{
		UserID:         testUserID,
		AmountCents:    amount,
		Type:           domain.TxBetStake,
		ReferenceID:    testBetID,
		IdempotencyKey: key,
	}
}

func TestWalletPostgres_GetByUser(t *testing.T) {
	repo := newTestRepo(t, 5000)
	ctx := context.Background()

	w, err := repo.GetByUser(ctx, testUserID)
	if err != nil {
		t.Fatalf("GetByUser: %v", err)
	}
	if w.BalanceCents != 5000 || w.Currency != "PEN" {
		t.Errorf("billetera = %+v", w)
	}

	_, err = repo.GetByUser(ctx, "99999999-9999-9999-9999-999999999999")
	if !errors.Is(err, domain.ErrWalletNotFound) {
		t.Errorf("err = %v, se esperaba ErrWalletNotFound", err)
	}
}

func TestWalletPostgres_DebitoYCredito(t *testing.T) {
	repo := newTestRepo(t, 5000)
	ctx := context.Background()

	debit, replayed, err := repo.Apply(ctx, domain.Debit, stake(2000, "bet_stake:1"))
	if err != nil {
		t.Fatalf("débito: %v", err)
	}
	if replayed || debit.AmountCents != -2000 || debit.BalanceAfterCents != 3000 || debit.ID == "" {
		t.Errorf("débito = %+v, replayed = %v", debit, replayed)
	}

	win := domain.Movement{UserID: testUserID, AmountCents: 4200, Type: domain.TxBetWin, ReferenceID: testBetID, IdempotencyKey: "bet_win:1"}
	credit, _, err := repo.Apply(ctx, domain.Credit, win)
	if err != nil {
		t.Fatalf("crédito: %v", err)
	}
	if credit.AmountCents != 4200 || credit.BalanceAfterCents != 7200 {
		t.Errorf("crédito = %+v", credit)
	}

	w, err := repo.GetByUser(ctx, testUserID)
	if err != nil {
		t.Fatalf("GetByUser: %v", err)
	}
	if w.BalanceCents != 7200 {
		t.Errorf("saldo = %d, se esperaba 7200", w.BalanceCents)
	}
}

func TestWalletPostgres_SaldoInsuficiente(t *testing.T) {
	repo := newTestRepo(t, 1000)

	_, _, err := repo.Apply(context.Background(), domain.Debit, stake(1001, "bet_stake:1"))
	if !errors.Is(err, domain.ErrInsufficientFunds) {
		t.Errorf("err = %v, se esperaba ErrInsufficientFunds", err)
	}
}

func TestWalletPostgres_Idempotencia(t *testing.T) {
	repo := newTestRepo(t, 5000)
	ctx := context.Background()

	first, _, err := repo.Apply(ctx, domain.Debit, stake(2000, "bet_stake:1"))
	if err != nil {
		t.Fatalf("primer débito: %v", err)
	}

	// Reintento con los mismos datos: devuelve el original y NO cobra de nuevo.
	again, replayed, err := repo.Apply(ctx, domain.Debit, stake(2000, "bet_stake:1"))
	if err != nil {
		t.Fatalf("reintento: %v", err)
	}
	if !replayed || again.ID != first.ID {
		t.Errorf("reintento: replayed = %v, id = %s (se esperaba %s)", replayed, again.ID, first.ID)
	}

	// La misma clave con otro monto: conflicto.
	_, _, err = repo.Apply(ctx, domain.Debit, stake(3000, "bet_stake:1"))
	if !errors.Is(err, domain.ErrIdempotencyKeyConflict) {
		t.Errorf("err = %v, se esperaba ErrIdempotencyKeyConflict", err)
	}

	w, err := repo.GetByUser(ctx, testUserID)
	if err != nil {
		t.Fatalf("GetByUser: %v", err)
	}
	if w.BalanceCents != 3000 {
		t.Errorf("saldo = %d, se esperaba 3000 (se cobró una sola vez)", w.BalanceCents)
	}
}

func TestWalletPostgres_BilleteraInexistente(t *testing.T) {
	repo := newTestRepo(t, 0)
	m := stake(100, "bet_stake:1")
	m.UserID = "99999999-9999-9999-9999-999999999999"

	_, _, err := repo.Apply(context.Background(), domain.Debit, m)
	if !errors.Is(err, domain.ErrWalletNotFound) {
		t.Errorf("err = %v, se esperaba ErrWalletNotFound", err)
	}
}

// 20 débitos de S/10 a la vez sobre S/100: exactamente 10 deben pasar y el saldo debe quedar en 0.
// Sin el FOR UPDATE, varias goroutines leerían el mismo saldo y se cobraría de más o de menos.
func TestWalletPostgres_DebitosConcurrentes(t *testing.T) {
	repo := newTestRepo(t, 10000)
	ctx := context.Background()

	var (
		wg           sync.WaitGroup
		mu           sync.Mutex
		ok, rejected int
	)
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := repo.Apply(ctx, domain.Debit, stake(1000, fmt.Sprintf("bet_stake:%d", i)))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, domain.ErrInsufficientFunds):
				rejected++
			default:
				t.Errorf("error inesperado: %v", err)
			}
		}()
	}
	wg.Wait()

	if ok != 10 || rejected != 10 {
		t.Errorf("ok = %d, rechazados = %d; se esperaba 10 y 10", ok, rejected)
	}
	w, err := repo.GetByUser(ctx, testUserID)
	if err != nil {
		t.Fatalf("GetByUser: %v", err)
	}
	if w.BalanceCents != 0 {
		t.Errorf("saldo = %d, se esperaba 0", w.BalanceCents)
	}
}
