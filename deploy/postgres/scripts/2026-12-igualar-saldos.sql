-- Pasa a wallet los movimientos que solo quedaron en la billetera antigua de betting.
-- Se ejecuta conectado a la base wallet, con los servicios apagados.
-- Si algo no cuadra, no se guarda nada. Se puede volver a correr: lo ya copiado se salta.
\set ON_ERROR_STOP on

BEGIN;

-- 1. Traer los movimientos de betting. Los que ya se copiaron conservan el mismo id.
CREATE TEMP TABLE antiguos (
    id uuid, user_id uuid, type text, amount_cents bigint,
    reference_id uuid, idempotency_key text, created_at timestamptz
) ON COMMIT DROP;

COPY antiguos
FROM PROGRAM 'psql -U postgres -d betting -c "COPY (SELECT t.id, w.user_id, t.type, t.amount_cents, t.reference_id, t.idempotency_key, t.created_at FROM wallet_transactions t JOIN wallets w ON w.id = t.wallet_id) TO STDOUT"';

-- 2. Quedarse con los que faltan en wallet y calcular el saldo despues de cada uno.
CREATE TEMP TABLE faltantes ON COMMIT DROP AS
SELECT a.*, w.id AS wallet_id,
       w.balance_cents + sum(a.amount_cents) OVER (PARTITION BY w.id ORDER BY a.created_at, a.id) AS balance_after_cents
FROM antiguos a
LEFT JOIN wallets w ON w.user_id = a.user_id AND w.type = 'real'
WHERE NOT EXISTS (SELECT 1 FROM wallet_transactions t WHERE t.id = a.id);

-- 3. Revisar antes de escribir.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM faltantes WHERE wallet_id IS NULL) THEN
        RAISE EXCEPTION 'hay movimientos de usuarios sin billetera en wallet: no se copia nada';
    END IF;
    -- El historial va por fecha: insertar en el medio dejaria saldos que no se siguen.
    IF EXISTS (
        SELECT 1 FROM faltantes f
        JOIN wallet_transactions t ON t.wallet_id = f.wallet_id AND t.created_at >= f.created_at
    ) THEN
        RAISE EXCEPTION 'hay movimientos mas antiguos que el ultimo de wallet: no se copia nada';
    END IF;
END $$;

-- 4. Copiar los movimientos y sumar al saldo.
INSERT INTO wallet_transactions (id, wallet_id, type, amount_cents, balance_after_cents, reference_id, idempotency_key, created_at)
SELECT id, wallet_id, type, amount_cents, balance_after_cents, reference_id, idempotency_key, created_at
FROM faltantes;

UPDATE wallets w
SET balance_cents = w.balance_cents + f.total, updated_at = now()
FROM (SELECT wallet_id, sum(amount_cents) AS total FROM faltantes GROUP BY wallet_id) f
WHERE w.id = f.wallet_id;

-- 5. Red de seguridad: en cada billetera tocada, saldo = suma de sus movimientos.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM wallets w
        WHERE w.id IN (SELECT wallet_id FROM faltantes)
          AND w.balance_cents <> (SELECT sum(t.amount_cents) FROM wallet_transactions t WHERE t.wallet_id = w.id)
    ) THEN
        RAISE EXCEPTION 'el saldo no coincide con los movimientos: no se copia nada';
    END IF;
END $$;

-- 6. Resumen (vacio si no faltaba nada).
SELECT left(f.user_id::text, 8) AS usuario, count(*) AS movimientos_copiados,
       sum(f.amount_cents) AS suma, max(w.balance_cents) AS saldo_final
FROM faltantes f JOIN wallets w ON w.id = f.wallet_id
GROUP BY f.user_id;

COMMIT;