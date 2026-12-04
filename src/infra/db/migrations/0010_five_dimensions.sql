-- +goose Up
BEGIN;

-- The rubric drops Timeliness: the classifier cannot know recent news, so it
-- could not judge it fairly. Five dimensions remain (Length, Topic,
-- Complexity, Wordplay, Title Fit) and a joke scores 0 to 5. TIMELINESS stays
-- in the joke_dimension enum, unused, since Postgres cannot drop enum values.
DELETE FROM round_ideal_profile WHERE dimension = 'TIMELINESS';

-- Jokes classified before this migration lose their Timeliness rows, so a
-- team's feedback never names a dimension the rubric no longer has.
DELETE FROM joke_dim_fit WHERE dimension = 'TIMELINESS';
DELETE FROM joke_dimension_values WHERE dimension = 'TIMELINESS';

-- The buy threshold is out of 5 now. Rounds still to be played move from the
-- old default (4 of 6) to the new one (3.5 of 5); any other value is capped
-- at 5. Ended rounds keep the threshold they were played with.
UPDATE rounds SET buy_threshold = 3.5
WHERE status <> 'ENDED' AND buy_threshold = 4;

UPDATE rounds SET buy_threshold = 5
WHERE status <> 'ENDED' AND buy_threshold > 5;

-- How many separate jokes the classifier found in a released joke's text.
-- Above 1, Marketing released several jokes as one and no customer buys it.
ALTER TABLE joke_fit
  ADD COLUMN joke_count INT NOT NULL DEFAULT 1 CHECK (joke_count >= 1);

COMMIT;

-- +goose Down
BEGIN;

-- Timeliness ideals and classifications are not restored: Reset Game sets
-- the profiles again and reclassifies new jokes.
ALTER TABLE joke_fit DROP COLUMN joke_count;

UPDATE rounds SET buy_threshold = 4
WHERE status <> 'ENDED' AND buy_threshold = 3.5;

COMMIT;
