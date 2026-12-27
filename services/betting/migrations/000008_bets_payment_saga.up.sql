-- Las apuestas se cobran en el servicio wallet, que tiene su propia base de datos.

-- 1. Usuarios y billeteras ya no viven aqui: una llave foranea no puede cruzar de una base a otra.
ALTER TABLE bets DROP CONSTRAINT bets_user_fk;
ALTER TABLE bets DROP CONSTRAINT bets_wallet_fk;

-- wallet cobra por user_id, asi que las apuestas nuevas no necesitan saber el id de la billetera.
ALTER TABLE bets ALTER COLUMN wallet_id DROP NOT NULL;

-- 2. Dos estados nuevos:
--    awaiting_payment: guardada, esperando que wallet confirme el cobro.
--    rejected:         wallet no pudo cobrar (por ejemplo, sin saldo). Nunca llego a jugarse.
ALTER TABLE bets DROP CONSTRAINT bets_status_check;
ALTER TABLE bets ADD CONSTRAINT bets_status_check
    CHECK (status IN ('awaiting_payment', 'pending', 'won', 'lost', 'void', 'rejected'));

-- settled_at es la hora en que la apuesta se cerro: vacia mientras siga abierta.
ALTER TABLE bets DROP CONSTRAINT bets_settled_check;
ALTER TABLE bets ADD CONSTRAINT bets_settled_check
    CHECK ((status IN ('awaiting_payment', 'pending')) = (settled_at IS NULL));

-- payout_cents es lo que se pago: vacio mientras siga abierta, 0 si se rechazo.
ALTER TABLE bets DROP CONSTRAINT bets_payout_check;
ALTER TABLE bets ADD CONSTRAINT bets_payout_check CHECK (
    (status IN ('awaiting_payment', 'pending') AND payout_cents IS NULL)
    OR (status NOT IN ('awaiting_payment', 'pending') AND payout_cents IS NOT NULL AND payout_cents >= 0)
);

-- 3. Para encontrar rapido los cobros sin respuesta. Es parcial: casi siempre esta vacio.
CREATE INDEX bets_awaiting_payment_idx ON bets (placed_at) WHERE status = 'awaiting_payment';