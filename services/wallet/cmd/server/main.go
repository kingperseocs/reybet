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

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"github.com/kingperseocs/reybet/services/wallet/internal/grpcserver"
)

func main() {
	if err := run(); err != nil {
		slog.Error("wallet terminó con error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	addr := os.Getenv("WALLET_GRPC_ADDR")
	if addr == "" {
		addr = ":9090"
	}

	// Ctrl+C (o SIGTERM en Docker/Kubernetes) cancela este contexto.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("escuchar en %s: %w", addr, err)
	}

	srv := grpc.NewServer()

	// 1. Nuestro servicio.
	walletv1.RegisterWalletServiceServer(srv, grpcserver.New(logger))

	// 2. Health check estándar de gRPC: lo usan los balanceadores y Kubernetes
	//    para saber si el servicio está listo para recibir tráfico.
	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(srv, healthSrv)
	healthSrv.SetServingStatus(walletv1.WalletService_ServiceDesc.ServiceName, healthpb.HealthCheckResponse_SERVING)

	// 3. Reflection: permite que herramientas como grpcurl o Postman descubran
	//    los servicios sin tener el .proto (útil en desarrollo).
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

	// Apagado ordenado: primero avisamos "ya no estoy disponible" y luego
	// esperamos a que terminen las llamadas en curso.
	logger.Info("apagando wallet")
	healthSrv.Shutdown()
	srv.GracefulStop()
	logger.Info("wallet detenido")
	return nil
}
