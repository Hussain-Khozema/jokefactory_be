-- +goose Up
BEGIN;

-- Every team starts the round with this many dollars; a team's balance is
-- starting_balance + profit. 0 keeps rows written before this migration as
-- they were until they are configured or reset (the default is $20).
ALTER TABLE rounds
  ADD COLUMN starting_balance NUMERIC(10,2) NOT NULL DEFAULT 0 CHECK (starting_balance >= 0);

COMMIT;

-- +goose Down
BEGIN;

ALTER TABLE rounds
  DROP COLUMN starting_balance;

COMMIT;
