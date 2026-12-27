// El worker liquida apuestas: lee mensajes de SQS, paga los premios y anota el resultado.
// También resuelve las apuestas cuyo cobro quedó sin confirmar.
// Es un programa aparte de la API: se ejecuta con "go run ./cmd/worker".
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
	"github.com/kingperseocs/reybet/services/betting/internal/platform/postgres"
	"github.com/kingperseocs/reybet/services/betting/internal/platform/queue"
	"github.com/kingperseocs/reybet/services/betting/internal/platform/walletgrpc"
	"github.com/kingperseocs/reybet/services/betting/internal/repository"
	"github.com/kingperseocs/reybet/services/betting/internal/service"
)

// paymentCheckInterval es cada cuánto se buscan apuestas con el cobro sin confirmar.
const paymentCheckInterval = 10 * time.Second

// betSettler liquida una apuesta. Hay dos versiones: con la billetera local
// (repository.SettlementPostgres) o con el servicio wallet (service.BetSettler).
type betSettler interface {
	SettleBet(ctx context.Context, betID string) (domain.Settlement, error)
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("el worker terminó con error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	// 1. Configuración.
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	databaseURL := os.Getenv("DATABASE_URL")
	queueURL := os.Getenv("SETTLEMENT_QUEUE_URL")
	if databaseURL == "" || queueURL == "" {
		return errors.New("faltan DATABASE_URL o SETTLEMENT_QUEUE_URL")
	}
	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "us-east-1"
	}
	workers := 5
	if raw := os.Getenv("WORKER_CONCURRENCY"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return errors.New("WORKER_CONCURRENCY debe ser un número entero mayor que 0")
		}
		workers = n
	}

	// 2. Ctrl+C (o la señal de apagado de Docker/AWS) cancela este contexto.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 3. Dependencias.
	pool, err := postgres.NewPool(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	sqsClient, err := queue.NewSQSClient(ctx, queue.Config{Region: region, Endpoint: os.Getenv("SQS_ENDPOINT")})
	if err != nil {
		return err
	}

	// 4. Interruptor Strangler, igual que en la API: billetera local (por defecto) o servicio wallet.
	settlements := repository.NewSettlementPostgres(pool)
	var settler betSettler = settlements
	if walletAddr := os.Getenv("WALLET_SERVICE_ADDR"); walletAddr != "" {
		conn, err := grpc.NewClient(walletAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return fmt.Errorf("crear cliente gRPC de wallet: %w", err)
		}
		defer func() {
			if err := conn.Close(); err != nil {
				logger.Error("cerrar conexión con wallet", "error", err)
			}
		}()
		walletClient := walletgrpc.New(conn)
		settler = service.NewBetSettler(settlements, walletClient)

		// En paralelo con la cola: resolver los cobros sin confirmar.
		var wg sync.WaitGroup
		defer wg.Wait() // al apagar, espera a que termine antes de cerrar la conexión
		wg.Go(func() {
			resolver := service.NewPaymentResolver(repository.NewBetPostgres(pool), walletClient, logger)
			resolver.Run(ctx, paymentCheckInterval)
		})
		logger.Info("premios y cobros vía servicio wallet (gRPC)", "addr", walletAddr)
	} else {
		logger.Info("premios vía PostgreSQL local")
	}

	// 5. Qué hacer con cada mensaje: liquidar la apuesta.
	handler := func(ctx context.Context, msg queue.SettleBetMessage) error {
		result, err := settler.SettleBet(ctx, msg.BetID)
		if err != nil {
			if errors.Is(err, domain.ErrBetNotFound) {
				// La apuesta no existe: reintentar no sirve, que el consumer lo descarte.
				return queue.Permanent(err)
			}
			return err // cualquier otro error: se reintenta
		}
		logger.Info("apuesta procesada", "bet_id", msg.BetID, "status", result.Status, "payout_cents", result.PayoutCents)
		return nil
	}

	// 6. Arrancar. Run bloquea hasta Ctrl+C y luego espera a los workers.
	logger.Info("worker de liquidación iniciado", "workers", workers)
	queue.NewConsumer(sqsClient, queueURL, workers, handler, logger).Run(ctx)
	return nil
}
