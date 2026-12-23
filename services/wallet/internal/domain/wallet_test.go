package domain

import (
	"errors"
	"strings"
	"testing"
)

const (
	testUserID = "11111111-1111-1111-1111-111111111111"
	testBetID  = "22222222-2222-2222-2222-222222222222"
)

func validMovement() Movement {
	return Movement{
		UserID:         testUserID,
		AmountCents:    2000,
		Type:           TxBetStake,
		ReferenceID:    testBetID,
		IdempotencyKey: "bet_stake:" + testBetID,
	}
}

func TestMovement_Validate(t *testing.T) {
	tests := []struct {
		name   string
		dir    Direction
		change func(*Movement)
		want   error
	}{
		{"débito válido (monto de una apuesta)", Debit, func(*Movement) {}, nil},
		{"crédito válido (premio)", Credit, func(m *Movement) { m.Type = TxBetWin }, nil},
		{"crédito válido (devolución)", Credit, func(m *Movement) { m.Type = TxBetRefund }, nil},
		{"sin reference_id también vale", Credit, func(m *Movement) { m.Type = TxDeposit; m.ReferenceID = "" }, nil},
		{"user_id que no es UUID", Debit, func(m *Movement) { m.UserID = "abc" }, ErrInvalidUserID},
		{"monto cero", Debit, func(m *Movement) { m.AmountCents = 0 }, ErrInvalidAmount},
		{"monto negativo", Credit, func(m *Movement) { m.Type = TxBetWin; m.AmountCents = -1 }, ErrInvalidAmount},
		{"tipo sin especificar", Debit, func(m *Movement) { m.Type = "" }, ErrInvalidType},
		{"pagar un premio con Debit", Debit, func(m *Movement) { m.Type = TxBetWin }, ErrInvalidType},
		{"cobrar una apuesta con Credit", Credit, func(*Movement) {}, ErrInvalidType},
		{"reference_id que no es UUID", Debit, func(m *Movement) { m.ReferenceID = "apuesta-1" }, ErrInvalidReferenceID},
		{"sin idempotency_key", Debit, func(m *Movement) { m.IdempotencyKey = "" }, ErrInvalidIdempotencyKey},
		{"idempotency_key muy larga", Debit, func(m *Movement) { m.IdempotencyKey = strings.Repeat("x", 129) }, ErrInvalidIdempotencyKey},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := validMovement()
			tt.change(&m)
			if err := m.Validate(tt.dir); !errors.Is(err, tt.want) {
				t.Errorf("Validate() = %v, se esperaba %v", err, tt.want)
			}
		})
	}
}

func TestMovement_SignedAmount(t *testing.T) {
	m := validMovement()
	if got := m.SignedAmount(Debit); got != -2000 {
		t.Errorf("Debit = %d, se esperaba -2000", got)
	}
	if got := m.SignedAmount(Credit); got != 2000 {
		t.Errorf("Credit = %d, se esperaba 2000", got)
	}
}

func TestMovement_SameAs(t *testing.T) {
	m := validMovement()
	saved := Transaction{Type: TxBetStake, AmountCents: -2000, ReferenceID: testBetID}

	tests := []struct {
		name string
		tx   Transaction
		want bool
	}{
		{"mismo movimiento (reintento)", saved, true},
		{"otro monto", Transaction{Type: TxBetStake, AmountCents: -3000, ReferenceID: testBetID}, false},
		{"otro tipo", Transaction{Type: TxWithdrawal, AmountCents: -2000, ReferenceID: testBetID}, false},
		{"otra referencia", Transaction{Type: TxBetStake, AmountCents: -2000, ReferenceID: testUserID}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := m.SameAs(Debit, tt.tx); got != tt.want {
				t.Errorf("SameAs() = %v, se esperaba %v", got, tt.want)
			}
		})
	}
}

func TestValidateUserID(t *testing.T) {
	if err := ValidateUserID(testUserID); err != nil {
		t.Errorf("UUID válido rechazado: %v", err)
	}
	if err := ValidateUserID("no-es-uuid"); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("err = %v, se esperaba ErrInvalidUserID", err)
	}
}
