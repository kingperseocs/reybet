import { SendMessageCommand, SQSClient } from '@aws-sdk/client-sqs';
import { EventPublisher, OutboxEvent } from './event-publisher';

export interface SqsConfig {
  queueUrl: string;
  region: string;
  endpoint?: string;
}

export class SqsEventPublisher implements EventPublisher {
  private readonly client: SQSClient;

  constructor(private readonly config: SqsConfig) {
    this.client = new SQSClient({
      region: config.region,
      requestHandler: { connectionTimeout: 2_000, requestTimeout: 5_000 },
      ...(config.endpoint && {
        endpoint: config.endpoint,
        credentials: { accessKeyId: 'test', secretAccessKey: 'test' },
      }),
    });
  }

  async publish(event: OutboxEvent): Promise<void> {
    await this.client.send(
      new SendMessageCommand({
        QueueUrl: this.config.queueUrl,
        MessageBody: JSON.stringify({
          event_id: event.id,
          type: event.type,
          occurred_at: event.createdAt.toISOString(),
          data: event.payload,
        }),
      }),
    );
  }
}