package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/kingperseocs/reybet/services/betting/internal/domain"
	"log/slog"
	"time"
)

type UnpaidBets interface {
	ClaimUnpaid(ctx context.Context) (domain.UnpaidBet, bool, error)
	MarkPaid(ctx context.Context, betID string) error
	MarkRejected(ctx context.Context, betID string) error
}

type StakeWallet interface {
	StakeCharger
	RefundStake(ctx context.Context, userID, betID string, amountCents int64) error
}

type PaymentResolver struct {
	bets   UnpaidBets
	wallet StakeWallet
	logger *slog.Logger
}

func NewPaymentResolver(bets UnpaidBets, wallet StakeWallet, logger *slog.Logger) *PaymentResolver {
	return &PaymentResolver{bets: bets, wallet: wallet, logger: logger}
}

func (r *PaymentResolver) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if err := r.ResolveAll(ctx); err != nil && ctx.Err() == nil {
			r.logger.Warn("cobros sin resolver, se reintentará", "error", err)
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

func (r *PaymentResolver) ResolveAll(ctx context.Context) error {
	for {
		bet, found, err := r.bets.ClaimUnpaid(ctx)
		if err != nil {
			return err
		}
		if !found {
			return nil
		}
		status, err := r.resolve(ctx, bet)
		if err != nil {
			return fmt.Errorf("resolver apuestas %s: %w", bet.ID, err)
		}
		r.logger.Info("cobro resuelto", "bet_id", bet.ID, "status", status)
	}
}

func (r *PaymentResolver) resolve(ctx context.Context, bet domain.UnpaidBet) (domain.BetStatus, error) {

	err := r.wallet.ChargeStake(ctx, bet.UserID, bet.ID, bet.StakeCents)

	switch {
	case errors.Is(err, domain.ErrInsufficientFunds), errors.Is(err, domain.ErrWalletNotFound):
		return domain.BetRejected, r.bets.MarkRejected(ctx, bet.ID)
	case err != nil:
		return "", err
	case bet.MatchStarted:
		if err := r.wallet.RefundStake(ctx, bet.UserID, bet.ID, bet.StakeCents); err != nil {
			return "", err
		}
		return domain.BetRejected, r.bets.MarkRejected(ctx, bet.ID)
	default:
		return domain.BetPending, r.bets.MarkPaid(ctx, bet.ID)
	}
}
