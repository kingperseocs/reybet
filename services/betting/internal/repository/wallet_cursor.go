package repository

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

// txCursor es lo que va DENTRO del cursor de movimientos
// Solo este paquete conoce su forma: hacia afuera es un string opaco
type txCursor struct {
	CreatedAt time.Time `json:"t"`
	ID        string    `json:"id"`
}

// encodeTxCursor arma el cursor que apunta al movimiento indicado
// (el último de la página actual).
func encodeTxCursor(t domain.WalletTransaction) (string, error) {
	b, err := json.Marshal(txCursor{CreatedAt: t.CreatedAt, ID: t.ID})
	if err != nil {
		return "", fmt.Errorf("codificar cursor: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// decodeTxCursor abre el cursor recibido del cliente.
// Cualquier problema se reporta como domain.ErrInvalidCursor
func decodeTxCursor(s string) (txCursor, error) {
	b, err := base64.RawStdEncoding.DecodeString(s)
	if err != nil {
		return txCursor{}, fmt.Errorf("%w: no es base64: %v", domain.ErrInvalidCursor, err)
	}
	var c txCursor
	if err := json.Unmarshal(b, &c); err != nil {
		return txCursor{}, fmt.Errorf("%w: no es JSON: %v", domain.ErrInvalidCursor, err)
	}
	if c.ID == "" || c.CreatedAt.IsZero() {
		return txCursor{}, fmt.Errorf("%w: faltan campos", domain.ErrInvalidCursor)
	}
	return c, nil
}
