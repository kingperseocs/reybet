package walletgrpc

import (
	"context"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
)

func (c *Client) RefundStake(ctx context.Context, userID, betID string, amountCents int64) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	_, err := c.api.Credit(ctx, &walletv1.CreditRequest{
		UserId:         userID,
		AmountCents:    amountCents,
		Type:           walletv1.TransactionType_TRANSACTION_TYPE_BET_REFUND,
		ReferenceId:    betID,
		IdempotencyKey: "bet_refund:" + betID,
	})
	if err != nil {
		return fromStatus("devolver apuesta", err)
	}
	return nil
}
