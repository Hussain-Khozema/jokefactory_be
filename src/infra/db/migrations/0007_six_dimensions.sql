-- +goose Up
BEGIN;

-- The rubric goes from twelve dimensions to six: Length, Topic, Complexity,
-- Wordplay, Timeliness (which replaces Freshness) and Title Fit. Postgres
-- cannot drop enum values, so HUMOR_STYLE, EDGINESS, STRUCTURE, SETUP_PAYOFF,
-- CLARITY and ENERGY stay in joke_dimension, unused.
ALTER TYPE joke_dimension RENAME VALUE 'FRESHNESS' TO 'TIMELINESS';

-- Stored ideal profiles (round_ideal_profile.dimension is TEXT, so the
-- rename above does not reach it): keep the five dimensions that remain,
-- rename Freshness, and map their categories onto the new scales, so a
-- configured round can still start. Jokes classified before this migration
-- keep their old rows; Reset Game clears them.
DELETE FROM round_ideal_profile
WHERE dimension NOT IN ('LENGTH', 'TOPIC', 'COMPLEXITY', 'WORDPLAY', 'FRESHNESS');

UPDATE round_ideal_profile SET dimension = 'TIMELINESS' WHERE dimension = 'FRESHNESS';

UPDATE round_ideal_profile SET ideal_category = 'Simple'
WHERE dimension = 'COMPLEXITY' AND ideal_category = 'Very simple';

UPDATE round_ideal_profile SET ideal_category = 'Medium'
WHERE dimension = 'WORDPLAY' AND ideal_category IN ('Light', 'Moderate');

UPDATE round_ideal_profile
SET ideal_category = CASE ideal_category
	WHEN 'Slightly current' THEN 'Moderate'
	WHEN 'Current'          THEN 'Current events'
	WHEN 'Very topical'     THEN 'Current events'
	WHEN 'Time-sensitive'   THEN 'Current events'
	ELSE ideal_category
END
WHERE dimension = 'TIMELINESS';

COMMIT;

-- +goose Down
BEGIN;

-- The dropped dimensions and the finer categories cannot be recovered; this
-- restores only the Freshness name, with the nearest old category.
UPDATE round_ideal_profile
SET ideal_category = CASE ideal_category
	WHEN 'Moderate'       THEN 'Slightly current'
	WHEN 'Current events' THEN 'Current'
	ELSE ideal_category
END
WHERE dimension = 'TIMELINESS';

UPDATE round_ideal_profile SET ideal_category = 'Light'
WHERE dimension = 'WORDPLAY' AND ideal_category = 'Medium';

UPDATE round_ideal_profile SET dimension = 'FRESHNESS' WHERE dimension = 'TIMELINESS';

ALTER TYPE joke_dimension RENAME VALUE 'TIMELINESS' TO 'FRESHNESS';

COMMIT;
