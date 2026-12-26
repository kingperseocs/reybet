import { Module } from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import { DataSource } from 'typeorm';
import { EnvironmentVariables } from '../config/env.validation';
import { OutboxRelay } from './outbox-relay';
import { OutboxWorker } from './outbox.worker';
import { SqsEventPublisher } from './sqs-event-publisher';

@Module({
  providers: [
    {
      provide: OutboxWorker,
      inject: [DataSource, ConfigService],
      useFactory: (db: DataSource, config: ConfigService<EnvironmentVariables, true>) => {
        const queueUrl = config.get('USER_EVENTS_QUEUE_URL', { infer: true });
        if (!queueUrl) {
          return new OutboxWorker(null);
        }
        const publisher = new SqsEventPublisher({
          queueUrl,
          region: config.get('AWS_REGION', { infer: true }),
          endpoint: config.get('SQS_ENDPOINT', { infer: true }),
        });
        return new OutboxWorker(new OutboxRelay(db, publisher));
      },
    },
  ],
})
export class OutboxModule {}