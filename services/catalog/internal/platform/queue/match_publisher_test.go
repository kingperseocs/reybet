package queue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/kingperseocs/reybet/services/catalog/internal/domain"
)

// fakeSQS guarda el último mensaje que se envió.
type fakeSQS struct {
	queueURL string
	body     string
	err      error
}

func (f *fakeSQS) SendMessage(_ context.Context, in *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	f.queueURL, f.body = aws.ToString(in.QueueUrl), aws.ToString(in.MessageBody)
	return &sqs.SendMessageOutput{}, f.err
}

// Este JSON es el contrato con betting: si cambia un nombre, betting deja de entender los avisos.
const wantBody = `{"event_id":"ev-1","type":"match.created","data":{"id":"ev-1","home_team":"Tigres","away_team":"Cóndores",` +
	`"starts_at":"2027-01-03T15:00:00Z","markets":[{"id":"mk-1","type":"total_goals_2_5","selections":[` +
	`{"id":"s-1","code":"over","odds_milli":1850},{"id":"s-2","code":"under","odds_milli":1950}]}]}}`

var match = domain.Event{
	ID: "ev-1", HomeTeam: "Tigres", AwayTeam: "Cóndores",
	StartsAt: time.Date(2027, 1, 3, 15, 0, 0, 0, time.UTC),
	Markets: []domain.Market{{
		ID: "mk-1", Type: domain.TotalGoals, Status: domain.MarketOpen,
		Selections: []domain.Selection{
			{ID: "s-1", Code: "over", OddsMilli: 1_850},
			{ID: "s-2", Code: "under", OddsMilli: 1_950},
		},
	}},
}

func TestPublishCreated(t *testing.T) {
	client := &fakeSQS{}
	if err := NewMatchPublisher(client, "mi-cola").PublishCreated(context.Background(), match); err != nil {
		t.Fatalf("PublishCreated: %v", err)
	}
	if client.queueURL != "mi-cola" {
		t.Errorf("cola = %q, se esperaba mi-cola", client.queueURL)
	}
	if client.body != wantBody {
		t.Errorf("mensaje =\n%s\nse esperaba\n%s", client.body, wantBody)
	}
}

func TestPublishCreated_ColaCaida(t *testing.T) {
	errDown := errors.New("sin conexión")
	err := NewMatchPublisher(&fakeSQS{err: errDown}, "mi-cola").PublishCreated(context.Background(), match)
	if !errors.Is(err, errDown) {
		t.Errorf("error = %v, se esperaba %v", err, errDown)
	}
}
