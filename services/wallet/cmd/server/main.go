// El servidor gRPC de wallet: el dueño del dinero de reybet.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"github.com/kingperseocs/reybet/services/wallet/internal/grpcserver"
	"github.com/kingperseocs/reybet/services/wallet/internal/repository"
)

func main() {
	if err := run(); err != nil {
		slog.Error("wallet terminó con error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL es obligatoria")
	}
	addr := os.Getenv("WALLET_GRPC_ADDR")
	if addr == "" {
		addr = ":9090"
	}

	// Ctrl+C (o SIGTERM en Docker/Kubernetes) cancela este contexto.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 1. Base de datos propia de wallet.
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("crear pool de Postgres: %w", err)
	}
	defer pool.Close()

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("conectar a Postgres: %w", err)
	}
	logger.Info("conectado a Postgres (base wallet)")

	// 2. Servidor gRPC.
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("escuchar en %s: %w", addr, err)
	}

	srv := grpc.NewServer()
	walletv1.RegisterWalletServiceServer(srv, grpcserver.New(repository.NewWalletPostgres(pool), logger))

	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(srv, healthSrv)
	healthSrv.SetServingStatus(walletv1.WalletService_ServiceDesc.ServiceName, healthpb.HealthCheckResponse_SERVING)

	reflection.Register(srv)

	errCh := make(chan error, 1)
	go func() {
		logger.Info("wallet gRPC escuchando", "addr", lis.Addr().String())
		errCh <- srv.Serve(lis)
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return fmt.Errorf("servidor gRPC: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	logger.Info("apagando wallet")
	healthSrv.Shutdown()
	srv.GracefulStop()
	logger.Info("wallet detenido")
	return nil
}
