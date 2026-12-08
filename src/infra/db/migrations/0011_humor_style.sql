-- +goose Up
BEGIN;

-- Humor Style comes back as a sixth dimension (Pun, Observational, Irony,
-- Absurdity, Exaggeration, Self-deprecating, Anti-joke, None of the above), so
-- a joke scores 0 to 6. HUMOR_STYLE never left the joke_dimension enum.
--
-- Rounds not yet ended get the default Humor Style ideal, Observational, so a
-- configured round can still start; the instructor can change it in Setup.
-- Ended rounds keep the profile they were played with.
INSERT INTO round_ideal_profile (round_id, dimension, ideal_category)
SELECT r.round_id, 'HUMOR_STYLE', 'Observational'
FROM rounds r
WHERE r.status <> 'ENDED'
  AND EXISTS (SELECT 1 FROM round_ideal_profile p WHERE p.round_id = r.round_id)
ON CONFLICT (round_id, dimension) DO NOTHING;

-- Callback was dropped from the old list: each joke is judged on its own.
UPDATE round_ideal_profile SET ideal_category = 'None of the above'
WHERE dimension = 'HUMOR_STYLE' AND ideal_category = 'Callback';

-- The buy threshold is out of 6 now. Rounds still to be played move from the
-- old default (3.5 of 5) to the new one (4 of 6). Ended rounds keep theirs.
UPDATE rounds SET buy_threshold = 4
WHERE status <> 'ENDED' AND buy_threshold = 3.5;

COMMIT;

-- +goose Down
BEGIN;

-- Back to five dimensions: Humor Style ideals and classifications go, as
-- Timeliness did in 0010, so feedback never names a dimension the rubric
-- does not have.
DELETE FROM round_ideal_profile WHERE dimension = 'HUMOR_STYLE';
DELETE FROM joke_dim_fit WHERE dimension = 'HUMOR_STYLE';
DELETE FROM joke_dimension_values WHERE dimension = 'HUMOR_STYLE';

UPDATE rounds SET buy_threshold = 3.5
WHERE status <> 'ENDED' AND buy_threshold = 4;

UPDATE rounds SET buy_threshold = 5
WHERE status <> 'ENDED' AND buy_threshold > 5;

COMMIT;
