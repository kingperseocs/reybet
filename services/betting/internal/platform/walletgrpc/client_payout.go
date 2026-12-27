package walletgrpc

import (
	"context"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

// PayBet paga una apuesta que terminó: el premio si ganó, o su monto si se anuló.
// La clave sale del id de la apuesta: repetir la llamada no paga dos veces.
func (c *Client) PayBet(ctx context.Context, userID, betID string, s domain.Settlement) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	txType := walletv1.TransactionType_TRANSACTION_TYPE_BET_WIN
	if s.Status == domain.BetVoid {
		txType = walletv1.TransactionType_TRANSACTION_TYPE_BET_REFUND
	}

	_, err := c.api.Credit(ctx, &walletv1.CreditRequest{
		UserId:         userID,
		AmountCents:    s.PayoutCents,
		Type:           txType,
		ReferenceId:    betID,
		IdempotencyKey: "bet_payout:" + betID,
	})
	if err != nil {
		return fromStatus("pagar apuesta", err)
	}
	return nil
}
