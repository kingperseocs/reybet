package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kingperseocs/reybet/services/wallet/internal/events"
	"github.com/kingperseocs/reybet/services/wallet/internal/repository"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("el worker de wallet terminó con error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	databaseURL := os.Getenv("DATABASE_URL")
	queueURL := os.Getenv("USER_EVENTS_QUEUE_URL")
	if databaseURL == "" || queueURL == "" {
		return errors.New("DATABASE_URL y USER_EVENTS_QUEUE_URL son obligatorias")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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

	client, err := newSQSClient(ctx)
	if err != nil {
		return err
	}

	handler := events.HandleUserRegistered(repository.NewWalletPostgres(pool), logger)

	logger.Info("worker de wallet esperando avisos")
	events.NewConsumer(client, queueURL, handler, logger).Run(ctx)
	return nil
}

// newSQSClient crea el cliente de SQS. Con SQS_ENDPOINT (LocalStack) usa credenciales
// de prueba fijas: así nunca se envían las credenciales reales de AWS de la máquina.
func newSQSClient(ctx context.Context) (*sqs.Client, error) {
	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "us-east-1"
	}
	endpoint := os.Getenv("SQS_ENDPOINT")

	opts := []func(*config.LoadOptions) error{config.WithRegion(region)}
	if endpoint != "" {
		opts = append(opts, config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider("test", "test", ""),
		))
	}
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("cargar configuración de AWS: %w", err)
	}

	return sqs.NewFromConfig(cfg, func(o *sqs.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
	}), nil
}
