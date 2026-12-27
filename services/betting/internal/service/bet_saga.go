package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

const saveTimeout = 5 * time.Second

type SagaBets interface {
	CreateAwaiting(ctx context.Context, userID string, stakeCents int64, picks []domain.BetPick, key string) (domain.Bet, bool, error)
	MarkPaid(ctx context.Context, betID string) error
	MarkRejected(ctx context.Context, betID string) error
	ListBets(ctx context.Context, userID string, filter domain.BetListFilter, after *domain.TxCursor, limit int) ([]domain.BetTicket, bool, error)
}

type StakeCharger interface {
	ChargeStake(ctx context.Context, userID, betID string, amountCents int64) error
}

type BetSaga struct {
	bets   SagaBets
	wallet StakeCharger
	logger *slog.Logger
}

func NewBetSaga(bets SagaBets, wallet StakeCharger, logger *slog.Logger) *BetSaga {
	return &BetSaga{bets: bets, wallet: wallet, logger: logger}
}

func (s *BetSaga) PlaceBet(ctx context.Context, userID string, stakeCents int64, picks []domain.BetPick, key string) (domain.Bet, bool, error) {
	bet, created, err := s.bets.CreateAwaiting(ctx, userID, stakeCents, picks, key)

	if err != nil {
		return domain.Bet{}, false, err
	}
	if !created {
		return bet, false, nil
	}

	ctx = context.WithoutCancel(ctx)
	logger := s.logger.With("bet_id", bet.ID)

	chargeErr := s.wallet.ChargeStake(ctx, userID, bet.ID, stakeCents)

	saveCtx, cancel := context.WithTimeout(ctx, saveTimeout)
	defer cancel()

	switch {
	case chargeErr == nil:
		if err := s.bets.MarkPaid(saveCtx, bet.ID); err != nil {
			logger.Error("apuesta cobrada sin anotar, se resolverá después", "error", err)
			return bet, true, nil
		}
		bet.Status = domain.BetPending
		return bet, true, nil
	case errors.Is(chargeErr, domain.ErrInsufficientFunds), errors.Is(chargeErr, domain.ErrWalletNotFound):
		if err := s.bets.MarkRejected(saveCtx, bet.ID); err != nil {
			logger.Error("apuesta sin saldo sin anotar, se resolverá después", "error", err)
		}
		return domain.Bet{}, false, chargeErr
	default:
		logger.Warn("cobro sin confirmar, se resolverá después", "error", chargeErr)
		return bet, true, nil
	}
}

func (s *BetSaga) ListBets(ctx context.Context, userID string, filter domain.BetListFilter, after *domain.TxCursor, limit int) ([]domain.BetTicket, bool, error) {
	return s.bets.ListBets(ctx, userID, filter, after, limit)
}
