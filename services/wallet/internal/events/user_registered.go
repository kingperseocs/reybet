package events

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/kingperseocs/reybet/services/wallet/internal/domain"
)

const typeUserRegistered = "user.registered"

type WalletCreator interface {
	CreateForUser(ctx context.Context, userID string) (wallet domain.Wallet, created bool, err error)
}

type userRegistered struct {
	EventID string `json:"event_id"`
	Type    string `json:"type"`
	Data    struct {
		UserID string `json:"user_id"`
	} `json:"data"`
}

// HandleUserRegistered crea la billetera de cada usuario que se registra.
// Es idempotente: si el aviso llega dos veces, la segunda no cambia nada.
func HandleUserRegistered(wallets WalletCreator, logger *slog.Logger) Handler {
	return func(ctx context.Context, body string) error {
		var event userRegistered
		if err := json.Unmarshal([]byte(body), &event); err != nil {
			return fmt.Errorf("el mensaje no es JSON válido: %w", err)
		}
		if event.Type != typeUserRegistered {
			return fmt.Errorf("tipo de aviso desconocido: %q", event.Type)
		}
		if err := domain.ValidateUserID(event.Data.UserID); err != nil {
			return fmt.Errorf("aviso %s: %w", event.EventID, err)
		}

		wallet, created, err := wallets.CreateForUser(ctx, event.Data.UserID)
		if err != nil {
			return fmt.Errorf("aviso %s: %w", event.EventID, err)
		}

		if created {
			logger.Info("billetera creada", "user_id", wallet.UserID, "wallet_id", wallet.ID)
		} else {
			logger.Info("la billetera ya existía, no se hizo nada", "user_id", wallet.UserID)
		}
		return nil
	}
}
