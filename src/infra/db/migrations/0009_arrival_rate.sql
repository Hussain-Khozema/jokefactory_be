-- +goose Up
BEGIN;

-- Steady Lean arrivals: when customers_per_minute_per_team > 0, customers
-- arrive at that rate per team for as long as the round runs, instead of
-- all being created at start and spread over arrival_window_seconds.
-- market_teams is the number of staffed teams the rate was sized for, fixed
-- at start. 0 keeps rows written before this migration on the window rule.
ALTER TABLE rounds
  ADD COLUMN customers_per_minute_per_team NUMERIC(6,2) NOT NULL DEFAULT 0
    CHECK (customers_per_minute_per_team >= 0),
  ADD COLUMN market_teams INT NOT NULL DEFAULT 0 CHECK (market_teams >= 0);

-- A round with steady arrivals can outlast customer_count's old cap of one
-- batch of customers; arrivals are numbered so each is created exactly once.
ALTER TABLE ai_customers
  ADD COLUMN arrival_seq INT NULL;

CREATE UNIQUE INDEX idx_ai_customers_arrival_seq
  ON ai_customers (round_id, arrival_seq)
  WHERE arrival_seq IS NOT NULL;

COMMIT;

-- +goose Down
BEGIN;

DROP INDEX IF EXISTS idx_ai_customers_arrival_seq;
ALTER TABLE ai_customers DROP COLUMN arrival_seq;
ALTER TABLE rounds
  DROP COLUMN customers_per_minute_per_team,
  DROP COLUMN market_teams;

COMMIT;
