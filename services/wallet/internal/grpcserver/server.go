package grpcserver

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"github.com/kingperseocs/reybet/services/wallet/internal/domain"
)

// WalletStore es lo que el servidor necesita del almacenamiento
// La define el consumidor (este paquete), no el repositorio
type WalletStore interface {
	GetByUser(ctx context.Context, userID string) (domain.Wallet, error)
	Apply(ctx context.Context, dir domain.Direction, m domain.Movement) (domain.Transaction, bool, error)
	CreateForUser(ctx context.Context, userID string) (domain.Wallet, bool, error)
	ListTransactions(ctx context.Context, userID string, limit int, after *domain.TransactionCursor) ([]domain.Transaction, bool, error)
}

// Server atiende las llamadas gRPC de WalletService

// Embebe unimplementedWalletServiceServer para seguir compilando si mañana
// se agrega un rpc nuevo al .proto (ese rpc respondería Unimplemented)
type Server struct {
	walletv1.UnimplementedWalletServiceServer
	store  WalletStore
	logger *slog.Logger
}

// New crea el servidor
func New(store WalletStore, logger *slog.Logger) *Server {
	return &Server{store: store, logger: logger}
}

// GetWallet devuelve la billetera del usuario con su saldo
func (s *Server) GetWallet(ctx context.Context, req *walletv1.GetWalletRequest) (*walletv1.GetWalletResponse, error) {
	if err := domain.ValidateUserID(req.GetUserId()); err != nil {
		return nil, s.toStatus(err)
	}
	w, err := s.store.GetByUser(ctx, req.GetUserId())
	if err != nil {
		return nil, s.toStatus(err)
	}
	return &walletv1.GetWalletResponse{Wallet: toProtoWallet(w)}, nil
}

// Debit saca dinero de la billetera.
func (s *Server) Debit(ctx context.Context, req *walletv1.DebitRequest) (*walletv1.DebitResponse, error) {
	m := domain.Movement{
		UserID:         req.GetUserId(),
		AmountCents:    req.GetAmountCents(),
		Type:           fromProtoType(req.GetType()),
		ReferenceID:    req.GetReferenceId(),
		IdempotencyKey: req.GetIdempotencyKey(),
	}
	tx, replayed, err := s.apply(ctx, domain.Debit, m)
	if err != nil {
		return nil, err
	}
	return &walletv1.DebitResponse{Transaction: toProtoTransaction(tx), Replayed: replayed}, nil
}

// Credit agrega dinero a la billetera.
func (s *Server) Credit(ctx context.Context, req *walletv1.CreditRequest) (*walletv1.CreditResponse, error) {
	m := domain.Movement{
		UserID:         req.GetUserId(),
		AmountCents:    req.GetAmountCents(),
		Type:           fromProtoType(req.GetType()),
		ReferenceID:    req.GetReferenceId(),
		IdempotencyKey: req.GetIdempotencyKey(),
	}
	tx, replayed, err := s.apply(ctx, domain.Credit, m)
	if err != nil {
		return nil, err
	}
	return &walletv1.CreditResponse{Transaction: toProtoTransaction(tx), Replayed: replayed}, nil
}

// apply valida el movimiento y lo guarda; los errores ya salen como estados gRPC.
func (s *Server) apply(ctx context.Context, dir domain.Direction, m domain.Movement) (domain.Transaction, bool, error) {
	if err := m.Validate(dir); err != nil {
		return domain.Transaction{}, false, s.toStatus(err)
	}
	tx, replayed, err := s.store.Apply(ctx, dir, m)
	if err != nil {
		return domain.Transaction{}, false, s.toStatus(err)
	}
	if replayed {
		s.logger.Info("movimiento repetido (idempotencia)", "idempotency_key", m.IdempotencyKey, "transaction_id", tx.ID)
	}
	return tx, replayed, nil
}

// toStatus traduce un error del dominio a un código de estado gRPC.
// Es el equivalente de los writeError(..., 404, ...) del handler HTTP de betting.
func (s *Server) toStatus(err error) error {
	switch {
	case errors.Is(err, domain.ErrWalletNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrInsufficientFunds):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, domain.ErrIdempotencyKeyConflict):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, domain.ErrInvalidUserID),
		errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrInvalidType),
		errors.Is(err, domain.ErrInvalidReferenceID),
		errors.Is(err, domain.ErrInvalidIdempotencyKey):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "el cliente canceló la llamada")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "se acabó el tiempo de la llamada")
	default:
		// El detalle (por ejemplo, un error de SQL) va al log, nunca al cliente.
		s.logger.Error("error interno en wallet", "error", err)
		return status.Error(codes.Internal, "error interno")
	}
}

// --- Conversión entre Protobuf y dominio ---

var protoToDomainType = map[walletv1.TransactionType]domain.TransactionType{
	walletv1.TransactionType_TRANSACTION_TYPE_DEPOSIT:    domain.TxDeposit,
	walletv1.TransactionType_TRANSACTION_TYPE_WITHDRAWAL: domain.TxWithdrawal,
	walletv1.TransactionType_TRANSACTION_TYPE_BET_STAKE:  domain.TxBetStake,
	walletv1.TransactionType_TRANSACTION_TYPE_BET_WIN:    domain.TxBetWin,
	walletv1.TransactionType_TRANSACTION_TYPE_BET_REFUND: domain.TxBetRefund,
}

// fromProtoType devuelve "" para UNSPECIFIED o valores desconocidos:
// Movement.Validate lo rechaza con ErrInvalidType.
func fromProtoType(t walletv1.TransactionType) domain.TransactionType {
	return protoToDomainType[t]
}

func toProtoType(t domain.TransactionType) walletv1.TransactionType {
	for p, d := range protoToDomainType {
		if d == t {
			return p
		}
	}
	return walletv1.TransactionType_TRANSACTION_TYPE_UNSPECIFIED
}

func toProtoWallet(w domain.Wallet) *walletv1.Wallet {
	return &walletv1.Wallet{
		Id:           w.ID,
		UserId:       w.UserID,
		Currency:     w.Currency,
		BalanceCents: w.BalanceCents,
		UpdatedAt:    timestamppb.New(w.UpdatedAt),
	}
}

func toProtoTransaction(t domain.Transaction) *walletv1.Transaction {
	return &walletv1.Transaction{
		Id:                t.ID,
		WalletId:          t.WalletID,
		Type:              toProtoType(t.Type),
		AmountCents:       t.AmountCents,
		BalanceAfterCents: t.BalanceAfterCents,
		ReferenceId:       t.ReferenceID,
		CreatedAt:         timestamppb.New(t.CreatedAt),
	}
}
