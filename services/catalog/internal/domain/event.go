package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	minOddsMilli int64 = 1_001   // una cuota de 1.000 no paga ganancia
	maxOddsMilli int64 = 100_000 // 100.000
)

var (
	ErrInvalidTeams    = errors.New("el partido necesita dos equipos distintos")
	ErrInvalidStart    = errors.New("el partido debe empezar en el futuro")
	ErrInvalidMarkets  = errors.New("mercados inválidos")
	ErrInvalidOdds     = errors.New("cuota inválida")
	ErrOddsAgainstUs   = errors.New("las cuotas harían perder a la casa pase lo que pase")
	ErrMarketDuplicate = errors.New("mercado repetido")
)

type EventStatus string

const EventScheduled EventStatus = "scheduled"

type MarketStatus string

const MarketOpen MarketStatus = "open"

type MarketType string

const (
	MatchResult MarketType = "match_result"
	TotalGoals  MarketType = "total_goals_2_5"
)

var selectionCodes = map[MarketType][]string{
	MatchResult: {"home", "draw", "away"},
	TotalGoals:  {"over", "under"},
}

type Event struct {
	ID       string
	HomeTeam string
	AwayTeam string
	StartsAt time.Time
	Status   EventStatus
	Markets  []Market
}

type Market struct {
	ID         string
	Type       MarketType
	Status     MarketStatus
	Selections []Selection
}

type Selection struct {
	ID        string
	Code      string
	OddsMilli int64
}

type NewMarket struct {
	Type MarketType
	Odds map[string]int64
}

func NewEvent(homeTeam, awayTeam string, startsAt, now time.Time, markets []NewMarket) (Event, error) {
	homeTeam, awayTeam = strings.TrimSpace(homeTeam), strings.TrimSpace(awayTeam)
	if homeTeam == "" || awayTeam == "" || strings.EqualFold(homeTeam, awayTeam) {
		return Event{}, ErrInvalidTeams
	}
	if !startsAt.After(now) {
		return Event{}, ErrInvalidStart
	}
	if len(markets) == 0 {
		return Event{}, fmt.Errorf("%w: hace falta al menos uno", ErrInvalidMarkets)
	}

	event := Event{
		ID:       uuid.NewString(),
		HomeTeam: homeTeam,
		AwayTeam: awayTeam,
		StartsAt: startsAt.UTC(),
		Status:   EventScheduled,
	}
	for _, m := range markets {
		if slices.ContainsFunc(event.Markets, func(added Market) bool { return added.Type == m.Type }) {
			return Event{}, fmt.Errorf("%w: %s", ErrMarketDuplicate, m.Type)
		}
		market, err := newMarket(m)
		if err != nil {
			return Event{}, err
		}
		event.Markets = append(event.Markets, market)
	}
	return event, nil
}

func newMarket(m NewMarket) (Market, error) {
	codes, ok := selectionCodes[m.Type]
	if !ok {
		return Market{}, fmt.Errorf("%w: no existe %q", ErrInvalidMarkets, m.Type)
	}
	if len(m.Odds) != len(codes) {
		return Market{}, fmt.Errorf("%w: %s necesita las cuotas %v", ErrInvalidMarkets, m.Type, codes)
	}
	market := Market{ID: uuid.NewString(), Type: m.Type, Status: MarketOpen}
	for _, code := range codes {
		odds, ok := m.Odds[code]
		if !ok {
			return Market{}, fmt.Errorf("%w: a %s le falta %q", ErrInvalidMarkets, m.Type, code)
		}
		if odds < minOddsMilli || odds > maxOddsMilli {
			return Market{}, fmt.Errorf("%w: %s %s = %d", ErrInvalidOdds, m.Type, code, odds)
		}
		market.Selections = append(market.Selections, Selection{ID: uuid.NewString(), Code: code, OddsMilli: odds})
	}
	if !coversHouse(market.Selections) {
		return Market{}, fmt.Errorf("%w: %s", ErrOddsAgainstUs, m.Type)
	}
	return market, nil
}

func coversHouse(selections []Selection) bool {
	product := int64(1)
	for _, s := range selections {
		product *= s.OddsMilli
	}
	var sum int64
	for _, s := range selections {
		sum += product / s.OddsMilli
	}
	return sum*1_000 >= product
}
