package service

import (
	"context"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

// WalletRepository es lo que el servicio necesita para mover dinero.
// Hoy lo implementan Postgres (repository.WalletPostgres) y gRPC (walletgrpc.Client).
type WalletRepository interface {
	Deposit(ctx context.Context, userID, walletID string, amountCents int64, key string) (domain.WalletTransaction, bool, error)
	Withdraw(ctx context.Context, userID, walletID string, amountCents int64, key string) (domain.WalletTransaction, bool, error)
	FindByUser(ctx context.Context, userID string) (domain.Wallet, error)
	// ListTransactions recibe un cursor opaco ("" = primera página) y devuelve
	// el cursor de la página siguiente ("" si no hay más).
	ListTransactions(ctx context.Context, userID, cursor string, limit int) ([]domain.WalletTransaction, string, error)
}

// WalletService coordina las operaciones de billetera.
type WalletService struct {
	repo WalletRepository
}

// NewWalletService crea el servicio con su repositorio.
func NewWalletService(repo WalletRepository) *WalletService {
	return &WalletService{repo: repo}
}

// Deposit acredita dinero en la billetera. created indica si el movimiento es
// nuevo (true) o un reintento de uno ya procesado (false).
func (s *WalletService) Deposit(ctx context.Context, userID, walletID string, amountCents int64, key string) (domain.WalletTransaction, bool, error) {
	return s.repo.Deposit(ctx, userID, walletID, amountCents, key)
}

// MyWallet devuelve la billetera del usuario autenticado.
func (s *WalletService) MyWallet(ctx context.Context, userID string) (domain.Wallet, error) {
	return s.repo.FindByUser(ctx, userID)
}

// Withdraw descuenta de la billetera. created indica si el movimiento es
// nuevo (true) o un reintento de uno ya procesado (false).
func (s *WalletService) Withdraw(ctx context.Context, userID, walletID string, amountCents int64, key string) (domain.WalletTransaction, bool, error) {
	return s.repo.Withdraw(ctx, userID, walletID, amountCents, key)
}

// MyTransactions devuelve una página del historial del usuario autenticado.
func (s *WalletService) MyTransactions(ctx context.Context, userID, cursor string, limit int) ([]domain.WalletTransaction, string, error) {
	return s.repo.ListTransactions(ctx, userID, cursor, limit)
}
