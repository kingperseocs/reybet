import { setTimeout as sleep } from 'node:timers/promises';
import { Logger, OnApplicationBootstrap, OnApplicationShutdown } from '@nestjs/common';
import { OutboxRelay } from './outbox-relay';

const IDLE_MS = 1_000;
const RETRY_MS = 5_000;

export class OutboxWorker implements OnApplicationBootstrap, OnApplicationShutdown {
  private readonly logger = new Logger(OutboxWorker.name);
  private readonly stop = new AbortController();
  private running: Promise<void> = Promise.resolve();
  constructor(private readonly relay: OutboxRelay | null) {}

  onApplicationBootstrap(): void {
    if (!this.relay) {
      this.logger.warn('USER_EVENTS_QUEUE_URL vacía: los avisos quedan pendientes en outbox');
      return;
    }
    this.logger.log('relay del outbox iniciado');
    this.running = this.loop(this.relay);
  }

  async onApplicationShutdown(): Promise<void> {
    this.stop.abort();
    await this.running;
  }

  private async loop(relay: OutboxRelay): Promise<void> {
    while (!this.stop.signal.aborted) {
      let waitMs = IDLE_MS;
      try {
        const sent = await relay.relayBatch();
        if (sent > 0) {
          this.logger.log(`avisos enviados: ${sent}`);
          waitMs = 0; // puede haber más: sigue sin esperar
        }
      } catch (err) {
        const cause: unknown = err instanceof Error && err.cause instanceof Error ? err.cause : err;
        this.logger.error(`no se pudieron enviar avisos, se reintentará: ${String(cause)}`);
        waitMs = RETRY_MS;
      }
      await this.pause(waitMs);
    }
  }

  private async pause(ms: number): Promise<void> {
    try {
      await sleep(ms, undefined, { signal: this.stop.signal });
    } catch (err) {
      if (!this.stop.signal.aborted) {
        throw err;
      }
    }
  }
}