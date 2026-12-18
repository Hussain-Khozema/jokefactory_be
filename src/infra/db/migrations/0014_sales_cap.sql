-- +goose Up
-- The most times one joke can sell in a round; then it is sold out. 0 means no
-- limit, which keeps rounds written before this migration as they were until
-- they are reset (the default is 20).
ALTER TABLE rounds
  ADD COLUMN max_sales_per_joke INT NOT NULL DEFAULT 0 CHECK (max_sales_per_joke >= 0);

-- What makes two jokes "the same joke": the text without case or spacing, as
-- usecase.normaliseJokeText has it. A team's copies of one joke share its limit.
ALTER TABLE jokes
  ADD COLUMN text_key TEXT GENERATED ALWAYS AS
    (md5(lower(btrim(regexp_replace(joke_text, '\s+', ' ', 'g'))))) STORED;

-- +goose Down
ALTER TABLE jokes DROP COLUMN text_key;
ALTER TABLE rounds DROP COLUMN max_sales_per_joke;
