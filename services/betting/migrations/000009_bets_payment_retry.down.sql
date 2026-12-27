DROP INDEX bets_payment_retry_idx;
CREATE INDEX bets_awaiting_payment_idx ON bets (placed_at) WHERE status = 'awaiting_payment';

ALTER TABLE bets DROP COLUMN payment_retry_at;