package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

const findBetToSettleSQL = `
SELECT user_id, stake_cents, status
FROM bets
WHERE id = $1`

// PlanSettlement calcula cómo termina una apuesta y cuánto hay que pagar, SIN guardar nada.
// Repetirlo da siempre el mismo resultado: la cuota y el marcador ya no cambian.
func (r *SettlementPostgres) PlanSettlement(ctx context.Context, betID string) (domain.SettlementPlan, error) {
	var plan domain.SettlementPlan

	err := pgx.BeginFunc(ctx, r.pool, func(dbTx pgx.Tx) error {
		var stakeCents int64
		var status string
		err := dbTx.QueryRow(ctx, findBetToSettleSQL, betID).Scan(&plan.UserID, &stakeCents, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("buscar apuesta %s: %w", betID, domain.ErrBetNotFound)
		}
		if err != nil {
			return fmt.Errorf("buscar apuesta: %w", err)
		}
		if status != string(domain.BetPending) {
			plan.Settlement.Status = domain.BetStatus(status)
			return nil // ya se cerró antes: nada que hacer
		}

		legs, err := loadLegs(ctx, dbTx, betID)
		if err != nil {
			return err
		}
		plan.Settlement, err = domain.SettleBet(stakeCents, legs)
		if err != nil {
			return err
		}
		plan.Ready = plan.Settlement.Status != domain.BetPending // false si falta algún partido
		return nil
	})
	if err != nil {
		return domain.SettlementPlan{}, err
	}
	return plan, nil
}

// SaveSettlement anota el resultado de la apuesta. No mueve dinero: el premio ya lo pagó wallet.
// Si otro worker la anotó primero, no cambia nada y no es un error.
func (r *SettlementPostgres) SaveSettlement(ctx context.Context, betID string, s domain.Settlement) error {
	if _, err := r.pool.Exec(ctx, settleBetsSQL, betID, string(s.Status), s.PayoutCents); err != nil {
		return fmt.Errorf("guardar liquidación: %w", err)
	}
	return nil
}
