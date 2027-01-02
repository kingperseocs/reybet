//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"
)

func TestEventMongo_AvisosPendientes(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()

	first := newEvent(t, "Tigres", "Cóndores", now.Add(time.Hour))
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("Create: %v", err)
	}
	time.Sleep(5 * time.Millisecond) // MongoDB guarda las fechas en milisegundos
	second := newEvent(t, "Pumas", "Halcones", now.Add(time.Hour))
	if err := repo.Create(ctx, second); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Recién creados, los dos están pendientes y el más antiguo va primero.
	pending, err := repo.ListUnpublished(ctx, 10)
	if err != nil {
		t.Fatalf("ListUnpublished: %v", err)
	}
	if len(pending) != 2 || pending[0].ID != first.ID || pending[1].ID != second.ID {
		t.Fatalf("pendientes = %+v, se esperaban los dos en orden", pending)
	}

	// Al marcar el primero, solo queda el segundo.
	if err := repo.MarkPublished(ctx, first.ID); err != nil {
		t.Fatalf("MarkPublished: %v", err)
	}
	pending, err = repo.ListUnpublished(ctx, 10)
	if err != nil {
		t.Fatalf("ListUnpublished: %v", err)
	}
	if len(pending) != 1 || pending[0].ID != second.ID {
		t.Errorf("pendientes = %+v, se esperaba solo el segundo", pending)
	}
}
