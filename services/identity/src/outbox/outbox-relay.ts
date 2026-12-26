import { DataSource, In, IsNull } from 'typeorm';
import { EventPublisher } from './event-publisher';
import { OutboxEntity } from './outbox.entity';

const BATCH_SIZE = 10;

export class OutboxRelay {
  constructor(
    private readonly db: DataSource,
    private readonly publisher: EventPublisher,
  ) {}

  async relayBatch(): Promise<number> {
    const { sent, failure } = await this.db.transaction(async (tx) => {
      // FOR UPDATE SKIP LOCKED: si hay dos copias de identity, cada una toma avisos distintos.
      const events = await tx.find(OutboxEntity, {
        where: { publishedAt: IsNull() },
        order: { createdAt: 'ASC' },
        take: BATCH_SIZE,
        lock: { mode: 'pessimistic_write', onLocked: 'skip_locked' },
      });

      const sentIds: string[] = [];
      let error: unknown;
      for (const event of events) {
        try {
          await this.publisher.publish(event);
          sentIds.push(event.id);
        } catch (err) {
          error = err; // no seguimos: si la cola está caída, los demás también fallarían
          break;
        }
      }

      if (sentIds.length > 0) {
        await tx.update(OutboxEntity, { id: In(sentIds) }, { publishedAt: new Date() });
      }
      return { sent: sentIds.length, failure: error };
    });

    if (failure) {
      throw new Error('no se pudo enviar un aviso del outbox', { cause: failure });
    }
    return sent;
  }
}