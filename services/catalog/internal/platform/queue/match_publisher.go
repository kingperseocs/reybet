package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/kingperseocs/reybet/services/catalog/internal/domain"
)

const (
	typeMatchCreated = "match.created"
	sendTimeout      = 10 * time.Second
)

type matchCreated struct {
	EventID string    `json:"event_id"`
	Type    string    `json:"type"`
	Data    matchData `json:"data"`
}

type matchData struct {
	ID       string       `json:"id"`
	HomeTeam string       `json:"home_team"`
	AwayTeam string       `json:"away_team"`
	StartsAt time.Time    `json:"starts_at"`
	Markets  []marketData `json:"markets"`
}

type marketData struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	Selections []selectionData `json:"selections"`
}

type selectionData struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	OddsMilli int64  `json:"odds_milli"`
}

type Config struct {
	Region   string
	Endpoint string
}

type Sender interface {
	SendMessage(ctx context.Context, in *sqs.SendMessageInput, opts ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}

type MatchPublisher struct {
	client   Sender
	queueURL string
}

func NewMatchPublisher(client Sender, queueURL string) *MatchPublisher {
	return &MatchPublisher{client: client, queueURL: queueURL}
}

// crear el cliente
func NewSQSClient(ctx context.Context, cfg Config) (*sqs.Client, error) {
	opts := []func(*config.LoadOptions) error{config.WithRegion(cfg.Region)}
	if cfg.Endpoint != "" {
		opts = append(opts, config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider("test", "text", ""),
		))
	}

	awsConfig, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("cargar configuración de AWS: %w", err)
	}
	return sqs.NewFromConfig(awsConfig, func(o *sqs.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
		}
	}), nil
}

// esta función deja en la cola el aviso "se creó este partido"
func (p *MatchPublisher) PublishCreated(ctx context.Context, event domain.Event) error {
	body, err := json.Marshal(toMessage(event))
	if err != nil {
		return fmt.Errorf("armar aviso: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	_, err = p.client.SendMessage(ctx, &sqs.SendMessageInput{
		QueueUrl:    aws.String(p.queueURL),
		MessageBody: aws.String(string(body)),
	})
	if err != nil {
		return fmt.Errorf("enviar aviso a SQS: %w", err)
	}
	return nil
}

func toMessage(event domain.Event) matchCreated {
	data := matchData{
		ID:       event.ID,
		HomeTeam: event.HomeTeam,
		AwayTeam: event.AwayTeam,
		StartsAt: event.StartsAt,
		Markets:  make([]marketData, 0, len(event.Markets)),
	}
	for _, m := range event.Markets {
		market := marketData{ID: m.ID, Type: string(m.Type), Selections: make([]selectionData, 0, len(m.Selections))}
		for _, s := range m.Selections {
			market.Selections = append(market.Selections, selectionData(s))
		}
		data.Markets = append(data.Markets, market)
	}
	return matchCreated{EventID: event.ID, Type: typeMatchCreated, Data: data}
}
