import { DataSourceOptions } from 'typeorm';
import { CreateUsers1798239600000 } from './migrations/1798239600000-CreateUsers';
import { UserEntity } from '../users/infrastructure/user.entity';
import { OutboxEntity } from '../outbox/outbox.entity';
import { CreateOutbox1798290600000 } from './migrations/1798290600000-CreateOutbox';

export function databaseOptions(url: string): DataSourceOptions {
  return {
    type: 'postgres',
    url,
    entities: [UserEntity, OutboxEntity],
    migrations: [CreateUsers1798239600000, CreateOutbox1798290600000],
    synchronize: false,
  };
}
