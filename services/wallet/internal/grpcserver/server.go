package grpcserver

import (
	"github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"log/slog"
)

// Server atiende las llamadas gRPC de WalletService

// Embebe UnimplementedWalletServiceServer: todo método que todavía no implementemos
// responde con el código Unimplemented en vez de romper la compilación. Además,
// si mañana se agrega un rpc nuevo al .proto, este servidor sigue compilando.
type Server struct {
	walletv1.UnimplementedWalletServiceServer
	logger *slog.Logger
}

// New crea el servidor
func New(logger *slog.Logger) *Server {
	return &Server{logger: logger}
}
