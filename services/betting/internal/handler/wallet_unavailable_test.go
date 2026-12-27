package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kingperseocs/reybet/services/betting/internal/domain"
)

// Wallet caído es 503 (se puede reintentar); cualquier otra falla sigue siendo 500.
func TestWalletHandler_Fallas(t *testing.T) {
	failures := []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{fmt.Errorf("consultar: %w", domain.ErrWalletUnavailable), http.StatusServiceUnavailable, "wallet_unavailable"},
		{errors.New("algo se rompió"), http.StatusInternalServerError, "internal_error"},
	}
	endpoints := map[string]func(*WalletHandler) http.HandlerFunc{
		"saldo":     func(h *WalletHandler) http.HandlerFunc { return h.Me },
		"depósito":  func(h *WalletHandler) http.HandlerFunc { return h.Deposit },
		"retiro":    func(h *WalletHandler) http.HandlerFunc { return h.Withdraw },
		"historial": func(h *WalletHandler) http.HandlerFunc { return h.MyTransactions },
	}

	for name, endpoint := range endpoints {
		for _, f := range failures {
			t.Run(name+"/"+f.wantCode, func(t *testing.T) {
				h := NewWalletHandler(&fakeWalletService{err: f.err}, slog.New(slog.NewTextHandler(io.Discard, nil)))
				req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"amount_cents":3000}`))
				req = req.WithContext(context.WithValue(req.Context(), userIDKey{}, "ana-id"))
				rec := httptest.NewRecorder()
				endpoint(h)(rec, req)

				if rec.Code != f.wantStatus || !strings.Contains(rec.Body.String(), f.wantCode) {
					t.Errorf("respuesta = %d %s; se esperaba %d y %s", rec.Code, rec.Body, f.wantStatus, f.wantCode)
				}
			})
		}
	}
}
