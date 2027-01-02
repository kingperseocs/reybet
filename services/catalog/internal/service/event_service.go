package service

import (
	"context"
	"time"

	"github.com/kingperseocs/reybet/services/catalog/internal/domain"
)

type EventRepository interface {
	Create(ctx context.Context, event domain.Event) error
	ListUpcoming(ctx context.Context, now time.Time, limit int) ([]domain.Event, error)
}

type EventService struct {
	repo EventRepository
}

func NewEventService(repo EventRepository) *EventService {
	return &EventService{repo: repo}
}

func (s *EventService) Create(ctx context.Context, homeTeam, awayTeam string, startsAt time.Time, markets []domain.NewMarket) (domain.Event, error) {
	event, err := domain.NewEvent(homeTeam, awayTeam, startsAt, time.Now(), markets)
	if err != nil {
		return domain.Event{}, err
	}
	if err := s.repo.Create(ctx, event); err != nil {
		return domain.Event{}, err
	}
	return event, nil
}

func (s *EventService) ListUpcoming(ctx context.Context, limit int) ([]domain.Event, error) {
	return s.repo.ListUpcoming(ctx, time.Now(), limit)
}
