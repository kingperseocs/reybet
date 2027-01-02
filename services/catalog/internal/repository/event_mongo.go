package repository

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/kingperseocs/reybet/services/catalog/internal/domain"
)

type eventDoc struct {
	ID          string      `bson:"_id"`
	HomeTeam    string      `bson:"home_team"`
	AwayTeam    string      `bson:"away_team"`
	StartsAt    time.Time   `bson:"starts_at"`
	Status      string      `bson:"status"`
	Markets     []marketDoc `bson:"markets"`
	CreatedAt   time.Time   `bson:"created_at"`
	PublishedAt *time.Time  `bson:"published_at"`
}
type marketDoc struct {
	ID         string         `bson:"id"`
	Type       string         `bson:"type"`
	Status     string         `bson:"status"`
	Selections []selectionDoc `bson:"selections"`
}

type selectionDoc struct {
	ID        string `bson:"id"`
	Code      string `bson:"code"`
	OddsMilli int64  `bson:"odds_milli"`
}

// guarda los partidos en una collection de eventios
type EventMongo struct {
	events *mongo.Collection
}

func NewEventMongo(db *mongo.Database) *EventMongo {
	return &EventMongo{events: db.Collection("events")}
}

func (r *EventMongo) EnsureIndexes(ctx context.Context) error {
	_, err := r.events.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "status", Value: 1}, {Key: "starts_at", Value: 1}, {Key: "_id", Value: 1}},
			Options: options.Index().SetName("events_upcoming_idx"),
		},
		{
			Keys:    bson.D{{Key: "published_at", Value: 1}, {Key: "created_at", Value: 1}},
			Options: options.Index().SetName("events_unpublished_idx"),
		},
	})
	if err != nil {
		return fmt.Errorf("crear índices de partidos: %w", err)
	}
	return nil
}

// esta funcion guarda el partido en un operacion
func (r *EventMongo) Create(ctx context.Context, event domain.Event) error {
	doc := toDoc(event)
	doc.CreatedAt = time.Now().UTC()

	if _, err := r.events.InsertOne(ctx, doc); err != nil {
		return fmt.Errorf("guardar partido: %w", err)
	}
	return nil
}

func (r *EventMongo) ListUpcoming(ctx context.Context, now time.Time, limit int) ([]domain.Event, error) {
	filter := bson.D{
		{Key: "status", Value: string(domain.EventScheduled)},
		{Key: "starts_at", Value: bson.D{{Key: "$gt", Value: now}}},
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "starts_at", Value: 1}, {Key: "_id", Value: 1}}).
		SetLimit(int64(limit))

	cursor, err := r.events.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("listar partidos: %w", err)
	}

	var docs []eventDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, fmt.Errorf("leer partidos: %w", err)
	}

	events := make([]domain.Event, 0, len(docs))
	for _, doc := range docs {
		events = append(events, toDomain(doc))
	}
	return events, nil
}

func toDoc(event domain.Event) eventDoc {
	doc := eventDoc{
		ID:       event.ID,
		HomeTeam: event.HomeTeam,
		AwayTeam: event.AwayTeam,
		StartsAt: event.StartsAt,
		Status:   string(event.Status),
	}
	for _, m := range event.Markets {
		market := marketDoc{ID: m.ID, Type: string(m.Type), Status: string(m.Status)}
		for _, s := range m.Selections {
			market.Selections = append(market.Selections, selectionDoc(s))
		}
		doc.Markets = append(doc.Markets, market)
	}
	return doc
}

func toDomain(doc eventDoc) domain.Event {
	event := domain.Event{
		ID:       doc.ID,
		HomeTeam: doc.HomeTeam,
		AwayTeam: doc.AwayTeam,
		StartsAt: doc.StartsAt,
		Status:   domain.EventStatus(doc.Status),
	}
	for _, m := range doc.Markets {
		market := domain.Market{ID: m.ID, Type: domain.MarketType(m.Type), Status: domain.MarketStatus(m.Status)}
		for _, s := range m.Selections {
			market.Selections = append(market.Selections, domain.Selection(s))
		}
		event.Markets = append(event.Markets, market)
	}
	return event
}
