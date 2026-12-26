export interface OutboxEvent {
  id: string;
  type: string;
  payload: Record<string, string>;
  createdAt: Date;
}

export abstract class EventPublisher {
  abstract publish(event: OutboxEvent): Promise<void>;
}