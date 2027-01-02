package service

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/kingperseocs/reybet/services/catalog/internal/domain"
)

var errQueueDown = errors.New("la cola está caída")

// fakeOutbox imita a MongoDB: guarda los ids de los partidos con el aviso pendiente.
type fakeOutbox struct {
	pending []string
	markErr error
}

func (f *fakeOutbox) ListUnpublished(_ context.Context, limit int) ([]domain.Event, error) {
	var events []domain.Event
	for _, id := range f.pending[:min(limit, len(f.pending))] {
		events = append(events, domain.Event{ID: id})
	}
	return events, nil
}

func (f *fakeOutbox) MarkPublished(_ context.Context, eventID string) error {
	if f.markErr != nil {
		return f.markErr
	}
	f.pending = slices.DeleteFunc(f.pending, func(id string) bool { return id == eventID })
	return nil
}

// fakePublisher imita a la cola. Falla al llegar al partido failOn.
type fakePublisher struct {
	sent   []string
	failOn string
	onSend func()
}

func (f *fakePublisher) PublishCreated(_ context.Context, event domain.Event) error {
	if event.ID == f.failOn {
		return errQueueDown
	}
	f.sent = append(f.sent, event.ID)
	if f.onSend != nil {
		f.onSend()
	}
	return nil
}

func newRelay(outbox *fakeOutbox, publisher *fakePublisher) *EventRelay {
	return NewEventRelay(outbox, publisher, slog.New(slog.DiscardHandler))
}

func TestRelayBatch(t *testing.T) {
	outbox := &fakeOutbox{pending: []string{"a", "b"}}
	publisher := &fakePublisher{}

	sent, err := newRelay(outbox, publisher).RelayBatch(context.Background())
	if err != nil || sent != 2 {
		t.Fatalf("RelayBatch = %d, %v; se esperaba 2 sin error", sent, err)
	}
	if !slices.Equal(publisher.sent, []string{"a", "b"}) || len(outbox.pending) != 0 {
		t.Errorf("enviados = %v, pendientes = %v", publisher.sent, outbox.pending)
	}
}

// Si la cola se cae a la mitad, lo que no salió sigue pendiente y se envía cuando vuelve.
func TestRelayBatch_ColaCaida(t *testing.T) {
	outbox := &fakeOutbox{pending: []string{"a", "b", "c"}}
	publisher := &fakePublisher{failOn: "b"}
	relay := newRelay(outbox, publisher)

	sent, err := relay.RelayBatch(context.Background())
	if sent != 1 || !errors.Is(err, errQueueDown) {
		t.Fatalf("RelayBatch = %d, %v; se esperaba 1 y cola caída", sent, err)
	}
	if !slices.Equal(outbox.pending, []string{"b", "c"}) {
		t.Fatalf("pendientes = %v, se esperaba [b c]", outbox.pending)
	}

	publisher.failOn = "" // la cola vuelve
	if _, err := relay.RelayBatch(context.Background()); err != nil {
		t.Fatalf("segundo intento: %v", err)
	}
	if !slices.Equal(publisher.sent, []string{"a", "b", "c"}) {
		t.Errorf("enviados = %v, se esperaba cada uno una vez", publisher.sent)
	}
}

// Se envió, pero no se pudo marcar: el aviso se repite. Por eso quien lo recibe debe ser idempotente.
func TestRelayBatch_RepiteAntesQuePerder(t *testing.T) {
	outbox := &fakeOutbox{pending: []string{"a"}, markErr: errors.New("se cayó Mongo")}
	publisher := &fakePublisher{}
	relay := newRelay(outbox, publisher)

	if _, err := relay.RelayBatch(context.Background()); err == nil {
		t.Fatal("se esperaba el error de Mongo")
	}
	outbox.markErr = nil
	if _, err := relay.RelayBatch(context.Background()); err != nil {
		t.Fatalf("segundo intento: %v", err)
	}
	if !slices.Equal(publisher.sent, []string{"a", "a"}) {
		t.Errorf("enviados = %v, se esperaba el aviso repetido", publisher.sent)
	}
}

func TestRun_SeDetieneAlCancelar(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	publisher := &fakePublisher{onSend: cancel}

	done := make(chan struct{})
	go func() {
		newRelay(&fakeOutbox{pending: []string{"a"}}, publisher).Run(ctx)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run no se detuvo al cancelar el contexto")
	}
	if !slices.Equal(publisher.sent, []string{"a"}) {
		t.Errorf("enviados = %v, se esperaba [a]", publisher.sent)
	}
}
