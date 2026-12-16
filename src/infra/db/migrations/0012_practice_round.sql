-- +goose Up
BEGIN;

-- Practice is its own round (id 1000, round_number 1), hidden from the round
-- list, so Round 1 is never used before it starts. See domain/practice.go.
ALTER TABLE rounds ADD COLUMN is_practice BOOLEAN NOT NULL DEFAULT false;

-- How far each pair is in its role's guided tour: '' (not opened), STARTED or
-- DONE. The student's screen reports it; the instructor's lobby shows it.
ALTER TABLE users ADD COLUMN walkthrough TEXT NOT NULL DEFAULT ''
  CHECK (walkthrough IN ('', 'STARTED', 'DONE'));

COMMIT;

-- +goose Down
BEGIN;

DELETE FROM rounds WHERE is_practice;
ALTER TABLE rounds DROP COLUMN is_practice;
ALTER TABLE users DROP COLUMN walkthrough;

COMMIT;
