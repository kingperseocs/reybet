package grpcserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	walletv1 "github.com/kingperseocs/reybet/proto/gen/go/reybet/wallet/v1"
	"github.com/kingperseocs/reybet/services/wallet/internal/domain"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// CreateWallet crea la billetera del usuario. Llamarla dos veces no crea dos billeteras
func (s *Server) CreateWallet(ctx context.Context, req *walletv1.CreateWalletRequest) (*walletv1.CreateWalletResponse, error) {
	if err := domain.ValidateUserID(req.GetUserId()); err != nil {
		return nil, s.toStatus(err)
	}

	w, created, err := s.store.CreateForUser(ctx, req.GetUserId())
	if err != nil {
		return nil, s.toStatus(err)
	}
	if created {
		s.logger.Info("billetera creada", "user_id", w.UserID, "wallet_id", w.ID)
	}
	return &walletv1.CreateWalletResponse{Wallet: toProtoWallet(w), Created: created}, nil
}

// ListTransactions devuelve una página de movimientos del usuario
func (s *Server) ListTransactions(ctx context.Context, req *walletv1.ListTransactionsRequest) (*walletv1.ListTransactionsResponse, error) {
	if err := domain.ValidateUserID(req.GetUserId()); err != nil {
		return nil, s.toStatus(err)
	}

	size := int(req.GetPageSize())
	switch {
	case size < 0:
		return nil, status.Error(codes.InvalidArgument, "page_size no puede ser negativo")
	case size == 0:
		size = defaultPageSize
	case size > maxPageSize:
		size = maxPageSize
	}

	var after *domain.TransactionCursor

	if token := req.GetPageToken(); token != "" {
		c, err := decodePageToken(token)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "page_token inválido")
		}
		after = &c
	}
	txs, hasMore, err := s.store.ListTransactions(ctx, req.GetUserId(), size, after)
	if err != nil {
		return nil, s.toStatus(err)
	}

	resp := &walletv1.ListTransactionsResponse{
		Transactions: make([]*walletv1.Transaction, 0, len(txs)),
	}
	for _, t := range txs {
		resp.Transactions = append(resp.Transactions, toProtoTransaction(t))
	}
	if hasMore && len(txs) > 0 {
		last := txs[len(txs)-1]
		token, err := encodePageToken(domain.TransactionCursor{CreatedAt: last.CreatedAt, ID: last.ID})
		if err != nil {
			return nil, s.toStatus(err)
		}
		resp.NextPageToken = token
	}
	return resp, nil
}

// pageToken es lo que va dentro del token. Para el cliente es un texto opaco:
// no debe interpretarlo ni armarlo, solo devolverlo tal, cual
type pageToken struct {
	CreatedAt time.Time `json:"t"`
	ID        string    `json:"id"`
}

func encodePageToken(c domain.TransactionCursor) (string, error) {
	raw, err := json.Marshal(pageToken{CreatedAt: c.CreatedAt, ID: c.ID})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func decodePageToken(token string) (domain.TransactionCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return domain.TransactionCursor{}, err
	}
	var p pageToken
	if err := json.Unmarshal(raw, &p); err != nil {
		return domain.TransactionCursor{}, err
	}
	if p.ID == "" || p.CreatedAt.IsZero() {
		return domain.TransactionCursor{}, errors.New("token incompleto")
	}
	return domain.TransactionCursor{CreatedAt: p.CreatedAt, ID: p.ID}, nil
}
