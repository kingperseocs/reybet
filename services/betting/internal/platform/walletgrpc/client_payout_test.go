package walletgrpc

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

func TestPayBet_MandaLosDatosDelPago(t *testing.T) {
	tests := []struct {
		name       string
		settlement domain.Settlement
		wantType   walletv1.TransactionType
	}{
		{"ganada", domain.Settlement{Status: domain.BetWon, PayoutCents: 4_200},
			walletv1.TransactionType_TRANSACTION_TYPE_BET_WIN},
		{"anulada", domain.Settlement{Status: domain.BetVoid, PayoutCents: 2_000},
			walletv1.TransactionType_TRANSACTION_TYPE_BET_REFUND},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &scriptFake{}
			if err := newScriptClient(t, f).PayBet(context.Background(), "ana-id", "bet-1", tt.settlement); err != nil {
				t.Fatalf("PayBet: %v", err)
			}

			got := f.gotCredit
			if got.GetUserId() != "ana-id" || got.GetAmountCents() != tt.settlement.PayoutCents ||
				got.GetReferenceId() != "bet-1" || got.GetIdempotencyKey() != "bet_payout:bet-1" ||
				got.GetType() != tt.wantType {
				t.Errorf("request a wallet = %+v", got)
			}
		})
	}
}

func TestPayBet_WalletCaido(t *testing.T) {
	f := &scriptFake{creditErr: status.Error(codes.Unavailable, "falla")}
	won := domain.Settlement{Status: domain.BetWon, PayoutCents: 4_200}
	err := newScriptClient(t, f).PayBet(context.Background(), "ana-id", "bet-1", won)
	if !errors.Is(err, ErrWalletUnavailable) {
		t.Errorf("error = %v, se esperaba ErrWalletUnavailable", err)
	}
}
