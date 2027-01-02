package repository

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/kingperseocs/reybet/services/catalog/internal/domain"
)

// ListUnpublished devuelve hasta limit partidos con el aviso pendiente, del más antiguo al más nuevo.
// El filtro null también encuentra los partidos que se guardaron antes de que existiera este campo.
func (r *EventMongo) ListUnpublished(ctx context.Context, limit int) ([]domain.Event, error) {
	opts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: 1}}).
		SetLimit(int64(limit))

	cursor, err := r.events.Find(ctx, bson.D{{Key: "published_at", Value: nil}}, opts)
	if err != nil {
		return nil, fmt.Errorf("buscar avisos pendientes: %w", err)
	}

	var docs []eventDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, fmt.Errorf("leer avisos pendientes: %w", err)
	}

	events := make([]domain.Event, 0, len(docs))
	for _, doc := range docs {
		events = append(events, toDomain(doc))
	}
	return events, nil
}

// MarkPublished anota que el aviso del partido ya se envió.
func (r *EventMongo) MarkPublished(ctx context.Context, eventID string) error {
	_, err := r.events.UpdateByID(ctx, eventID, bson.D{
		{Key: "$set", Value: bson.D{{Key: "published_at", Value: time.Now().UTC()}}},
	})
	if err != nil {
		return fmt.Errorf("marcar aviso del partido %s como enviado: %w", eventID, err)
	}
	return nil
}
