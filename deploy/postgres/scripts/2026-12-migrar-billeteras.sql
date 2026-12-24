-- Migracion unica: copia billeteras y movimientos de la base betting a la base wallet.
-- Se ejecuta conectado a la base wallet. Si algo falla, no se copia nada.
\set ON_ERROR_STOP on

BEGIN;

-- Billeteras que ya existian en wallet (por ejemplo, la de prueba), para no mezclarlas en la verificacion.
CREATE TEMP TABLE existentes AS SELECT id FROM wallets;

-- 1. Billeteras, con los mismos ids.
COPY wallets (id, user_id, type, currency, balance_cents, created_at, updated_at)
FROM PROGRAM 'psql -U postgres -d betting -c "COPY (SELECT id, user_id, type, currency, balance_cents, created_at, updated_at FROM wallets) TO STDOUT"';

-- 2. Movimientos (despues de las billeteras, por la llave foranea).
COPY wallet_transactions (id, wallet_id, type, amount_cents, balance_after_cents, reference_id, idempotency_key, created_at)
FROM PROGRAM 'psql -U postgres -d betting -c "COPY (SELECT id, wallet_id, type, amount_cents, balance_after_cents, reference_id, idempotency_key, created_at FROM wallet_transactions) TO STDOUT"';

-- 3. Red de seguridad: en cada billetera copiada, saldo = suma de sus movimientos.
DO $$
DECLARE
    descuadradas int;
BEGIN
    SELECT count(*) INTO descuadradas
    FROM wallets w
    WHERE w.id NOT IN (SELECT id FROM existentes)
      AND w.balance_cents <> COALESCE(
            (SELECT sum(t.amount_cents) FROM wallet_transactions t WHERE t.wallet_id = w.id), 0);

    IF descuadradas > 0 THEN
        RAISE EXCEPTION 'ledger descuadrado en % billeteras: no se migra nada', descuadradas;
    END IF;
END $$;

-- 4. Resumen.
SELECT
    (SELECT count(*) FROM wallets WHERE id NOT IN (SELECT id FROM existentes)) AS billeteras_copiadas,
    (SELECT count(*) FROM wallet_transactions t
       WHERE t.wallet_id NOT IN (SELECT id FROM existentes))                   AS movimientos_copiados;

COMMIT;