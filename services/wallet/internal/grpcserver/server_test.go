package grpcserver

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
)

// newTestClient arranca el servidor en una conexión en memoria y devuelve un cliente.
func newTestClient(t *testing.T) walletv1.WalletServiceClient {
	t.Helper()

	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	walletv1.RegisterWalletServiceServer(srv, New(slog.New(slog.NewTextHandler(io.Discard, nil))))

	go func() {
		// Serve termina cuando el test llama a srv.Stop(); ese error no nos interesa.
		if err := srv.Serve(lis); err != nil && err != grpc.ErrServerStopped {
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

func TestServer_MetodosTodaviaNoImplementados(t *testing.T) {
	client := newTestClient(t)

	_, err := client.GetWallet(context.Background(), &walletv1.GetWalletRequest{UserId: "usuario-de-prueba"})

	if got := status.Code(err); got != codes.Unimplemented {
		t.Errorf("código = %v, se esperaba Unimplemented", got)
	}
}
