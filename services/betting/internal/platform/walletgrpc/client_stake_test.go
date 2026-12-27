package walletgrpc

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"github.com/kingperseocs/reybet/services/betting/internal/domain"
	"github.com/kingperseocs/reybet/services/betting/internal/service"
)

var _ service.StakeCharger = (*Client)(nil)

func TestChargeStake_MandaLosDatosDeLaApuesta(t *testing.T) {
	f := &scriptFake{}
	if err := newScriptClient(t, f).ChargeStake(context.Background(), "ana-id", "bet-1", 2_000); err != nil {
		t.Fatalf("ChargeStake: %v", err)
	}

	got := f.gotDebit
	if got.GetUserId() != "ana-id" || got.GetAmountCents() != 2_000 || got.GetReferenceId() != "bet-1" ||
		got.GetIdempotencyKey() != "bet_stake:bet-1" ||
		got.GetType() != walletv1.TransactionType_TRANSACTION_TYPE_BET_STAKE {
		t.Errorf("request a wallet = %+v", got)
	}
}

func TestChargeStake_Errores(t *testing.T) {
	tests := []struct {
		name    string
		code    codes.Code
		wantErr error
	}{
		{"sin saldo", codes.FailedPrecondition, domain.ErrInsufficientFunds},
		{"sin billetera", codes.NotFound, domain.ErrWalletNotFound},
		{"wallet caído", codes.Unavailable, ErrWalletUnavailable},
		{"sin respuesta a tiempo", codes.DeadlineExceeded, ErrWalletUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &scriptFake{debitErr: status.Error(tt.code, "falla")}
			err := newScriptClient(t, f).ChargeStake(context.Background(), "ana-id", "bet-1", 2_000)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, se esperaba %v", err, tt.wantErr)
			}
		})
	}
}
