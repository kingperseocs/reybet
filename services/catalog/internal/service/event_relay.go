package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/kingperseocs/reybet/services/catalog/internal/domain"
)

const (
	relayBatchSize  = 10
	relayIdle       = time.Second     // espera cuando no hay avisos pendientes
	relayRetryDelay = 5 * time.Second // espera cuando algo falló
)

// UnpublishedEvents es lo que el relay necesita del almacenamiento.
type UnpublishedEvents interface {
	ListUnpublished(ctx context.Context, limit int) ([]domain.Event, error)
	MarkPublished(ctx context.Context, eventID string) error
}

// EventPublisher avisa a los demás servicios que hay un partido nuevo.
type EventPublisher interface {
	PublishCreated(ctx context.Context, event domain.Event) error
}

// EventRelay envía los avisos pendientes. Si la cola está caída, no se pierden: quedan en MongoDB.
type EventRelay struct {
	events    UnpublishedEvents
	publisher EventPublisher
	logger    *slog.Logger
}

func NewEventRelay(events UnpublishedEvents, publisher EventPublisher, logger *slog.Logger) *EventRelay {
	return &EventRelay{events: events, publisher: publisher, logger: logger}
}

// RelayBatch envía un grupo de avisos y devuelve cuántos salieron.
// Primero envía y después marca: si se apaga en el medio, el aviso se repite, pero nunca se pierde.
func (r *EventRelay) RelayBatch(ctx context.Context) (int, error) {
	events, err := r.events.ListUnpublished(ctx, relayBatchSize)
	if err != nil {
		return 0, err
	}
	for sent, event := range events {
		if err := r.publisher.PublishCreated(ctx, event); err != nil {
			return sent, fmt.Errorf("avisar partido %s: %w", event.ID, err)
		}
		if err := r.events.MarkPublished(ctx, event.ID); err != nil {
			return sent, err
		}
	}
	return len(events), nil
}

// Run envía avisos hasta que se cancela ctx.
func (r *EventRelay) Run(ctx context.Context) {
	for ctx.Err() == nil {
		wait := relayIdle
		sent, err := r.RelayBatch(ctx)
		if sent > 0 {
			r.logger.Info("avisos de partidos enviados", "count", sent)
			wait = 0 // puede haber más: sigue sin esperar
		}
		if err != nil && ctx.Err() == nil {
			r.logger.Error("no se pudieron enviar los avisos, se reintentará", "error", err)
			wait = relayRetryDelay
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
		}
	}
	r.logger.Info("relay de avisos detenido")
}
