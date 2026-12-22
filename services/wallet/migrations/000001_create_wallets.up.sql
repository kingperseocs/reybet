-- Billeteras. user_id viene de otro servicio (usuarios): por eso NO hay FOREIGN KEY.
-- Una base de datos por servicio = no hay FK entre servicios.
CREATE TABLE wallets (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID NOT NULL,
    type                TEXT NOT NULL DEFAULT 'real',
    currency            TEXT NOT NULL DEFAULT 'PEN',
    balance_cents       BIGINT NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT wallets_type_check       CHECK (type IN ('real', 'bonus')),
    CONSTRAINT wallets_currency_check   CHECK (currency IN ('PEN')),
    CONSTRAINT wallets_balance_check    CHECK (balance_cents >= 0),
    CONSTRAINT wallets_user_type_unique UNIQUE (user_id, type, currency)
);