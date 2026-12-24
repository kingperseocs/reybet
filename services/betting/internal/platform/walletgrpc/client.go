package walletgrpc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

// defaultTimeout es cuánto esperamos a wallet en cada llamada.
// Sin timeout, si wallet se cuelga, betting se cuelga con él.
const defaultTimeout = 3 * time.Second

// maxPageSize es el máximo de movimientos por página que acepta wallet.
const maxPageSize = 100

// ErrWalletUnavailable indica que no se pudo hablar con el servicio wallet.
var ErrWalletUnavailable = errors.New("el servicio de billeteras no está disponible")

// Client implementa service.WalletRepository llamando al servicio wallet por gRPC.
type Client struct {
	api     walletv1.WalletServiceClient
	timeout time.Duration
}

// New crea el cliente a partir de una conexión gRPC ya abierta.
func New(conn grpc.ClientConnInterface) *Client {
	return &Client{api: walletv1.NewWalletServiceClient(conn), timeout: defaultTimeout}
}

// FindByUser devuelve la billetera del usuario.
func (c *Client) FindByUser(ctx context.Context, userID string) (domain.Wallet, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.api.GetWallet(ctx, &walletv1.GetWalletRequest{UserId: userID})
	if err != nil {
		return domain.Wallet{}, fromStatus("consultar billetera", err)
	}
	return toDomainWallet(resp.GetWallet()), nil
}

