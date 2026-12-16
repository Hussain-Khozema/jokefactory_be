-- +goose Up
-- The topic this customer wants, one of the round's three (round_ideal_profile,
-- TOPIC: "Work|Animals|Food"). '' means no topic of their own: every customer
-- wants what the profile says, as before this migration.
-- See domain/scoring/customer_topic.go.
ALTER TABLE ai_customers ADD COLUMN topic TEXT NOT NULL DEFAULT '';

-- +goose Down
-- A round whose profile holds three topics keeps its most wanted one, the only
-- shape the previous backend accepts.
UPDATE round_ideal_profile SET ideal_category = split_part(ideal_category, '|', 1)
  WHERE dimension = 'TOPIC';
ALTER TABLE ai_customers DROP COLUMN topic;
