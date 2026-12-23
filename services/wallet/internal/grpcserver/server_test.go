package grpcserver

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"github.com/kingperseocs/reybet/services/wallet/internal/domain"
)

// Datos ficticios.
const (
	testUserID = "11111111-1111-1111-1111-111111111111"
	testBetID  = "22222222-2222-2222-2222-222222222222"
)

// fakeStore simula el repositorio: devuelve lo que el test configure.
type fakeStore struct {
	wallet   domain.Wallet
	err      error
	replayed bool

	gotDir      domain.Direction
	gotMovement domain.Movement
	applyCalls  int
}

func (f *fakeStore) GetByUser(_ context.Context, _ string) (domain.Wallet, error) {
	return f.wallet, f.err
}

func (f *fakeStore) Apply(_ context.Context, dir domain.Direction, m domain.Movement) (domain.Transaction, bool, error) {
	f.applyCalls++
	f.gotDir, f.gotMovement = dir, m
	if f.err != nil {
		return domain.Transaction{}, false, f.err
	}
	return domain.Transaction{
		ID:                "33333333-3333-3333-3333-333333333333",
		WalletID:          "44444444-4444-4444-4444-444444444444",
		Type:              m.Type,
		AmountCents:       m.SignedAmount(dir),
		BalanceAfterCents: 3000,
		ReferenceID:       m.ReferenceID,
		CreatedAt:         time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC),
	}, f.replayed, nil
}

// newTestClient arranca el servidor en una conexión en memoria y devuelve un cliente.
func newTestClient(t *testing.T, store WalletStore) walletv1.WalletServiceClient {
	t.Helper()

	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	walletv1.RegisterWalletServiceServer(srv, New(store, slog.New(slog.NewTextHandler(io.Discard, nil))))

	go func() {
		if err := srv.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Errorf("servidor de prueba: %v", err)
		}
	}()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("crear cliente: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("cerrar conexión: %v", err)
		}
	})
	return walletv1.NewWalletServiceClient(conn)
}

func validDebit() *walletv1.DebitRequest {
	return &walletv1.DebitRequest{
		UserId:         testUserID,
		AmountCents:    2000,
		Type:           walletv1.TransactionType_TRANSACTION_TYPE_BET_STAKE,
		ReferenceId:    testBetID,
		IdempotencyKey: "bet_stake:" + testBetID,
	}
}

func TestGetWallet(t *testing.T) {
	store := &fakeStore{wallet: domain.Wallet{ID: "w-1", UserID: testUserID, Currency: "PEN", BalanceCents: 12200}}
	client := newTestClient(t, store)

	resp, err := client.GetWallet(context.Background(), &walletv1.GetWalletRequest{UserId: testUserID})
	if err != nil {
		t.Fatalf("GetWallet: %v", err)
	}
	if got := resp.GetWallet().GetBalanceCents(); got != 12200 {
		t.Errorf("balance = %d, se esperaba 12200", got)
	}
}

func TestDebit_Exitoso(t *testing.T) {
	store := &fakeStore{}
	client := newTestClient(t, store)

	resp, err := client.Debit(context.Background(), validDebit())
	if err != nil {
		t.Fatalf("Debit: %v", err)
	}

	// El servidor tradujo bien el request al dominio...
	if store.gotDir != domain.Debit || store.gotMovement.Type != domain.TxBetStake || store.gotMovement.AmountCents != 2000 {
		t.Errorf("el store recibió dir=%v movement=%+v", store.gotDir, store.gotMovement)
	}
	// ...y la respuesta al Protobuf.
	tx := resp.GetTransaction()
	if tx.GetAmountCents() != -2000 || tx.GetType() != walletv1.TransactionType_TRANSACTION_TYPE_BET_STAKE || resp.GetReplayed() {
		t.Errorf("respuesta = %+v", resp)
	}
}

func TestCredit_RepetidoDevuelveReplayed(t *testing.T) {
	client := newTestClient(t, &fakeStore{replayed: true})

	resp, err := client.Credit(context.Background(), &walletv1.CreditRequest{
		UserId:         testUserID,
		AmountCents:    4200,
		Type:           walletv1.TransactionType_TRANSACTION_TYPE_BET_WIN,
		ReferenceId:    testBetID,
		IdempotencyKey: "bet_win:" + testBetID,
	})
	if err != nil {
		t.Fatalf("Credit: %v", err)
	}
	if !resp.GetReplayed() || resp.GetTransaction().GetAmountCents() != 4200 {
		t.Errorf("respuesta = %+v", resp)
	}
}

// Cada error del dominio debe salir con su código gRPC.
func TestErroresComoCodigosGRPC(t *testing.T) {
	tests := []struct {
		name     string
		storeErr error
		change   func(*walletv1.DebitRequest)
		want     codes.Code
	}{
		{"billetera inexistente", domain.ErrWalletNotFound, nil, codes.NotFound},
		{"saldo insuficiente", domain.ErrInsufficientFunds, nil, codes.FailedPrecondition},
		{"idempotency_key reutilizada", domain.ErrIdempotencyKeyConflict, nil, codes.AlreadyExists},
		{"error inesperado de la base", errors.New("conexión perdida con 10.0.0.5"), nil, codes.Internal},
		{"monto cero", nil, func(r *walletv1.DebitRequest) { r.AmountCents = 0 }, codes.InvalidArgument},
		{"tipo sin especificar", nil, func(r *walletv1.DebitRequest) { r.Type = walletv1.TransactionType_TRANSACTION_TYPE_UNSPECIFIED }, codes.InvalidArgument},
		{"pagar un premio con Debit", nil, func(r *walletv1.DebitRequest) { r.Type = walletv1.TransactionType_TRANSACTION_TYPE_BET_WIN }, codes.InvalidArgument},
		{"user_id inválido", nil, func(r *walletv1.DebitRequest) { r.UserId = "abc" }, codes.InvalidArgument},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{err: tt.storeErr}
			client := newTestClient(t, store)

			req := validDebit()
			if tt.change != nil {
				tt.change(req)
			}
			_, err := client.Debit(context.Background(), req)

			if got := status.Code(err); got != tt.want {
				t.Errorf("código = %v, se esperaba %v (err: %v)", got, tt.want, err)
			}
			// Si la validación falla, ni siquiera se llega a la base de datos.
			if tt.want == codes.InvalidArgument && store.applyCalls != 0 {
				t.Error("no debió llamar al store con datos inválidos")
			}
		})
	}
}

// Un error interno no debe filtrar detalles (IPs, SQL...) al cliente.
func TestErrorInterno_NoFiltraDetalles(t *testing.T) {
	client := newTestClient(t, &fakeStore{err: errors.New("conexión perdida con 10.0.0.5")})

	_, err := client.Debit(context.Background(), validDebit())

	if msg := status.Convert(err).Message(); strings.Contains(msg, "10.0.0.5") {
		t.Errorf("el mensaje filtra detalles internos: %q", msg)
	}
}
