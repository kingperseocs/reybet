package walletgrpc

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"github.com/kingperseocs/reybet/services/betting/internal/service"
)

// Si a Client le faltara cobrar o devolver, esta línea no compilaría.
var _ service.StakeWallet = (*Client)(nil)

func TestRefundStake_MandaLosDatosDeLaApuesta(t *testing.T) {
	f := &scriptFake{}
	if err := newScriptClient(t, f).RefundStake(context.Background(), "ana-id", "bet-1", 2_000); err != nil {
		t.Fatalf("RefundStake: %v", err)
	}

	got := f.gotCredit
	if got.GetUserId() != "ana-id" || got.GetAmountCents() != 2_000 || got.GetReferenceId() != "bet-1" ||
		got.GetIdempotencyKey() != "bet_refund:bet-1" ||
		got.GetType() != walletv1.TransactionType_TRANSACTION_TYPE_BET_REFUND {
		t.Errorf("request a wallet = %+v", got)
	}
}

func TestRefundStake_WalletCaido(t *testing.T) {
	f := &scriptFake{creditErr: status.Error(codes.Unavailable, "falla")}
	err := newScriptClient(t, f).RefundStake(context.Background(), "ana-id", "bet-1", 2_000)
	if !errors.Is(err, ErrWalletUnavailable) {
		t.Errorf("error = %v, se esperaba ErrWalletUnavailable", err)
	}
}
