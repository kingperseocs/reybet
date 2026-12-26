package events

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

const (
	batchSize      = 10
	waitSeconds    = 20
	processTimeout = 25 * time.Second
	retryDelay     = 2 * time.Second
)

type SQSClient interface {
	ReceiveMessage(ctx context.Context, in *sqs.ReceiveMessageInput, opts ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error)
	DeleteMessage(ctx context.Context, in *sqs.DeleteMessageInput, opts ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error)
}

type Handler func(ctx context.Context, body string) error

type Consumer struct {
	client   SQSClient
	queueURL string
	handler  Handler
	logger   *slog.Logger
}

func NewConsumer(client SQSClient, queueURL string, handler Handler, logger *slog.Logger) *Consumer {
	return &Consumer{client: client, queueURL: queueURL, handler: handler, logger: logger}
}

func (c *Consumer) Run(ctx context.Context) {
	for ctx.Err() == nil {
		out, err := c.client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
			QueueUrl:            aws.String(c.queueURL),
			MaxNumberOfMessages: batchSize,
			WaitTimeSeconds:     waitSeconds,
		})
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			c.logger.Error("no se pudieron recibir mensaje, se reintentará", "error", err)
			select {
			case <-time.After(retryDelay):
			case <-ctx.Done():
			}
			continue
		}

		var wg sync.WaitGroup
		for _, msg := range out.Messages {
			wg.Go(func() { c.process(ctx, msg) })
		}
		wg.Wait()
	}
	c.logger.Info("consumidor detenido")
}

// process maneja un mensaje y lo borra SOLO si salió bien. Si falla, SQS lo vuelve
// a entregar; tras 5 intentos lo mueve a la DLQ, donde se puede revisar.
func (c *Consumer) process(ctx context.Context, msg types.Message) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), processTimeout)
	defer cancel()

	logger := c.logger.With("message_id", aws.ToString(msg.MessageId))

	if err := c.handler(ctx, aws.ToString(msg.Body)); err != nil {
		logger.Error("no se pudo procesar el mensaje, SQS lo reintentará", "error", err)
		return
	}

	if _, err := c.client.DeleteMessage(ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(c.queueURL),
		ReceiptHandle: msg.ReceiptHandle,
	}); err != nil {
		logger.Error("no se pudo borrar el mensaje", "error", err)
	}

}
