package walletgrpc

import (
	"context"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
)

func (c *Client) ChargeStake(ctx context.Context, userID, betID string, amountCents int64) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	_, err := c.api.Debit(ctx, &walletv1.DebitRequest{
		UserId:         userID,
		AmountCents:    amountCents,
		Type:           walletv1.TransactionType_TRANSACTION_TYPE_BET_STAKE,
		ReferenceId:    betID,
		IdempotencyKey: "bet_stake:" + betID,
	})
	if err != nil {
		return fromStatus("cobrar apuesta", err)
	}
	return nil
}
