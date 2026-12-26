package events

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"github.com/kingperseocs/reybet/services/wallet/internal/domain"
)

const (
	mariaID   = "22222222-2222-2222-2222-222222222222"
	mariaBody = `{"event_id":"e-1","type":"user.registered","data":{"user_id":"` + mariaID + `"}}`
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

// fakeWallets guarda en memoria quién tiene billetera.
type fakeWallets struct {
	mu    sync.Mutex
	users map[string]bool
	err   error
}

func (f *fakeWallets) CreateForUser(_ context.Context, userID string) (domain.Wallet, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return domain.Wallet{}, false, f.err
	}
	created := !f.users[userID]
	f.users[userID] = true
	return domain.Wallet{UserID: userID}, created, nil
}

func TestHandleUserRegistered(t *testing.T) {
	dbErr := errors.New("base caída")

	tests := []struct {
		name        string
		body        string
		storeErr    error
		wantErr     bool
		wantWallets int
	}{
		{"crea la billetera", mariaBody, nil, false, 1},
		{"no es JSON", "hola", nil, true, 0},
		{"otro tipo de aviso", `{"type":"user.deleted","data":{"user_id":"` + mariaID + `"}}`, nil, true, 0},
		{"user_id que no es UUID", `{"type":"user.registered","data":{"user_id":"123"}}`, nil, true, 0},
		{"falla la base de datos", mariaBody, dbErr, true, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wallets := &fakeWallets{users: map[string]bool{}, err: tt.storeErr}

			err := HandleUserRegistered(wallets, discard)(context.Background(), tt.body)

			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, ¿se esperaba error? %v", err, tt.wantErr)
			}
			if tt.storeErr != nil && !errors.Is(err, tt.storeErr) {
				t.Errorf("error = %v, debería envolver %v", err, tt.storeErr)
			}
			if len(wallets.users) != tt.wantWallets {
				t.Errorf("billeteras = %d, se esperaban %d", len(wallets.users), tt.wantWallets)
			}
		})
	}
}

// fakeQueue entrega un solo lote; en el siguiente pedido apaga el consumidor.
type fakeQueue struct {
	mu      sync.Mutex
	batch   []types.Message
	deleted []string
	stop    context.CancelFunc
}

func (q *fakeQueue) ReceiveMessage(ctx context.Context, _ *sqs.ReceiveMessageInput, _ ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error) {
	if q.batch == nil {
		q.stop()
		return nil, ctx.Err()
	}
	out := &sqs.ReceiveMessageOutput{Messages: q.batch}
	q.batch = nil
	return out, nil
}

func (q *fakeQueue) DeleteMessage(_ context.Context, in *sqs.DeleteMessageInput, _ ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.deleted = append(q.deleted, aws.ToString(in.ReceiptHandle))
	return &sqs.DeleteMessageOutput{}, nil
}

func message(receipt, body string) types.Message {
	return types.Message{MessageId: aws.String(receipt), ReceiptHandle: aws.String(receipt), Body: aws.String(body)}
}

// El mismo aviso llega dos veces y otro viene roto: se crea UNA billetera,
// se borran los dos buenos y el roto se queda para que SQS lo mande a la DLQ.
func TestConsumer_SoloBorraLoQueSalioBien(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	queue := &fakeQueue{stop: cancel, batch: []types.Message{
		message("bueno", mariaBody),
		message("repetido", mariaBody),
		message("roto", "hola"),
	}}
	wallets := &fakeWallets{users: map[string]bool{}}

	NewConsumer(queue, "cola", HandleUserRegistered(wallets, discard), discard).Run(ctx)

	if len(wallets.users) != 1 {
		t.Errorf("billeteras = %d, se esperaba 1", len(wallets.users))
	}
	if len(queue.deleted) != 2 {
		t.Errorf("mensajes borrados = %v, se esperaban 2", queue.deleted)
	}
	for _, receipt := range queue.deleted {
		if receipt == "roto" {
			t.Error("se borró un mensaje que no se pudo procesar")
		}
	}
}
