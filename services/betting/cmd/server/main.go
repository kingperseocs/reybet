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
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/kingperseocs/reybet/services/betting/api"
	"github.com/kingperseocs/reybet/services/betting/internal/handler"
	"github.com/kingperseocs/reybet/services/betting/internal/platform/password"
	"github.com/kingperseocs/reybet/services/betting/internal/platform/postgres"
	"github.com/kingperseocs/reybet/services/betting/internal/platform/queue"
	"github.com/kingperseocs/reybet/services/betting/internal/platform/token"
	"github.com/kingperseocs/reybet/services/betting/internal/platform/walletgrpc"
	"github.com/kingperseocs/reybet/services/betting/internal/repository"
	"github.com/kingperseocs/reybet/services/betting/internal/service"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(logger); err != nil {
		logger.Error("la aplicación terminó con error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("leer .env: %w", err)
	}

	// Configuración desde variables de entorno.
	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "development"
	}

	port := os.Getenv("HTTP_PORT")
	if port == "" {
		port = "8080"
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL es obligatoria")
	}

	jwtKeyPath := os.Getenv("JWT_PRIVATE_KEY_PATH")
	if jwtKeyPath == "" {
		return errors.New("JWT_PRIVATE_KEY_PATH es obligatoria (genera la clave con: go run ./cmd/keygen)")
	}
	jwtKeyID := os.Getenv("JWT_KEY_ID")
	if jwtKeyID == "" {
		return errors.New("JWT_KEY_ID es obligatoria")
	}
	adminKey := os.Getenv("ADMIN_API_KEY")
	if adminKey != "" && len(adminKey) < 32 {
		return errors.New("ADMIN_API_KEY debe tener al menos 32 caracteres")
	}

	queueURL := os.Getenv("SETTLEMENT_QUEUE_URL")
	if adminKey != "" && queueURL == "" {
		return errors.New("SETTLEMENT_QUEUE_URL es obligatoria si ADMIN_API_KEY está definida")
	}
	awsRegion := os.Getenv("AWS_REGION")
	if awsRegion == "" {
		awsRegion = "us-east-1"
	}

	// Opcional: si está definida, las billeteras se atienden en el servicio wallet (gRPC).
	walletAddr := os.Getenv("WALLET_SERVICE_ADDR")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	logger.Info("conectado a PostgreSQL")

	hasher := password.NewBcryptHasher(12)

	privateKey, err := token.LoadPrivateKey(jwtKeyPath)
	if err != nil {
		return err
	}
	tokens, err := token.NewJWTManager(privateKey, jwtKeyID, 15*time.Minute)
	if err != nil {
		return fmt.Errorf("crear gestor de tokens: %w", err)
	}

	dummyHash, err := hasher.Hash("contraseña-que-nadie-usa-para-igualar-tiempos")
	if err != nil {
		return fmt.Errorf("generar hash falso: %w", err)
	}

	requireAuth := handler.RequireAuth(tokens, logger)

	userRepo := repository.NewUserPostgres(pool)
	userService := service.NewUserService(userRepo, hasher)
	userHandler := handler.NewUserHandler(userService, logger)

	authService := service.NewAuthService(userRepo, hasher, tokens, dummyHash)
	authHandler := handler.NewAuthHanlder(authService, logger)

	// Interruptor Strangler: Postgres local (por defecto) o servicio wallet por gRPC.
	betRepo := repository.NewBetPostgres(pool)
	var walletRepo service.WalletRepository = repository.NewWalletPostgres(pool)
	var bets service.BetRepository = betRepo
	if walletAddr != "" {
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
		walletRepo = walletClient
		bets = service.NewBetSaga(betRepo, walletClient, logger)
		logger.Info("billeteras vía servicio wallet (gRPC)", "addr", walletAddr)
	} else {
		logger.Info("billeteras vía PostgreSQL local")
	}
	walletService := service.NewWalletService(walletRepo)
	walletHandler := handler.NewWalletHandler(walletService, logger)

	betService := service.NewBetService(bets)
	betHandler := handler.NewBetHandler(betService, logger)

	eventRepo := repository.NewEventPostgres(pool)
	eventService := service.NewEventService(eventRepo)
	eventHandler := handler.NewEventHandler(eventService, logger)

	settlementRepo := repository.NewSettlementPostgres(pool)
	sqsClient, err := queue.NewSQSClient(ctx, queue.Config{Region: awsRegion, Endpoint: os.Getenv("SQS_ENDPOINT")})
	if err != nil {
		return fmt.Errorf("crear cliente SQS: %w", err)
	}
	settlementPublisher := queue.NewPublisher(sqsClient, queueURL)
	settlementService := service.NewSettlementService(settlementRepo, settlementPublisher, logger)
	settlementHandler := handler.NewSettlementHandler(settlementService, logger)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handler.HealthCheck)
	mux.HandleFunc("GET /.well-known/jwks.json", handler.JWKS(tokens, logger))
	mux.HandleFunc("GET /openapi.yaml", handler.OpenAPISpec(api.OpenAPISpec, logger))
	mux.HandleFunc("GET /docs", handler.SwaggerUI(logger))

	mux.HandleFunc("POST /users", userHandler.Register)
	mux.HandleFunc("POST /auth/login", authHandler.Login)

	mux.Handle("GET /wallets/me", requireAuth(http.HandlerFunc(walletHandler.Me)))
	mux.Handle("POST /wallets/{id}/deposits", requireAuth(http.HandlerFunc(walletHandler.Deposit)))
	mux.Handle("POST /wallets/{id}/withdrawals", requireAuth(http.HandlerFunc(walletHandler.Withdraw)))
	mux.Handle("GET /wallets/me/transactions", requireAuth(http.HandlerFunc(walletHandler.MyTransactions)))

	mux.HandleFunc("GET /events", eventHandler.List)
	mux.Handle("POST /bets", requireAuth(http.HandlerFunc(betHandler.PlaceBet)))
	mux.Handle("GET /bets/me", requireAuth(http.HandlerFunc(betHandler.MyBets)))

	if adminKey == "" {
		logger.Warn("ADMIN_API_KEY vacía: la ruta de resultados está desactivada")
	} else {
		requireAdmin := handler.RequireAdminKey(adminKey, logger)
		mux.Handle("POST /events/{id}/result", requireAdmin(http.HandlerFunc(settlementHandler.RecordResult)))
	}

	srv := &http.Server{
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return fmt.Errorf("escuchar en el puerto %s: %w", port, err)
	}

	logger.Info("servidor HTTP escuchando", "addr", listener.Addr().String(), "env", env)

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- srv.Serve(listener)
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("servidor HTTP: %w", err)
	case <-ctx.Done():
		logger.Info("señal recibida, apagando")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("apagar servidor: %w", err)
	}

	logger.Info("servidor detenido correctamente")
	return nil
}