// Deposit acredita dinero. created = false si fue un reintento con la misma clave.
func (c *Client) Deposit(ctx context.Context, userID, walletID string, amountCents int64, key string) (domain.WalletTransaction, bool, error) {
	// Las reglas de negocio de betting se siguen validando aquí, antes de llamar a wallet.
	if amountCents <= 0 {
		return domain.WalletTransaction{}, false, domain.ErrInvalidAmount
	}
	if amountCents > domain.MaxDepositCents {
		return domain.WalletTransaction{}, false, domain.ErrDepositLimit
	}
	key, err := normalizeKey(key)
	if err != nil {
		return domain.WalletTransaction{}, false, err
	}
	if err := c.checkOwner(ctx, userID, walletID); err != nil {
		return domain.WalletTransaction{}, false, err
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.api.Credit(ctx, &walletv1.CreditRequest{
		UserId:         userID,
		AmountCents:    amountCents,
		Type:           walletv1.TransactionType_TRANSACTION_TYPE_DEPOSIT,
		IdempotencyKey: "deposit:" + key,
	})
	if err != nil {
		return domain.WalletTransaction{}, false, fromStatus("depositar", err)
	}
	return toDomainTransaction(resp.GetTransaction()), !resp.GetReplayed(), nil
}

// Withdraw descuenta dinero. created = false si fue un reintento con la misma clave.
func (c *Client) Withdraw(ctx context.Context, userID, walletID string, amountCents int64, key string) (domain.WalletTransaction, bool, error) {
	if amountCents <= 0 {
		return domain.WalletTransaction{}, false, domain.ErrInvalidAmount
	}
	key, err := normalizeKey(key)
	if err != nil {
		return domain.WalletTransaction{}, false, err
	}
	if err := c.checkOwner(ctx, userID, walletID); err != nil {
		return domain.WalletTransaction{}, false, err
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.api.Debit(ctx, &walletv1.DebitRequest{
		UserId:         userID,
		AmountCents:    amountCents,
		Type:           walletv1.TransactionType_TRANSACTION_TYPE_WITHDRAWAL,
		IdempotencyKey: "withdrawal:" + key,
	})
	if err != nil {
		return domain.WalletTransaction{}, false, fromStatus("retirar", err)
	}
	return toDomainTransaction(resp.GetTransaction()), !resp.GetReplayed(), nil
}

// ListTransactions pide a wallet una página del historial.
// El cursor viaja como page_token sin abrirlo: su formato es asunto de wallet.
func (c *Client) ListTransactions(ctx context.Context, userID, cursor string, limit int) ([]domain.WalletTransaction, string, error) {
	if limit < 1 || limit > maxPageSize {
		return nil, "", fmt.Errorf("listar movimientos: limit %d fuera de rango (1-%d)", limit, maxPageSize)
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.api.ListTransactions(ctx, &walletv1.ListTransactionsRequest{
		UserId:    userID,
		PageSize:  int32(limit), // seguro: limit ya está entre 1 y 100
		PageToken: cursor,
	})
	if err != nil {
		switch {
		case status.Code(err) == codes.NotFound:
			// Sin billetera no hay movimientos: igual que la versión Postgres.
			return []domain.WalletTransaction{}, "", nil
		case status.Code(err) == codes.InvalidArgument && cursor != "":
			return nil, "", fmt.Errorf("%w: %v", domain.ErrInvalidCursor, err)
		default:
			return nil, "", fromStatus("listar movimientos", err)
		}
	}

	items := make([]domain.WalletTransaction, 0, len(resp.GetTransactions()))
	for _, t := range resp.GetTransactions() {
		items = append(items, toDomainTransaction(t))
	}
	return items, resp.GetNextPageToken(), nil
}

// checkOwner confirma que walletID (que viene de la URL) es la billetera del
// usuario del token. Si no, responde "no encontrada": nunca revela que existe
// y es de otro (IDOR). Si no se puede verificar, NO se sigue adelante.
func (c *Client) checkOwner(ctx context.Context, userID, walletID string) error {
	w, err := c.FindByUser(ctx, userID)
	if err != nil {
		return err
	}
	if w.ID != walletID {
		return domain.ErrWalletNotFound
	}
	return nil
}

// normalizeKey aplica la misma regla que domain: sin espacios a los lados, 1 a 100 caracteres.
func normalizeKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if key == "" || len(key) > domain.MaxIdempotencyKeyLength {
		return "", domain.ErrInvalidIdempotency
	}
	return key, nil
}

// fromStatus traduce un error gRPC de wallet a los errores de dominio de betting.
// Es lo inverso de lo que hace wallet: código gRPC -> error que el handler ya sabe mostrar.
func fromStatus(op string, err error) error {
	switch status.Code(err) {
	case codes.NotFound:
		return domain.ErrWalletNotFound
	case codes.FailedPrecondition:
		return domain.ErrInsufficientFunds
	case codes.AlreadyExists:
		return domain.ErrIdempotencyConflict
	case codes.Unavailable, codes.DeadlineExceeded:
		return fmt.Errorf("%s: %w: %v", op, ErrWalletUnavailable, err)
	default:
		return fmt.Errorf("%s: %w", op, err)
	}
}

var typeFromProto = map[walletv1.TransactionType]domain.TransactionType{
	walletv1.TransactionType_TRANSACTION_TYPE_DEPOSIT:    domain.TxDeposit,
	walletv1.TransactionType_TRANSACTION_TYPE_WITHDRAWAL: domain.TxWithdrawal,
	walletv1.TransactionType_TRANSACTION_TYPE_BET_STAKE:  domain.TxBetStake,
	walletv1.TransactionType_TRANSACTION_TYPE_BET_WIN:    domain.TxBetWin,
	walletv1.TransactionType_TRANSACTION_TYPE_BET_REFUND: domain.TxBetRefund,
}

func toDomainWallet(w *walletv1.Wallet) domain.Wallet {
	return domain.Wallet{
		ID:           w.GetId(),
		UserID:       w.GetUserId(),
		Type:         "real",
		Currency:     w.GetCurrency(),
		BalanceCents: w.GetBalanceCents(),
		UpdatedAt:    w.GetUpdatedAt().AsTime(),
	}
}

func toDomainTransaction(t *walletv1.Transaction) domain.WalletTransaction {
	return domain.WalletTransaction{
		ID:                t.GetId(),
		WalletID:          t.GetWalletId(),
		Type:              typeFromProto[t.GetType()],
		AmountCents:       t.GetAmountCents(),
		BalanceAfterCents: t.GetBalanceAfterCents(),
		ReferenceID:       t.GetReferenceId(),
		CreatedAt:         t.GetCreatedAt().AsTime(),
	}
}
