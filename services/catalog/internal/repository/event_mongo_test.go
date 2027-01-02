//go:build integration

package repository_test

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/kingperseocs/reybet/services/catalog/internal/domain"
	"github.com/kingperseocs/reybet/services/catalog/internal/platform/mongodb"
	"github.com/kingperseocs/reybet/services/catalog/internal/repository"
)

// El nombre está fijo a propósito: así los tests nunca pueden borrar la base de verdad.
const testDatabase = "catalog_test"

var now = time.Date(2027, 1, 1, 15, 0, 0, 0, time.UTC)

func newTestRepo(t *testing.T) *repository.EventMongo {
	t.Helper()

	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		t.Skip("MONGO_URI no está definida; ejecuta con: task catalog:test:integration")
	}

	ctx := context.Background()
	client, err := mongodb.Connect(ctx, uri)
	if err != nil {
		t.Fatalf("conectar: %v", err)
	}
	t.Cleanup(func() {
		if err := client.Disconnect(context.Background()); err != nil {
			t.Errorf("desconectar: %v", err)
		}
	})

	db := client.Database(testDatabase)
	if err := db.Drop(ctx); err != nil {
		t.Fatalf("limpiar base de tests: %v", err)
	}
	repo := repository.NewEventMongo(db)
	if err := repo.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes: %v", err)
	}
	return repo
}

func newEvent(t *testing.T, home, away string, startsAt time.Time) domain.Event {
	t.Helper()

	// El "ahora" es un día antes del partido, para poder crear también partidos que ya empezaron.
	event, err := domain.NewEvent(home, away, startsAt, startsAt.Add(-24*time.Hour), []domain.NewMarket{
		{Type: domain.MatchResult, Odds: map[string]int64{"home": 2_100, "draw": 3_200, "away": 3_500}},
		{Type: domain.TotalGoals, Odds: map[string]int64{"over": 1_850, "under": 1_950}},
	})
	if err != nil {
		t.Fatalf("NewEvent: %v", err)
	}
	return event
}

func TestEventMongo_ListUpcoming(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()

	later := newEvent(t, "Pumas", "Halcones", now.Add(3*time.Hour))
	soon := newEvent(t, "Tigres", "Cóndores", now.Add(time.Hour))
	started := newEvent(t, "Lobos", "Osos", now.Add(-time.Minute))
	cancelled := newEvent(t, "Toros", "Zorros", now.Add(2*time.Hour))
	cancelled.Status = "cancelled"

	for _, event := range []domain.Event{later, soon, started, cancelled} {
		if err := repo.Create(ctx, event); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	// Solo los que se pueden apostar, el más próximo primero, y con todo lo que guardamos.
	got, err := repo.ListUpcoming(ctx, now, 10)
	if err != nil {
		t.Fatalf("ListUpcoming: %v", err)
	}
	if want := []domain.Event{soon, later}; !reflect.DeepEqual(got, want) {
		t.Errorf("partidos =\n%+v\nse esperaba\n%+v", got, want)
	}

	got, err = repo.ListUpcoming(ctx, now, 1)
	if err != nil {
		t.Fatalf("ListUpcoming con límite: %v", err)
	}
	if len(got) != 1 || got[0].ID != soon.ID {
		t.Errorf("con límite 1 = %+v, se esperaba solo el más próximo", got)
	}
}

func TestEventMongo_Create_IDRepetido(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	event := newEvent(t, "Tigres", "Cóndores", now.Add(time.Hour))

	if err := repo.Create(ctx, event); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.Create(ctx, event); !mongo.IsDuplicateKeyError(err) {
		t.Errorf("error = %v, se esperaba clave duplicada", err)
	}
}
