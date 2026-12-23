package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kingperseocs/reybet/services/wallet/internal/domain"
)

// WalletPostgres implementa el acceso a datos de wallet.
type WalletPostgres struct {
	pool *pgxpool.Pool
}

// NewWalletPostgres crea el repositorio.
func NewWalletPostgres(pool *pgxpool.Pool) *WalletPostgres {
	return &WalletPostgres{pool: pool}
}

// Por ahora cada usuario tiene una sola billetera: la real, en soles.
const walletOfUserSQL = `
SELECT id, user_id, currency, balance_cents, updated_at
FROM wallets
WHERE user_id = $1 AND type = 'real' AND currency = 'PEN'`

// GetByUser devuelve la billetera del usuario
func (r *WalletPostgres) GetByUser(ctx context.Context, userID string) (domain.Wallet, error) {
	var w domain.Wallet
	err := r.pool.QueryRow(ctx, walletOfUserSQL, userID).
		Scan(&w.ID, &w.UserID, &w.Currency, &w.BalanceCents, &w.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Wallet{}, domain.ErrWalletNotFound
	}
	if err != nil {
		return domain.Wallet{}, fmt.Errorf("buscar billetera: %w", err)
	}
	return w, nil
}

const (
	// FOR UPDATE bloquea la fila de la billetera hasta el fin de la transacción:
	// dos movimientos del mismo usuario se ejecutan uno detrás del otro, nunca a la vez.
	lockWalletSQL = `
SELECT id, balance_cents
FROM wallets
WHERE user_id = $1 AND type = 'real' AND currency = 'PEN'
FOR UPDATE`

	findByIdempotencyKeySQL = `
SELECT id, wallet_id, type, amount_cents, balance_after_cents,
       COALESCE(reference_id::text, ''), idempotency_key, created_at
FROM wallet_transactions
WHERE wallet_id = $1 AND idempotency_key = $2`

	updateBalanceSQL = `
UPDATE wallets SET balance_cents = $2, updated_at = now() WHERE id = $1`

	insertTransactionSQL = `
INSERT INTO wallet_transactions
    (wallet_id, type, amount_cents, balance_after_cents, reference_id, idempotency_key)
VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, $6)
RETURNING id, created_at`
)

func (r *WalletPostgres) Apply(ctx context.Context, dir domain.Direction, m domain.Movement) (domain.Transaction, bool, error) {
	var (
		tx       domain.Transaction
		replayed bool
	)

	err := pgx.BeginFunc(ctx, r.pool, func(dbTx pgx.Tx) error {
		// 1. Bloquear la billetera
		var walletID string
		var balance int64
		if err := dbTx.QueryRow(ctx, lockWalletSQL, m.UserID).Scan(&walletID, &balance); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrWalletNotFound
			}
			return fmt.Errorf("bloquear billetera: %w", err)
		}

		// 2. ¿Ya se procesó esta idempotency_key? Como la billetera está bloqueada, dos reintentos simultaneos
		// no pueden pasar por este punto a la vez
		existing, found, err := findByKey(ctx, dbTx, walletID, m.IdempotencyKey)
		if err != nil {
			return err
		}
		if found {
			if !m.SameAs(dir, existing) {
				return domain.ErrIdempotencyKeyConflict
			}
			tx, replayed = existing, true
			return nil
		}
		// 3. Calcular el saldo nuevo
		amount := m.SignedAmount(dir)
		newBalance := balance + amount
		if newBalance < 0 {
			return domain.ErrInsufficientFunds
		}

		// 4, Actualizar el saldo y escribir el ledger, en la misma transacción
		if _, err := dbTx.Exec(ctx, updateBalanceSQL, walletID, newBalance); err != nil {
			return fmt.Errorf("actualizar saldo: %w", err)
		}
		tx = domain.Transaction{
			WalletID:          walletID,
			Type:              m.Type,
			AmountCents:       amount,
			BalanceAfterCents: newBalance,
			ReferenceID:       m.ReferenceID,
			IdempotencyKey:    m.IdempotencyKey,
		}
		if err := dbTx.QueryRow(ctx, insertTransactionSQL,
			walletID, string(m.Type), amount, newBalance, m.ReferenceID, m.IdempotencyKey,
		).Scan(&tx.ID, &tx.CreatedAt); err != nil {
			return fmt.Errorf("registrar movimiento: %w", err)
		}
		return nil
	})
	if err != nil {
		return domain.Transaction{}, false, err
	}
	return tx, replayed, nil
}

func findByKey(ctx context.Context, dbTx pgx.Tx, walletID, key string) (domain.Transaction, bool, error) {
	var t domain.Transaction
	var txType string
	err := dbTx.QueryRow(ctx, findByIdempotencyKeySQL, walletID, key).Scan(
		&t.ID, &t.WalletID, &txType, &t.AmountCents, &t.BalanceAfterCents,
		&t.ReferenceID, &t.IdempotencyKey, &t.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Transaction{}, false, nil
	}
	if err != nil {
		return domain.Transaction{}, false, fmt.Errorf("buscar idempotency_key: %w", err)
	}
	t.Type = domain.TransactionType(txType)
	return t, true, nil
}
