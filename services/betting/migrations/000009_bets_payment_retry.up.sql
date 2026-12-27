-- Cuando toca volver a preguntar por el cobro de una apuesta en awaiting_payment.
-- El valor por defecto deja 30 segundos de margen para que la API termine su propio intento.
ALTER TABLE bets ADD COLUMN payment_retry_at TIMESTAMPTZ NOT NULL DEFAULT now() + interval '30 seconds';

-- La busqueda ahora es por esta fecha y no por placed_at.
DROP INDEX bets_awaiting_payment_idx;
CREATE INDEX bets_payment_retry_idx ON bets (payment_retry_at) WHERE status = 'awaiting_payment';