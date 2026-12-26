package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

// ON CONFLICT DO NOTHING: si dos requests iguales llegan a la vez, solo uno inserta.
// wallet_id queda en NULL: la billetera vive en otro servicio.
const insertAwaitingBetSQL = `
INSERT INTO bets (user_id, stake_cents, total_odds_milli, potential_return_cents, status, idempotency_key)
VALUES ($1, $2, $3, $4, 'awaiting_payment', $5)
ON CONFLICT ON CONSTRAINT bets_idempotency_unique DO NOTHING
RETURNING id, placed_at`

// El WHERE con el estado evita pisar una apuesta que otro proceso ya resolvió.
const markBetPaidSQL = `
UPDATE bets SET status = 'pending'
WHERE id = $1 AND status = 'awaiting_payment'`

const markBetRejectedSQL = `
UPDATE bets SET status = 'rejected', settled_at = now(), payout_cents = 0
WHERE id = $1 AND status = 'awaiting_payment'`

// CreateAwaiting guarda una apuesta SIN cobrarla (estado awaiting_payment).
// Si la clave ya se usó con los mismos datos, devuelve la original con created = false.
func (r *BetPostgres) CreateAwaiting(
	ctx context.Context,
	userID string,
	stakeCents int64,
	picks []domain.BetPick,
	key string,
) (bet domain.Bet, created bool, err error) {
	key = strings.TrimSpace(key)

	err = pgx.BeginFunc(ctx, r.pool, func(dbTx pgx.Tx) error {
		// 1. ¿Es un reintento?
		existing, found, err := findBetKey(ctx, dbTx, userID, key)
		if err != nil {
			return err
		}
		if found {
			bet, err = sameBet(existing, stakeCents, picks)
			return err
		}

		// 2. Las mismas reglas de siempre: selecciones abiertas, cuota vigente, montos.
		selections, err := loadSelections(ctx, dbTx, picks)
		if err != nil {
			return err
		}
		newBet, err := domain.NewBet(userID, "", stakeCents, selections, key)
		if err != nil {
			return err
		}
		newBet.Status = domain.BetAwaitingPayment

		// 3. Guardar.
		err = dbTx.QueryRow(ctx, insertAwaitingBetSQL,
			newBet.UserID, newBet.StakeCents, newBet.TotalOddsMilli, newBet.PotentialReturnCents, newBet.IdempotencyKey,
		).Scan(&newBet.ID, &newBet.PlacedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			// Otro request con la misma clave insertó primero: esta es un reintento.
			existing, found, err := findBetKey(ctx, dbTx, userID, key)
			if err != nil {
				return err
			}
			if !found {
				return errors.New("la apuesta con esa clave desapareció")
			}
			bet, err = sameBet(existing, stakeCents, picks)
			return err
		}
		if err != nil {
			return fmt.Errorf("insertar apuesta: %w", err)
		}
		for _, s := range newBet.Selections {
			if _, err := dbTx.Exec(ctx, insertBetSelectionSQL, newBet.ID, s.SelectionID, s.OddsMilli); err != nil {
				return fmt.Errorf("insertar selección de la apuesta: %w", err)
			}
		}

		bet = newBet
		created = true
		return nil
	})
	if err != nil {
		return domain.Bet{}, false, err
	}
	return bet, created, nil
}

// MarkPaid activa la apuesta: wallet confirmó el cobro.
func (r *BetPostgres) MarkPaid(ctx context.Context, betID string) error {
	return r.resolvePayment(ctx, markBetPaidSQL, betID)
}

// MarkRejected cierra la apuesta: wallet no pudo cobrarla.
func (r *BetPostgres) MarkRejected(ctx context.Context, betID string) error {
	return r.resolvePayment(ctx, markBetRejectedSQL, betID)
}

func (r *BetPostgres) resolvePayment(ctx context.Context, sql, betID string) error {
	tag, err := r.pool.Exec(ctx, sql, betID)
	if err != nil {
		return fmt.Errorf("actualizar el pago de la apuesta: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("apuesta %s: %w", betID, domain.ErrBetNotAwaitingPayment)
	}
	return nil
}

// sameBet confirma que un reintento trae los mismos datos que la apuesta guardada.
func sameBet(existing domain.Bet, stakeCents int64, picks []domain.BetPick) (domain.Bet, error) {
	if existing.StakeCents != stakeCents || !samePicks(existing.Selections, picks) {
		return domain.Bet{}, domain.ErrIdempotencyConflict
	}
	return existing, nil
}
