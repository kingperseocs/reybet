package domain

import (
	"errors"
	"regexp"
	"time"
)

// Errores del dominio. El sevridor gRPC los traduce a código de estado
var (
	ErrWalletNotFound         = errors.New("el usuario no tiene billetera")
	ErrInsufficientFunds      = errors.New("saldo insuficiente")
	ErrInvalidUserID          = errors.New("user_id debe ser un UUID")
	ErrInvalidAmount          = errors.New("el monto debe ser mayor que cero")
	ErrInvalidType            = errors.New("tipo de movimiento no válido para esta operación")
	ErrInvalidReferenceID     = errors.New("reference_id debe ser un UUID o estar vacío")
	ErrInvalidIdempotencyKey  = errors.New("idempotency_key es obligatoria y tiene como máximo 128 caracteres")
	ErrIdempotencyKeyConflict = errors.New("la idempotency_key ya se usó con otros datos")
)

const maxIdempotencyKeyLen = 128

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// TransactionType es el motivo de un movimiento. Los valores coinciden con el CHECK de la tabla
type TransactionType string

const (
	TxDeposit    TransactionType = "deposit"
	TxWithdrawal TransactionType = "withdrawal"
	TxBetStake   TransactionType = "bet_stake"
	TxBetWin     TransactionType = "bet_win"
	TxBetRefund  TransactionType = "bet_refund"
)

// Direction dice si el dinero entra o sale de la billetera
type Direction int

const (
	Credit Direction = iota // entra dinero
	Debit                   // sale dinero
)

// allowedTypes define que motivos son válidos en cada dirección
// Así nadie puede por ejemplo "pagar un premio" con un Débit
var allowedType = map[Direction]map[TransactionType]bool{
	Credit: {TxDeposit: true, TxBetWin: true, TxBetRefund: true},
	Debit:  {TxWithdrawal: true, TxBetStake: true},
}

// Wallet es la billetera de un usuario
type Wallet struct {
	ID           string
	UserID       string
	Currency     string
	BalanceCents int64
	UpdatedAt    time.Time
}

// Transaction es un movimiento del ledger. AMountCents es positivo si entra dinero y negativon si sale
type Transaction struct {
	ID                string
	WalletID          string
	Type              TransactionType
	AmountCents       int64
	BalanceAfterCents int64
	ReferenceID       string
	IdempotencyKey    string
	CreatedAt         time.Time
}

// Movement es un pedido de mover dinero. AMountCents siempre llega positivo:
// la direccion (credit o debit) depende a donde va, decide el signo con el que se guarda
type Movement struct {
	UserID         string
	AmountCents    int64
	Type           TransactionType
	ReferenceID    string
	IdempotencyKey string
}

// TransactionCursor marca dónde terminó una página de movimientos (paginación por cursor).
// Los movimientos se ordenan por (CreatedAt, ID) de forma descendente.
type TransactionCursor struct {
	CreatedAt time.Time
	ID        string
}

// Validate revisa el movimiento para la direccion indicada
func (m Movement) Validate(dir Direction) error {
	if !uuidPattern.MatchString(m.UserID) {
		return ErrInvalidUserID
	}
	if m.AmountCents <= 0 {
		return ErrInvalidAmount
	}
	if !allowedType[dir][m.Type] {
		return ErrInvalidType
	}
	if m.ReferenceID != "" && !uuidPattern.MatchString(m.ReferenceID) {
		return ErrInvalidReferenceID
	}
	if m.IdempotencyKey == "" || len(m.IdempotencyKey) > maxIdempotencyKeyLen {
		return ErrInvalidIdempotencyKey
	}
	return nil
}

// SignedAmount devuelve el monto con el signo que se guarda en el ledger
func (m Movement) SignedAmount(dir Direction) int64 {
	if dir == Debit {
		return -m.AmountCents
	}
	return m.AmountCents
}

// SameAs: si una transaccion ya guardada corresponde exactamente a este movimiento.
// Se usa cuando llega una idempotency_key repetida:
// - mismo datos -> es un reintento: se devuelve la transaccion original
// - datos distintos -> la clave está reutilizando mal: ErrIdempotencyKeyConflict.
func (m Movement) SameAs(dir Direction, tx Transaction) bool {
	return tx.Type == m.Type &&
		tx.AmountCents == m.SignedAmount(dir) &&
		tx.ReferenceID == m.ReferenceID
}

// ValidateUserID revisa un user_id suelto (por ejemplo, en GetWallet).
func ValidateUserID(userID string) error {
	if !uuidPattern.MatchString(userID) {
		return ErrInvalidUserID
	}
	return nil
}
