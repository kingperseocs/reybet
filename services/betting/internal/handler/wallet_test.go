package handler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

// fakeWalletService registra qué operación se llamó y devuelve el error indicado.
type fakeWalletService struct {
	called string
	err    error

	// Para el historial.
	items     []domain.WalletTransaction
	next      string
	gotLimit  int
	gotCursor string
}

func (f *fakeWalletService) Deposit(ctx context.Context, userID, walletID string, amountCents int64, key string) (domain.WalletTransaction, bool, error) {
	f.called = "deposit"
	return domain.WalletTransaction{Type: domain.TxDeposit, AmountCents: amountCents}, true, f.err
}

func (f *fakeWalletService) Withdraw(ctx context.Context, userID, walletID string, amountCents int64, key string) (domain.WalletTransaction, bool, error) {
	f.called = "withdraw"
	return domain.WalletTransaction{Type: domain.TxWithdrawal, AmountCents: -amountCents}, true, f.err
}

func (f *fakeWalletService) MyWallet(ctx context.Context, userID string) (domain.Wallet, error) {
	return domain.Wallet{}, f.err
}

func (f *fakeWalletService) MyTransactions(ctx context.Context, userID, cursor string, limit int) ([]domain.WalletTransaction, string, error) {
	f.gotLimit = limit
	f.gotCursor = cursor
	if f.err != nil {
		return nil, "", f.err
	}
	return f.items, f.next, nil
}

func TestWalletHandler_Movimientos(t *testing.T) {
	discard := slog.New(slog.NewTextHandler(io.Discard, nil))

	tests := []struct {
		name       string
		withdraw   bool
		err        error
		wantCalled string
		wantStatus int
		wantCode   string
	}{
		{"depósito llama a Deposit", false, nil, "deposit", http.StatusCreated, ""},
		{"retiro llama a Withdraw", true, nil, "withdraw", http.StatusCreated, ""},
		{"retiro sin saldo", true, domain.ErrInsufficientFunds, "withdraw", http.StatusUnprocessableEntity, "insufficient_funds"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeWalletService{err: tt.err}
			h := NewWalletHandler(svc, discard)

			req := httptest.NewRequest(http.MethodPost, "/wallets/w-1/x", strings.NewReader(`{"amount_cents":3000}`))
			req.Header.Set("Idempotency-Key", "k-1")
			req = req.WithContext(context.WithValue(req.Context(), userIDKey{}, "ana-id"))
			rec := httptest.NewRecorder()

			if tt.withdraw {
				h.Withdraw(rec, req)
			} else {
				h.Deposit(rec, req)
			}

			if svc.called != tt.wantCalled {
				t.Errorf("se llamó a %q, se esperaba %q", svc.called, tt.wantCalled)
			}
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, se esperaba %d", rec.Code, tt.wantStatus)
			}
			if tt.wantCode != "" {
				var body errorResponse
				if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
					t.Fatalf("leer respuesta: %v", err)
				}
				if body.Error.Code != tt.wantCode {
					t.Errorf("code = %q, se esperaba %q", body.Error.Code, tt.wantCode)
				}
			}
		})
	}
}

func TestWalletHandler_MyTransactions(t *testing.T) {
	discard := slog.New(slog.NewTextHandler(io.Discard, nil))
	twoItems := []domain.WalletTransaction{{ID: "tx-1"}, {ID: "tx-2"}}

	tests := []struct {
		name          string
		query         string
		next          string // lo que "devuelve" el servicio como siguiente cursor
		svcErr        error
		wantStatus    int
		wantLimit     int
		wantCursor    string // lo que debe llegarle al servicio
		wantErrorCode string
	}{
		{"primera página por defecto", "", "cursor-sig", nil, http.StatusOK, 20, "", ""},
		{"última página", "?limit=2", "", nil, http.StatusOK, 2, "", ""},
		{"limit mayor que el máximo", "?limit=500", "", nil, http.StatusOK, 100, "", ""},
		{"el cursor llega tal cual al servicio", "?cursor=abc123", "", nil, http.StatusOK, 20, "abc123", ""},
		{"limit no numérico", "?limit=abc", "", nil, http.StatusBadRequest, 0, "", "invalid_limit"},
		{"limit cero", "?limit=0", "", nil, http.StatusBadRequest, 0, "", "invalid_limit"},
		{"cursor que el servicio rechaza", "?cursor=basura", "", domain.ErrInvalidCursor, http.StatusBadRequest, 0, "", "invalid_cursor"},
		{"cursor gigante", "?cursor=" + strings.Repeat("a", maxCursorLength+1), "", nil, http.StatusBadRequest, 0, "", "invalid_cursor"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeWalletService{items: twoItems, next: tt.next, err: tt.svcErr}
			h := NewWalletHandler(svc, discard)

			req := httptest.NewRequest(http.MethodGet, "/wallets/me/transactions"+tt.query, nil)
			req = req.WithContext(context.WithValue(req.Context(), userIDKey{}, "ana-id"))
			rec := httptest.NewRecorder()

			h.MyTransactions(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, se esperaba %d", rec.Code, tt.wantStatus)
			}

			if tt.wantErrorCode != "" {
				var body errorResponse
				if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
					t.Fatalf("leer respuesta: %v", err)
				}
				if body.Error.Code != tt.wantErrorCode {
					t.Errorf("code = %q, se esperaba %q", body.Error.Code, tt.wantErrorCode)
				}
				return
			}

			if svc.gotLimit != tt.wantLimit {
				t.Errorf("limit = %d, se esperaba %d", svc.gotLimit, tt.wantLimit)
			}
			if svc.gotCursor != tt.wantCursor {
				t.Errorf("cursor que llegó al servicio = %q, se esperaba %q", svc.gotCursor, tt.wantCursor)
			}

			var page struct {
				Data       []map[string]any `json:"data"`
				NextCursor *string          `json:"next_cursor"`
			}
			if err := json.NewDecoder(rec.Body).Decode(&page); err != nil {
				t.Fatalf("leer respuesta: %v", err)
			}
			if len(page.Data) != 2 {
				t.Errorf("data tiene %d elementos, se esperaban 2", len(page.Data))
			}

			// Sin siguiente página, next_cursor debe ser null; si hay, debe ser el del servicio.
			if tt.next == "" && page.NextCursor != nil {
				t.Errorf("next_cursor = %q, se esperaba null", *page.NextCursor)
			}
			if tt.next != "" && (page.NextCursor == nil || *page.NextCursor != tt.next) {
				t.Errorf("next_cursor no es el que devolvió el servicio (%q)", tt.next)
			}
		})
	}
}
