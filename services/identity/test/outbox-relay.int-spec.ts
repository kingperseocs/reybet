import { randomUUID } from 'node:crypto';
import { setTimeout as sleep } from 'node:timers/promises';
import { DataSource, IsNull } from 'typeorm';
import { databaseOptions } from '../src/database/database.options';
import { EventPublisher, OutboxEvent } from '../src/outbox/event-publisher';
import { OutboxRelay } from '../src/outbox/outbox-relay';
import { OutboxEntity, USER_REGISTERED } from '../src/outbox/outbox.entity';

/** Cola falsa: recuerda lo enviado y puede simular que está caída. */
class FakePublisher implements EventPublisher {
  readonly sent: string[] = [];
  /** Cuántos envíos funcionan antes de "caerse". */
  worksFor = Infinity;

  async publish(event: OutboxEvent): Promise<void> {
    await sleep(5); // como una llamada de red: da tiempo a que los relays se crucen
    if (this.sent.length >= this.worksFor) {
      throw new Error('cola caída');
    }
    this.sent.push(event.id);
  }
}

describe('OutboxRelay (integración)', () => {
  let db: DataSource;
  let publisher: FakePublisher;

  beforeAll(async () => {
    const url = process.env.TEST_DATABASE_URL;
    if (!url || !new URL(url).pathname.endsWith('_test')) {
      throw new Error('TEST_DATABASE_URL debe apuntar a una base que termine en _test');
    }
    db = await new DataSource(databaseOptions(url)).initialize();
    await db.runMigrations();
  });

  beforeEach(async () => {
    await db.query('TRUNCATE outbox');
    publisher = new FakePublisher();
  });

  afterAll(async () => {
    await db?.destroy();
  });

  /** Crea n avisos, del más antiguo al más nuevo, y devuelve sus ids en ese orden. */
  async function addEvents(n: number): Promise<string[]> {
    const rows = Array.from({ length: n }, (_, i) => ({
      id: randomUUID(),
      type: USER_REGISTERED,
      payload: { user_id: randomUUID() },
      createdAt: new Date(Date.UTC(2026, 11, 26, 12, 0, i)),
    }));
    await db.getRepository(OutboxEntity).insert(rows);
    return rows.map((r) => r.id);
  }

  const pending = () => db.getRepository(OutboxEntity).countBy({ publishedAt: IsNull() });

  it('envía los pendientes en orden y no los repite', async () => {
    const ids = await addEvents(3);
    const relay = new OutboxRelay(db, publisher);

    await expect(relay.relayBatch()).resolves.toBe(3);
    await expect(relay.relayBatch()).resolves.toBe(0);

    expect(publisher.sent).toEqual(ids);
    await expect(pending()).resolves.toBe(0);
  });

  it('si la cola se cae a la mitad, los que faltan salen al volver', async () => {
    const ids = await addEvents(3);
    const relay = new OutboxRelay(db, publisher);

    publisher.worksFor = 1;
    await expect(relay.relayBatch()).rejects.toThrow('no se pudo enviar');
    await expect(pending()).resolves.toBe(2);

    publisher.worksFor = Infinity;
    await expect(relay.relayBatch()).resolves.toBe(2);
    expect(publisher.sent).toEqual(ids); // ninguno perdido, ninguno repetido
  });

  it('dos relays a la vez no envían el mismo aviso', async () => {
    const ids = await addEvents(20);

    await Promise.all([
      new OutboxRelay(db, publisher).relayBatch(),
      new OutboxRelay(db, publisher).relayBatch(),
    ]);

    expect(publisher.sent).toHaveLength(20);
    expect(new Set(publisher.sent)).toEqual(new Set(ids));
  });
});