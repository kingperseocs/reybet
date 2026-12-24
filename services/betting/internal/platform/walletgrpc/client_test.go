package walletgrpc

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/timestamppb"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"github.com/kingperseocs/reybet/services/betting/internal/domain"
	"github.com/kingperseocs/reybet/services/betting/internal/service"
)

// El compilador comprueba que Client cumple la interfaz que usa el servicio de betting.
var _ service.WalletRepository = (*Client)(nil)

// Datos ficticios.
const (
	testUserID   = "11111111-1111-1111-1111-111111111111"
	testWalletID = "44444444-4444-4444-4444-444444444444"
)

// fakeWallet es un servidor wallet de mentira: responde lo que el test configure.
type fakeWallet struct {
	walletv1.UnimplementedWalletServiceServer

	creditErr   error
	debitErr    error
	replayed    bool
	creditCalls int
	gotCredit   *walletv1.CreditRequest
}

func (f *fakeWallet) GetWallet(_ context.Context, req *walletv1.GetWalletRequest) (*walletv1.GetWalletResponse, error) {
	if req.GetUserId() != testUserID {
		return nil, status.Error(codes.NotFound, "el usuario no tiene billetera")
	}
	return &walletv1.GetWalletResponse{Wallet: &walletv1.Wallet{
		Id: testWalletID, UserId: testUserID, Currency: "PEN", BalanceCents: 12200,
		UpdatedAt: timestamppb.New(time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)),
	}}, nil
}

func (f *fakeWallet) Credit(_ context.Context, req *walletv1.CreditRequest) (*walletv1.CreditResponse, error) {
	f.creditCalls++
	f.gotCredit = req
	if f.creditErr != nil {
		return nil, f.creditErr
	}
	return &walletv1.CreditResponse{
		Transaction: &walletv1.Transaction{
			Id: "tx-1", WalletId: testWalletID, Type: req.GetType(),
			AmountCents: req.GetAmountCents(), BalanceAfterCents: 12200 + req.GetAmountCents(),
			CreatedAt: timestamppb.Now(),
		},
		Replayed: f.replayed,
	}, nil
}

func (f *fakeWallet) Debit(_ context.Context, req *walletv1.DebitRequest) (*walletv1.DebitResponse, error) {
	if f.debitErr != nil {
		return nil, f.debitErr
	}
	return &walletv1.DebitResponse{Transaction: &walletv1.Transaction{
		Id: "tx-2", WalletId: testWalletID, Type: req.GetType(), AmountCents: -req.GetAmountCents(),
	}}, nil
}

// newTestClient levanta el wallet falso en memoria y devuelve el adaptador conectado a él.
func newTestClient(t *testing.T, fake *fakeWallet) *Client {
	t.Helper()

	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	walletv1.RegisterWalletServiceServer(srv, fake)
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
		t.Fatalf("crear conexión: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("cerrar conexión: %v", err)
		}
	})
	return New(conn)
}

func TestFindByUser(t *testing.T) {
	c := newTestClient(t, &fakeWallet{})

	w, err := c.FindByUser(context.Background(), testUserID)
	if err != nil {
		t.Fatalf("FindByUser: %v", err)
	}
	if w.ID != testWalletID || w.BalanceCents != 12200 || w.Type != "real" || w.UpdatedAt.IsZero() {
		t.Errorf("billetera = %+v", w)
	}
}

func TestDeposit(t *testing.T) {
	fake := &fakeWallet{}
	c := newTestClient(t, fake)

	tx, created, err := c.Deposit(context.Background(), testUserID, testWalletID, 10000, "  clave-1  ")
	if err != nil {
		t.Fatalf("Deposit: %v", err)
	}
	if !created || tx.Type != domain.TxDeposit || tx.AmountCents != 10000 {
		t.Errorf("tx = %+v, created = %v", tx, created)
	}
	// La clave llega a wallet limpia y con su prefijo.
	if got := fake.gotCredit.GetIdempotencyKey(); got != "deposit:clave-1" {
		t.Errorf("idempotency_key = %q, se esperaba %q", got, "deposit:clave-1")
	}
}

func TestDeposit_ReintentoDevuelveCreatedFalse(t *testing.T) {
	c := newTestClient(t, &fakeWallet{replayed: true})

	_, created, err := c.Deposit(context.Background(), testUserID, testWalletID, 10000, "clave-1")
	if err != nil {
		t.Fatalf("Deposit: %v", err)
	}
	if created {
		t.Error("un reintento debe devolver created = false (el handler responde 200, no 201)")
	}
}

// Las validaciones de betting fallan ANTES de llamar a wallet.
func TestDeposit_ValidacionesLocales(t *testing.T) {
	tests := []struct {
		name   string
		amount int64
		key    string
		want   error
	}{
		{"monto cero", 0, "k", domain.ErrInvalidAmount},
		{"sobre el máximo", domain.MaxDepositCents + 1, "k", domain.ErrDepositLimit},
		{"sin clave", 100, "   ", domain.ErrInvalidIdempotency},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeWallet{}
			c := newTestClient(t, fake)

			_, _, err := c.Deposit(context.Background(), testUserID, testWalletID, tt.amount, tt.key)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, se esperaba %v", err, tt.want)
			}
			if fake.creditCalls != 0 {
				t.Error("no debió llamar a wallet")
			}
		})
	}
}

// Depositar en la billetera de OTRO usuario: responde "no encontrada" y no mueve dinero.
func TestDeposit_BilleteraAjena(t *testing.T) {
	fake := &fakeWallet{}
	c := newTestClient(t, fake)

	_, _, err := c.Deposit(context.Background(), testUserID, "99999999-9999-9999-9999-999999999999", 100, "k")
	if !errors.Is(err, domain.ErrWalletNotFound) {
		t.Errorf("err = %v, se esperaba ErrWalletNotFound", err)
	}
	if fake.creditCalls != 0 {
		t.Error("no debió llamar a Credit con una billetera ajena")
	}
}

// Los códigos gRPC de wallet vuelven a ser los errores que el handler de betting ya conoce.
func TestErroresDeWallet(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want error
	}{
		{"saldo insuficiente", status.Error(codes.FailedPrecondition, "saldo insuficiente"), domain.ErrInsufficientFunds},
		{"clave reutilizada", status.Error(codes.AlreadyExists, "conflicto"), domain.ErrIdempotencyConflict},
		{"wallet caído", status.Error(codes.Unavailable, "connection refused"), ErrWalletUnavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestClient(t, &fakeWallet{debitErr: tt.err})

			_, _, err := c.Withdraw(context.Background(), testUserID, testWalletID, 100, "k")
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, se esperaba %v", err, tt.want)
			}
		})
	}
}
