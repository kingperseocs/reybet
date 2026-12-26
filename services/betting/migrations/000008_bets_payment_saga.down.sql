-- Falla a proposito si ya hay apuestas en los estados nuevos o de usuarios de identity:
-- volver atras perderia informacion, y eso se decide a mano.
DROP INDEX bets_awaiting_payment_idx;

ALTER TABLE bets DROP CONSTRAINT bets_payout_check;
ALTER TABLE bets ADD CONSTRAINT bets_payout_check CHECK (
    (status = 'pending' AND payout_cents IS NULL)
    OR (status <> 'pending' AND payout_cents IS NOT NULL AND payout_cents >= 0)
);

ALTER TABLE bets DROP CONSTRAINT bets_settled_check;
ALTER TABLE bets ADD CONSTRAINT bets_settled_check
    CHECK ((status = 'pending') = (settled_at IS NULL));

ALTER TABLE bets DROP CONSTRAINT bets_status_check;
ALTER TABLE bets ADD CONSTRAINT bets_status_check
    CHECK (status IN ('pending', 'won', 'lost', 'void'));

ALTER TABLE bets ALTER COLUMN wallet_id SET NOT NULL;
ALTER TABLE bets ADD CONSTRAINT bets_wallet_fk FOREIGN KEY (wallet_id) REFERENCES wallets (id) ON DELETE RESTRICT;
ALTER TABLE bets ADD CONSTRAINT bets_user_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE RESTRICT;