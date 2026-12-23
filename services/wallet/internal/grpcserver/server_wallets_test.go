package grpcserver

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"github.com/kingperseocs/reybet/services/wallet/internal/domain"
)

// Métodos nuevos de WalletStore para el fakeStore de server_test.go.

func (f *fakeStore) CreateForUser(_ context.Context, _ string) (domain.Wallet, bool, error) {
	return f.wallet, !f.replayed, f.err
}

func (f *fakeStore) ListTransactions(_ context.Context, _ string, _ int, _ *domain.TransactionCursor) ([]domain.Transaction, bool, error) {
	return nil, false, f.err
}

// pagingStore simula una lista de 3 movimientos y anota lo que recibe.
type pagingStore struct {
	*fakeStore
	gotLimit int
	gotAfter *domain.TransactionCursor
}

var pagingTime = time.Date(2026, 12, 22, 12, 0, 0, 123456000, time.UTC)

func (p *pagingStore) ListTransactions(_ context.Context, _ string, limit int, after *domain.TransactionCursor) ([]domain.Transaction, bool, error) {
	p.gotLimit, p.gotAfter = limit, after
	if after == nil {
		// Primera página: 2 movimientos y hay más.
		return []domain.Transaction{
			{ID: "tx-3", Type: domain.TxDeposit, AmountCents: 300, CreatedAt: pagingTime.Add(2 * time.Second)},
			{ID: "tx-2", Type: domain.TxDeposit, AmountCents: 200, CreatedAt: pagingTime},
		}, true, nil
	}
	// Segunda página: el último.
	return []domain.Transaction{
		{ID: "tx-1", Type: domain.TxDeposit, AmountCents: 100, CreatedAt: pagingTime.Add(-time.Second)},
	}, false, nil
}

func TestCreateWallet(t *testing.T) {
	store := &fakeStore{wallet: domain.Wallet{ID: "w-1", UserID: testUserID, Currency: "PEN"}}
	client := newTestClient(t, store)

	resp, err := client.CreateWallet(context.Background(), &walletv1.CreateWalletRequest{UserId: testUserID})
	if err != nil {
		t.Fatalf("CreateWallet: %v", err)
	}
	if !resp.GetCreated() || resp.GetWallet().GetId() != "w-1" {
		t.Errorf("respuesta = %+v", resp)
	}

	_, err = client.CreateWallet(context.Background(), &walletv1.CreateWalletRequest{UserId: "abc"})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("user_id inválido: código = %v, se esperaba InvalidArgument", status.Code(err))
	}
}

func TestListTransactions_PaginaConToken(t *testing.T) {
	store := &pagingStore{fakeStore: &fakeStore{}}
	client := newTestClient(t, store)
	ctx := context.Background()

	// Página 1: sin token y page_size por defecto.
	first, err := client.ListTransactions(ctx, &walletv1.ListTransactionsRequest{UserId: testUserID})
	if err != nil {
		t.Fatalf("página 1: %v", err)
	}
	if store.gotLimit != defaultPageSize || store.gotAfter != nil {
		t.Errorf("página 1: limit = %d, after = %v", store.gotLimit, store.gotAfter)
	}
	if len(first.GetTransactions()) != 2 || first.GetNextPageToken() == "" {
		t.Fatalf("página 1 = %+v", first)
	}

	// Página 2: con el token de la página 1. El store debe recibir el cursor del último (tx-2).
	second, err := client.ListTransactions(ctx, &walletv1.ListTransactionsRequest{
		UserId:    testUserID,
		PageSize:  2,
		PageToken: first.GetNextPageToken(),
	})
	if err != nil {
		t.Fatalf("página 2: %v", err)
	}
	if store.gotAfter == nil || store.gotAfter.ID != "tx-2" || !store.gotAfter.CreatedAt.Equal(pagingTime) {
		t.Errorf("cursor recibido = %+v, se esperaba tx-2 en %v", store.gotAfter, pagingTime)
	}
	if len(second.GetTransactions()) != 1 || second.GetNextPageToken() != "" {
		t.Errorf("página 2 = %+v (no debería haber más páginas)", second)
	}
}

func TestListTransactions_Validaciones(t *testing.T) {
	tests := []struct {
		name      string
		req       *walletv1.ListTransactionsRequest
		wantCode  codes.Code
		wantLimit int
	}{
		{"page_size negativo", &walletv1.ListTransactionsRequest{UserId: testUserID, PageSize: -1}, codes.InvalidArgument, 0},
		{"page_token basura", &walletv1.ListTransactionsRequest{UserId: testUserID, PageToken: "no-es-un-token"}, codes.InvalidArgument, 0},
		{"user_id inválido", &walletv1.ListTransactionsRequest{UserId: "abc"}, codes.InvalidArgument, 0},
		{"page_size mayor al máximo se recorta", &walletv1.ListTransactionsRequest{UserId: testUserID, PageSize: 500}, codes.OK, maxPageSize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &pagingStore{fakeStore: &fakeStore{}}
			client := newTestClient(t, store)

			_, err := client.ListTransactions(context.Background(), tt.req)
			if got := status.Code(err); got != tt.wantCode {
				t.Errorf("código = %v, se esperaba %v (err: %v)", got, tt.wantCode, err)
			}
			if tt.wantLimit != 0 && store.gotLimit != tt.wantLimit {
				t.Errorf("limit = %d, se esperaba %d", store.gotLimit, tt.wantLimit)
			}
		})
	}
}

func TestListTransactions_BilleteraInexistente(t *testing.T) {
	client := newTestClient(t, &fakeStore{err: domain.ErrWalletNotFound})

	_, err := client.ListTransactions(context.Background(), &walletv1.ListTransactionsRequest{UserId: testUserID})
	if status.Code(err) != codes.NotFound {
		t.Errorf("código = %v, se esperaba NotFound", status.Code(err))
	}
}
