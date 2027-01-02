// El servidor HTTP de catalog: une MongoDB, las reglas y los endpoints.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"github.com/kingperseocs/reybet/services/catalog/internal/handler"
	"github.com/kingperseocs/reybet/services/catalog/internal/platform/mongodb"
	"github.com/kingperseocs/reybet/services/catalog/internal/platform/queue"
	"github.com/kingperseocs/reybet/services/catalog/internal/repository"
	"github.com/kingperseocs/reybet/services/catalog/internal/service"
)

const (
	databaseName    = "catalog"
	defaultAddr     = ":8081"
	defaultRegion   = "us-east-1"
	minAdminKeyLen  = 32
	shutdownTimeout = 15 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(logger); err != nil {
		logger.Error("catalog terminó con error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) (err error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("leer .env: %w", err)
	}

	mongoURI := os.Getenv("MONGO_URI")
	if mongoURI == "" {
		return errors.New("MONGO_URI es obligatoria")
	}
	adminKey := os.Getenv("ADMIN_API_KEY")
	if len(adminKey) < minAdminKeyLen {
		return fmt.Errorf("ADMIN_API_KEY es obligatoria y debe tener al menos %d caracteres", minAdminKeyLen)
	}
	addr := os.Getenv("CATALOG_HTTP_ADDR")
	if addr == "" {
		addr = defaultAddr
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client, err := mongodb.Connect(ctx, mongoURI)
	if err != nil {
		return err
	}
	// Se ejecuta al final, cuando ya no quedan peticiones usando la conexión.
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if closeErr := client.Disconnect(closeCtx); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("cerrar mongodb: %w", closeErr))
		}
	}()
	logger.Info("conectado a MongoDB", "database", databaseName)

	eventRepo := repository.NewEventMongo(client.Database(databaseName))
	if err := eventRepo.EnsureIndexes(ctx); err != nil {
		return err
	}
	eventHandler := handler.NewEventHandler(service.NewEventService(eventRepo), logger)
	requireAdmin := handler.RequireAdminKey(adminKey, logger)

	stopRelay, err := startRelay(ctx, eventRepo, logger)
	if err != nil {
		return err
	}
	// Los defer se ejecutan al revés: primero se detiene el relay y después se cierra MongoDB.
	defer stopRelay()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handler.Health(logger))
	mux.HandleFunc("GET /events", eventHandler.List)
	mux.Handle("POST /events", requireAdmin(http.HandlerFunc(eventHandler.Create)))

	return serve(ctx, addr, mux, logger)
}

// startRelay enciende en segundo plano el envío de avisos. Devuelve una función que lo apaga y lo espera.
func startRelay(ctx context.Context, events service.UnpublishedEvents, logger *slog.Logger) (func(), error) {
	queueURL := os.Getenv("MATCH_EVENTS_QUEUE_URL")
	if queueURL == "" {
		logger.Warn("MATCH_EVENTS_QUEUE_URL vacía: los avisos de partidos quedan pendientes")
		return func() {}, nil
	}
	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = defaultRegion
	}

	client, err := queue.NewSQSClient(ctx, queue.Config{Region: region, Endpoint: os.Getenv("SQS_ENDPOINT")})
	if err != nil {
		return nil, err
	}
	relay := service.NewEventRelay(events, queue.NewMatchPublisher(client, queueURL), logger)

	relayCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { relay.Run(relayCtx) })
	logger.Info("relay de avisos iniciado")

	return func() {
		cancel()
		wg.Wait()
	}, nil
}

// serve atiende peticiones hasta que llega Ctrl+C, y deja terminar las que están en curso.
func serve(ctx context.Context, addr string, h http.Handler, logger *slog.Logger) error {
	srv := &http.Server{
		Handler:      h,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("escuchar en %s: %w", addr, err)
	}
	logger.Info("catalog escuchando", "addr", listener.Addr().String())

	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.Serve(listener) }()

	select {
	case err := <-serverErr:
		return fmt.Errorf("servidor HTTP: %w", err)
	case <-ctx.Done():
		logger.Info("señal recibida, apagando")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("apagar servidor: %w", err)
	}
	logger.Info("catalog detenido correctamente")
	return nil
}
