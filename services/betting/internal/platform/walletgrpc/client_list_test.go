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
)

// scriptFake es un wallet falso al que le decimos qué responder en cada prueba.
type scriptFake struct {
	walletv1.UnimplementedWalletServiceServer

	// GetWallet
	getErr error

	// Credit
	creditCalled bool
	gotCredit    *walletv1.CreditRequest
	creditErr    error

	gotDebit *walletv1.DebitRequest
	debitErr error

	// ListTransactions
	gotList  *walletv1.ListTransactionsRequest
	listResp *walletv1.ListTransactionsResponse
	listErr  error
}

func (f *scriptFake) GetWallet(_ context.Context, _ *walletv1.GetWalletRequest) (*walletv1.GetWalletResponse, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return &walletv1.GetWalletResponse{Wallet: &walletv1.Wallet{Id: "w-ana"}}, nil
}

func (f *scriptFake) Credit(_ context.Context, req *walletv1.CreditRequest) (*walletv1.CreditResponse, error) {
	f.creditCalled = true
	f.gotCredit = req
	if f.creditErr != nil {
		return nil, f.creditErr
	}
	return &walletv1.CreditResponse{Transaction: &walletv1.Transaction{Id: "tx-1"}}, nil
}

func (f *scriptFake) Debit(_ context.Context, req *walletv1.DebitRequest) (*walletv1.DebitResponse, error) {
	f.gotDebit = req
	if f.debitErr != nil {
		return nil, f.debitErr
	}
	return &walletv1.DebitResponse{Transaction: &walletv1.Transaction{Id: "tx-1"}}, nil
}

func (f *scriptFake) ListTransactions(_ context.Context, req *walletv1.ListTransactionsRequest) (*walletv1.ListTransactionsResponse, error) {
	f.gotList = req
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.listResp, nil
}

// newScriptClient levanta el wallet falso en memoria (bufconn) y devuelve un Client conectado.
func newScriptClient(t *testing.T, f *scriptFake) *Client {
	t.Helper()

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	walletv1.RegisterWalletServiceServer(srv, f)

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		if err := <-serveErr; err != nil {
			t.Errorf("servidor falso: %v", err)
		}
	})

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("conectar: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("cerrar conexión: %v", err)
		}
	})

	return New(conn)
}

// El bug que arreglamos: si no se puede verificar al dueño, NO se deposita.
func TestDeposit_SiNoSePuedeVerificarElDuenoNoDeposita(t *testing.T) {
	f := &scriptFake{getErr: status.Error(codes.Unavailable, "wallet caído")}
	c := newScriptClient(t, f)

	_, _, err := c.Deposit(context.Background(), "ana-id", "w-ana", 5_000, "clave-1")
	if !errors.Is(err, ErrWalletUnavailable) {
		t.Errorf("error = %v, se esperaba ErrWalletUnavailable", err)
	}
	if f.creditCalled {
		t.Error("se llamó a Credit sin haber verificado al dueño de la billetera")
	}
}

func TestListTransactions_PasaCursorYLimit(t *testing.T) {
	when := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	f := &scriptFake{listResp: &walletv1.ListTransactionsResponse{
		Transactions: []*walletv1.Transaction{
			{Id: "tx-2", Type: walletv1.TransactionType_TRANSACTION_TYPE_WITHDRAWAL, AmountCents: -300, CreatedAt: timestamppb.New(when)},
			{Id: "tx-1", Type: walletv1.TransactionType_TRANSACTION_TYPE_DEPOSIT, AmountCents: 500, CreatedAt: timestamppb.New(when)},
		},
		NextPageToken: "token-pagina-2",
	}}
	c := newScriptClient(t, f)

	items, next, err := c.ListTransactions(context.Background(), "ana-id", "token-pagina-1", 2)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}

	// Lo que llegó a wallet.
	if f.gotList.GetUserId() != "ana-id" || f.gotList.GetPageSize() != 2 || f.gotList.GetPageToken() != "token-pagina-1" {
		t.Errorf("request a wallet = %+v", f.gotList)
	}

	// Lo que devolvió el adaptador.
	if next != "token-pagina-2" {
		t.Errorf("next = %q, se esperaba el page_token de wallet", next)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, se esperaban 2", len(items))
	}
	if items[0].Type != domain.TxWithdrawal || items[0].AmountCents != -300 || !items[0].CreatedAt.Equal(when) {
		t.Errorf("primer movimiento = %+v", items[0])
	}
}

func TestListTransactions_Errores(t *testing.T) {
	tests := []struct {
		name      string
		cursor    string
		limit     int
		listErr   error
		wantErr   error // nil = no debe haber error
		wantEmpty bool
		wantCall  bool
	}{
		{"cursor rechazado por wallet", "basura", 20, status.Error(codes.InvalidArgument, "page_token inválido"), domain.ErrInvalidCursor, false, true},
		{"usuario sin billetera = historial vacío", "", 20, status.Error(codes.NotFound, "no existe"), nil, true, true},
		{"wallet caído", "", 20, status.Error(codes.Unavailable, "caído"), ErrWalletUnavailable, false, true},
		{"limit fuera de rango no llama a wallet", "", 0, nil, nil, false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &scriptFake{listErr: tt.listErr}
			c := newScriptClient(t, f)

			items, next, err := c.ListTransactions(context.Background(), "ana-id", tt.cursor, tt.limit)

			if (f.gotList != nil) != tt.wantCall {
				t.Errorf("¿se llamó a wallet? = %v, se esperaba %v", f.gotList != nil, tt.wantCall)
			}
			if !tt.wantCall {
				if err == nil {
					t.Error("se esperaba un error por limit fuera de rango")
				}
				return
			}
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("error = %v, se esperaba %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if tt.wantEmpty && (len(items) != 0 || next != "") {
				t.Errorf("se esperaba historial vacío, llegó %d items y next %q", len(items), next)
			}
		})
	}
}
