package service

import (
	"context"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

// SettlementStore calcula y anota cómo termina una apuesta. No mueve dinero.
type SettlementStore interface {
	PlanSettlement(ctx context.Context, betID string) (domain.SettlementPlan, error)
	SaveSettlement(ctx context.Context, betID string, s domain.Settlement) error
}

// BetPayer paga una apuesta en el servicio wallet. Es idempotente por apuesta:
// llamarlo dos veces con el mismo betID paga una sola vez.
type BetPayer interface {
	PayBet(ctx context.Context, userID, betID string, s domain.Settlement) error
}

// BetSettler liquida apuestas cuyo dinero vive en otro servicio.
type BetSettler struct {
	store SettlementStore
	payer BetPayer
}

// NewBetSettler crea el liquidador con sus dependencias.
func NewBetSettler(store SettlementStore, payer BetPayer) *BetSettler {
	return &BetSettler{store: store, payer: payer}
}

// SettleBet cierra una apuesta: calcula, paga y anota, en ese orden.
// Si falla después de pagar, el reintento repite el pago con la misma clave y wallet
// no paga dos veces. Al revés (anotar y luego pagar) el usuario podría no cobrar nunca.
func (s *BetSettler) SettleBet(ctx context.Context, betID string) (domain.Settlement, error) {
	plan, err := s.store.PlanSettlement(ctx, betID)
	if err != nil {
		return domain.Settlement{}, err
	}
	if !plan.Ready {
		return plan.Settlement, nil // ya estaba cerrada, o falta algún partido
	}

	if plan.Settlement.PayoutCents > 0 { // una perdida no paga nada
		if err := s.payer.PayBet(ctx, plan.UserID, betID, plan.Settlement); err != nil {
			return domain.Settlement{}, err
		}
	}
	if err := s.store.SaveSettlement(ctx, betID, plan.Settlement); err != nil {
		return domain.Settlement{}, err
	}
	return plan.Settlement, nil
}
