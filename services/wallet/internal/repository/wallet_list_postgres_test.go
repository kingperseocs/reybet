//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/kingperseocs/reybet/services/wallet/internal/domain"
)

func TestWalletPostgres_CreateForUser(t *testing.T) {
	repo := newTestRepo(t, 0)
	ctx := context.Background()
	newUser := "33333333-3333-3333-3333-333333333333"

	w, created, err := repo.CreateForUser(ctx, newUser)
	if err != nil {
		t.Fatalf("crear: %v", err)
	}
	if !created || w.UserID != newUser || w.BalanceCents != 0 || w.Currency != "PEN" {
		t.Errorf("billetera = %+v, created = %v", w, created)
	}

	// Segunda llamada: no crea otra, devuelve la misma.
	again, created, err := repo.CreateForUser(ctx, newUser)
	if err != nil {
		t.Fatalf("crear otra vez: %v", err)
	}
	if created || again.ID != w.ID {
		t.Errorf("segunda llamada: created = %v, id = %s (se esperaba %s)", created, again.ID, w.ID)
	}
}

func TestWalletPostgres_ListTransactions_Paginacion(t *testing.T) {
	repo := newTestRepo(t, 0)
	ctx := context.Background()

	// 5 depósitos de 1, 2, 3, 4 y 5 soles.
	for i := 1; i <= 5; i++ {
		m := domain.Movement{UserID: testUserID, AmountCents: int64(i * 100), Type: domain.TxDeposit, IdempotencyKey: fmt.Sprintf("dep:%d", i)}
		if _, _, err := repo.Apply(ctx, domain.Credit, m); err != nil {
			t.Fatalf("depósito %d: %v", i, err)
		}
	}

	// Recorrer todo en páginas de 2: 2 + 2 + 1.
	var (
		amounts []int64
		after   *domain.TransactionCursor
		pages   int
	)
	for {
		txs, hasMore, err := repo.ListTransactions(ctx, testUserID, 2, after)
		if err != nil {
			t.Fatalf("listar: %v", err)
		}
		pages++
		for _, tx := range txs {
			amounts = append(amounts, tx.AmountCents)
		}
		if !hasMore {
			break
		}
		last := txs[len(txs)-1]
		after = &domain.TransactionCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}

	if pages != 3 {
		t.Errorf("páginas = %d, se esperaba 3", pages)
	}
	// Del más reciente al más antiguo, sin repetir ni saltar ninguno.
	want := []int64{500, 400, 300, 200, 100}
	if fmt.Sprint(amounts) != fmt.Sprint(want) {
		t.Errorf("montos = %v, se esperaba %v", amounts, want)
	}
}

func TestWalletPostgres_ListTransactions_BilleteraInexistente(t *testing.T) {
	repo := newTestRepo(t, 0)

	_, _, err := repo.ListTransactions(context.Background(), "99999999-9999-9999-9999-999999999999", 20, nil)
	if !errors.Is(err, domain.ErrWalletNotFound) {
		t.Errorf("err = %v, se esperaba ErrWalletNotFound", err)
	}
}
