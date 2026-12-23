package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/kingperseocs/reybet/services/wallet/internal/domain"
)

const createWalletSQL = `
INSERT INTO wallets (user_id)
VALUES ($1)
ON CONFLICT ON CONSTRAINT wallets_user_type_unique DO NOTHING
RETURNING id, user_id, currency, balance_cents, updated_at
`

// CreateForUser crea la billetera real en soles del usuario
// Es idempotente: si ya exitía, la devuelve conc reated = false
func (r *WalletPostgres) CreateForUser(ctx context.Context, userID string) (domain.Wallet, bool, error) {
	var w domain.Wallet
	err := r.pool.QueryRow(ctx, createWalletSQL, userID).
		Scan(&w.ID, &w.UserID, &w.Currency, &w.BalanceCents, &w.UpdatedAt)
	switch {
	case err == nil:
		return w, true, nil
	case errors.Is(err, pgx.ErrNoRows):
		// ON CONFLICT DO NOTHING no devuelve filas: la billetera ya existía
		existing, err := r.GetByUser(ctx, userID)
		if err != nil {
			return domain.Wallet{}, false, err
		}
		return existing, false, nil
	default:
		return domain.Wallet{}, false, fmt.Errorf("crear billetera: %w", err)
	}
}

// Paginacion por cursor (keyset): una vez de OFSET, se piden las filas "después" de la última vista.
// Usa el índice (wallet_id, created_at DESC, id DESC), asi que es igual de rápido en la página 1 y en la 1000
const listTransactionsSQL = `
SELECT id, wallet_id, type, amount_cents, balance_after_cents,
       COALESCE(reference_id::text, ''), idempotency_key, created_at
FROM wallet_transactions
WHERE wallet_id = $1
  AND ($2::timestamptz IS NULL OR (created_at, id) < ($2, $3::uuid))
ORDER BY created_at DESC, id DESC
LIMIT $4`

// ListTransactions devuelve hasta limit movimientos del usuario, después del cursor (si hay)
// hasMore indica si existe otra página
func (r *WalletPostgres) ListTransactions(ctx context.Context, userID string, limit int, after *domain.TransactionCursor) ([]domain.Transaction, bool, error) {
	w, err := r.GetByUser(ctx, userID)
	if err != nil {
		return nil, false, err
	}

	var (
		afterTime any // nil = primer página
		afterID   any
	)
	if after != nil {
		afterTime, afterID = after.CreatedAt, after.ID
	}

	// Se pide uno de más: si llega, hay otra página
	rows, err := r.pool.Query(ctx, listTransactionsSQL, w.ID, afterTime, afterID, limit+1)
	if err != nil {
		return nil, false, fmt.Errorf("listar movimientos: %w", err)
	}
	defer rows.Close()

	txs := make([]domain.Transaction, 0, limit+1)
	for rows.Next() {
		var t domain.Transaction
		var txType string
		if err := rows.Scan(&t.ID, &t.WalletID, &txType, &t.AmountCents, &t.BalanceAfterCents,
			&t.ReferenceID, &t.IdempotencyKey, &t.CreatedAt); err != nil {
			return nil, false, fmt.Errorf("leer movimiento: %w", err)
		}
		t.Type = domain.TransactionType(txType)
		txs = append(txs, t)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("recorrer movimientos: %w", err)
	}

	hasMore := len(txs) > limit
	if hasMore {
		txs = txs[:limit]
	}
	return txs, hasMore, nil
}
