# Joke Factory API

Backend for the Joke Factory classroom simulation. Students write jokes (JM),
Marketing titles and publishes them, an LLM classifies published jokes, and
simulated AI customers buy/swap based on fit to a hidden ideal profile.

## Architecture

Hexagonal (ports & adapters) layout:

```
src/
  app/                 # HTTP layer
    server/            # router, DI, lifecycle
    http/{handler,dto,response}/
    middleware/
  core/                # business logic (no I/O)
    domain/            # entities, enums, errors
      scoring/         # pure 3-tier fit + length classifier
    ports/             # repository, classifier, dispatcher interfaces
    usecase/           # session, instructor, batch, marketing,
                       # classification, aicustomer, feedback, stats
  infra/
    config/ logger/
    db/                # postgres pool + migrations + WithTx
    repo/postgres/     # one file per aggregate
    llm/               # Azure Foundry classifier (+ stub)
    worker/            # in-memory dispatcher + reconciler
```

- **Core** depends on nothing external.
- **Infra** implements ports.
- **App** wires HTTP → usecases → ports.

## Game flow

1. Students join; instructor assigns JM + Marketing per team and configures the round (including hidden `ideal_profile`).
2. Instructor starts the round. In the default Lean market, 2 AI customers per staffed team arrive every minute until the instructor ends the round; each shops once (personal buy threshold, $5 budget) and leaves.
3. JM submits batches; Marketing claims, titles, publishes/discards.
4. Published batches are classified asynchronously on six dimensions (Length in code; Topic, up to two per joke, Humor Style, Complexity, Wordplay and Title Fit by the LLM). The LLM also counts the jokes in each text: a text holding several jokes never sells.
5. Fit is materialized; AI customers buy/swap against `true_fit`.
6. Teams poll feedback (1 dimension done well, 2 to improve) and summary (balance = $20 starting balance + profit); instructor polls leaderboard stats.

## API (base `/v1`)

Identity: student routes use `X-User-Id`. Instructor routes require instructor auth.

| Method | Path | Notes |
|--------|------|-------|
| POST | `/session/join` | Join lobby |
| GET | `/session/me` | Current user |
| POST | `/instructor/login` | Instructor auth |
| GET | `/rounds/active` | Public round list (hides engine knobs) |
| POST | `/rounds/{id}/batches` | JM submit |
| GET | `/rounds/{id}/teams/{tid}/batches` | Team batches |
| GET | `/rounds/{id}/teams/{tid}/summary` | Team card |
| GET | `/rounds/{id}/teams/{tid}/feedback` | Curated dim feedback |
| GET | `/rounds/{id}/market` | Published jokes + sold counts |
| GET | `/marketing/queue/next` | Claim next batch |
| POST | `/marketing/batches/{id}/publish` | Publish/discard |
| GET | `/marketing/queue/count` | Queue depth |
| GET | `/instructor/rounds/{id}/lobby` | Lobby snapshot |
| POST | `/instructor/rounds/{id}/config` | Round params + ideal profile |
| POST | `/instructor/rounds/{id}/assign` | Assign teams |
| PATCH/DELETE | `/instructor/rounds/{id}/users/{uid}` | Manage users |
| POST | `/instructor/rounds/{id}/start` \| `/end` \| `/popups` | Lifecycle |
| GET | `/instructor/rounds/{id}/stats` | Leaderboard |
| POST | `/admin/reset` | Wipe game state |
| GET | `/health` \| `/health/detailed` | Health checks |

Errors: `{ "error": { "code", "message", "request_id" } }`.

## Configuration

All env vars use the `APP_` prefix.

| Variable | Default | Description |
|----------|---------|-------------|
| `APP_PORT` | `8080` | HTTP port |
| `APP_HOST` | `0.0.0.0` | Bind host |
| `APP_LOG_LEVEL` | `info` | debug/info/warn/error |
| `APP_LOG_FORMAT` | `json` | json/text |
| `APP_ADMIN_PASSWORD` | _(empty)_ | Instructor login; **no default** — empty refuses instructor login and logs a warning at startup |
| `APP_DB_HOST` | `localhost` | Postgres host |
| `APP_DB_PORT` | `5432` | Postgres port |
| `APP_DB_USER` | `postgres` | DB user |
| `APP_DB_PASSWORD` | `postgres` | DB password |
| `APP_DB_NAME` | `jokefactory` | Database name |
| `APP_DB_SSLMODE` | `disable` | Use `require` on Azure |
| `APP_LLM_BASE_URL` | _(empty)_ | Foundry `/openai/v1/` endpoint |
| `APP_LLM_API_KEY` | _(empty)_ | Foundry API key |
| `APP_LLM_DEPLOYMENT` | `gpt-4o-mini` | Deployment name |
| `APP_LLM_TEMPERATURE` | `0` | Sampling temperature |
| `APP_LLM_MAX_RETRIES` | `3` | Classifier retries |
| `APP_WORKER_POOL_SIZE` | `8` | Batches classified concurrently (ceiling is the Azure deployment quota) |
| `APP_WORKER_QUEUE_BUFFER` | `64` | Published batches that can queue before publish blocks |

When `APP_LLM_BASE_URL` / `APP_LLM_API_KEY` are unset, the **stub classifier** is used (local/dev).

## Local development

```bash
# Dependencies
go mod download

# Postgres (sslmode=disable)
docker compose up -d   # or: make docker-up
make migrate-up

# Run API
make run
# → http://localhost:8080

# Checks
make verify   # fmt + lint + tests
```

## Migrations

Goose SQL schema lives in a single file:

`src/infra/db/migrations/0001_schema.sql`

Fresh deploy: point goose at an empty Postgres database and run:

```bash
make migrate-up
make migrate-status
```

To wipe and recreate locally: drop/recreate the DB (or `make migrate-down`), then `migrate-up` again.
## Local run with the hash classifier

For pilots and smoke tests without Azure OpenAI keys, set `APP_LLM_MODE=hash` **and** `APP_LLM_HASH_CONFIRM=local-pilot-only` to use the deterministic hash classifier (default without LLM keys is the stub classifier). The hash classifier does not grade jokes with the LLM, so it is never for production: the server refuses to start with `APP_LLM_MODE=hash` unless the confirmation is also set, refuses any `APP_LLM_MODE` other than unset or `hash`, and logs a warning at startup whenever hash mode is on.

```bash
export APP_ADMIN_PASSWORD=...   # pick a local value; never commit it
APP_LLM_MODE=hash APP_LLM_HASH_CONFIRM=local-pilot-only docker compose up -d --build
make migrate-up                 # goose; DB_DSN defaults to localhost:5432
curl -s localhost:8081/health
```

### The trait classifier (feedback pilots)

`APP_LLM_MODE=traits` (with the same `APP_LLM_HASH_CONFIRM=local-pilot-only`) grades a joke whose text is in the trait corpus with that joke's categories and Title Fit "Strong", and any other text with the hash classifier. The corpus (`src/infra/llm/traitdata/trait-corpus.json`, 1,000 synthetic jokes, embedded in the binary) is generated by the frontend (`scripts/traits/generate-trait-corpus.mts`) and kept byte-identical in both repos; `TestTraitCorpusIsTheVersionedCopy` pins its SHA-256. The bots of the frontend's feedback pilot (`scripts/pilot/feedback-pilot.mts`) write only corpus jokes, so they know their own jokes' traits. Like hash mode, never for production.

```bash
APP_LLM_MODE=traits APP_LLM_HASH_CONFIRM=local-pilot-only docker compose up -d --build api
```

If something else already holds host port 5432, remap the compose Postgres with an override file kept outside the repo (`ports: !override ["55432:5432"]`), pass it with `docker compose -f docker-compose.yml -f <override> ...`, and run migrations with `DB_DSN=postgres://postgres:postgres@localhost:55432/jokefactory?sslmode=disable make migrate-up`.

The Lean SQL integration test runs against that database:

```bash
JF_TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/jokefactory?sslmode=disable \
  go test -tags integration ./src/infra/repo/postgres/ -run Lean -v -count=1
```

## Testing

```bash
make test
make verify
```

Phase flow tests live under `src/core/usecase/` (`phase3`…`phase10_e2e`). Scoring unit tests are in `src/core/domain/scoring/`.

## Azure deployment

Target stack (see `REFACTOR_PLAN.md` Appendix C):

- **Azure Container Apps** (pin `min=max=1` — in-memory queue/workers)
- **Azure Database for PostgreSQL Flexible Server** (`APP_DB_SSLMODE=require`)
- **Azure AI Foundry** (`gpt-4o-mini`)
- **ACR** + **Key Vault** for image/secrets

Provision with the `az` CLI sketch in Appendix C, then:

1. Set env vars / Key Vault secret refs on the Container App.
2. `make migrate-up` against the Azure DSN.
3. Build/push image (`az acr build` or GitHub Actions).
4. Smoke `/health` and a full classroom flow.

> Horizontal scale later requires replacing the in-memory dispatcher with a shared broker; the reconciler covers restarts today.

### Deploying the Marketing note (migration 0004)

1. Migrate the production database first: `DB_DSN=<production DSN> make migrate-up`, then `DB_DSN=<production DSN> make migrate-status` and confirm `0004_batch_marketing_note.sql` is Applied. The new backend selects `batches.marketing_note`, so it fails on every batch query until 0004 is applied.
2. Then `make deploy` the backend.
3. Deploy the frontend last. An old backend ignores the `note` field, so a new frontend talking to it would drop notes while showing "note sent".

Rollback: if the backend image is rolled back, do NOT run `migrate-down`. The old image works with the column present, and Down deletes every note.

### Deploying the Lean fees (migration 0005)

1. Migrate first: `DB_DSN=<DSN> make migrate-up`, then `DB_DSN=<DSN> make migrate-status` and confirm `0005_lean_fees.sql` is Applied. The new backend reads the five fee columns on every round query, so it fails until 0005 is applied.
2. Then deploy the backend, and press **Reset Game** before the next class: rounds written before 0005 carry zero fees and the old batch sizes until they are reset (Round 1 batch size 5, Round 2 batch size 10).
3. Deploy the frontend last. An older frontend keeps working against the new backend: `setup_cost` and `carrying_cost` remain in the stats as aliases of the fees.

Rollback: do NOT run `migrate-down`; the old image ignores the new columns.

### Deploying the tuned defaults and customers per team (migration 0006)

1. Migrate first: `DB_DSN=<DSN> make migrate-up`, then `DB_DSN=<DSN> make migrate-status` and confirm `0006_customers_per_team.sql` is Applied. The new backend reads `rounds.customers_per_team` on every round query, so it fails until 0006 is applied.
2. Then deploy the backend, and press **Reset Game** before the next class: rounds written before 0006 keep their stored settings and `customers_per_team` 0 (a fixed `customer_count`) until they are reset to the new defaults (storage $0.05 per joke-minute, buy threshold 8, preference base 5, 18 customers per team).
3. Deploy the frontend last. An older frontend keeps working: it never sends `customers_per_team`, so the stored value (18 after Reset Game) applies, and a LEAN round's `customer_count` becomes 18 × the staffed teams at start.

Rollback: do NOT run `migrate-down`; the old image ignores the new column (and then uses the stored `customer_count`).

### Deploying the two costs (listing and hosting)

No migration: the two costs are new defaults (listing `cost_of_publishing` $0.10 per released joke, hosting $0.05 per joke-minute; shipping, storage and discard 0) plus a lock on listing and discard once a Lean round has started. The order matters the other way round from 0004–0006:

1. **Deploy the frontend first.** An old frontend on the new backend names fees that are now $0 ("Shipping: $0 per batch of 5", $0 Shipping and Storage tiles, a tour step saying a batch "costs $0 to ship"). The new frontend hides any fee whose amount is 0, so it reads correctly on the old backend too.
2. Then `make deploy` the backend.
3. Press **Reset Game** before the next class. Rounds written before this deploy, live ones included, keep the old five fees until they are reset. After the reset, open Setup and confirm Rounds 1 and 2 show only Listing and Hosting.

Rollback: redeploy the previous image (and frontend, if needed). Nothing in the database changes shape, so there is nothing to migrate down; rounds reset under the new defaults keep the two costs until the next Reset Game.

### Deploying the six-dimension rubric, steady arrivals and starting balance (migrations 0007–0009)

The rubric goes to six dimensions (Length, Topic, Complexity, Wordplay, Timeliness, Title Fit; a joke scores 0–6), customers arrive steadily (`customers_per_minute_per_team`, default 2, for as long as the round runs), and every team starts with `starting_balance` ($20). New defaults: buy threshold 4 (of 6), jitter 0, customer budget $5, only cost $0.50 per released joke (hosting and every other fee 0).

1. Migrate first: `DB_DSN=<DSN> make migrate-up`, then `make migrate-status` and confirm 0007, 0008 and 0009 are Applied. 0007 renames the `FRESHNESS` dimension to `TIMELINESS` and maps stored ideal profiles onto the six dimensions; the new backend reads the 0008/0009 columns on every round query, so it fails until they are applied.
2. Deploy the backend, then the frontend straight after. The frontends are not interchangeable this time: an old frontend's Setup can send a buy threshold above 6, which the new backend refuses. An old frontend's eleven-key ideal profile is still accepted (dropped dimensions are ignored, old categories mapped, and a warning logged).
3. Press **Reset Game** before the next class: it gives Rounds 1 and 2 the new defaults and clears jokes classified on the old rubric.

Rollback: the old image expects the `FRESHNESS` dimension and twelve-dimension profiles. Run `make migrate-down` three times (0009, 0008, 0007), redeploy both old images, then press **Reset Game** and set the ideal profiles again (the dropped dimensions cannot be recovered).

### Deploying the five-dimension rubric (migration 0010)

Timeliness is dropped (the model cannot know recent news), so a joke scores 0–5 and the default buy threshold is 3.5 of 5. The classifier may give a joke two topics (stored as `Animals|Work`; Topic fit is 1 when the ideal is either), and returns `joke_count`, how many separate jokes the text holds. Above 1, Marketing released several jokes as one: its `true_fit` is 0, it never reaches a customer's shelf, and the team's feedback carries `joke_count` so the screens can say why.

1. Migrate first: `DB_DSN=<DSN> make migrate-up`, then `make migrate-status` and confirm 0010 is Applied. It adds `joke_fit.joke_count`, which the new backend reads and writes, removes Timeliness from stored ideal profiles and classifications, and moves rounds not yet ended from a threshold of 4 to 3.5 (and caps any above 5).
2. Deploy the backend, then the frontend straight after: an old frontend sends a five-key ideal profile (accepted, Timeliness ignored) but can send a threshold above 5, which the new backend refuses.
3. Press **Reset Game** before the next class.

Rollback: `make migrate-down` once (0010) and redeploy the previous images. Timeliness ideals are not restored; set the ideal profiles again.

### Deploying Humor Style as the sixth dimension (migration 0011)

Humor Style comes back as a categorical dimension: Pun, Observational, Irony, Absurdity, Exaggeration, Self-deprecating, Anti-joke, None of the above (Callback is gone, since each joke is judged on its own). A joke scores 0–6 and the default buy threshold is 4 of 6. The default Humor Style ideal is Observational.

1. Migrate first: `DB_DSN=<DSN> make migrate-up`, then `make migrate-status` and confirm 0011 is Applied. It gives rounds not yet ended a Humor Style ideal of Observational and moves their threshold from 3.5 to 4.
2. Deploy the backend, then the frontend straight after. An old frontend's four-key ideal profile is still accepted (Humor Style filled in as Observational, and a warning logged).
3. Press **Reset Game** before the next class.

Rollback: `make migrate-down` once (0011) and redeploy the previous images. It removes Humor Style ideals and classifications and moves open rounds back from 4 to 3.5.

### Deploying the full Marketing feedback (no migration)

`GET /v1/rounds/{rid}/teams/{tid}/feedback` now lists every published joke of the team, newest first (`feedback_joke_count` no longer caps it), and each joke carries `sold_count` and `dimensions`. `sold_count` counts every sale this round from `purchase_events`, including a sale a customer later swapped away. For every released joke, sold or not, `dimensions` holds every dimension's `category` (its level; Topic may be `Animals|Work`) and whether it `landed` (dim_fit at or above `feedback_pass_threshold`); it is `[]` until the joke is classified. Marketing's screen shows only the missed ones. `good_dimensions`, `improve_dimensions` and `improve_hints` are unchanged, for the bot players.

1. Deploy the backend, then the frontend. The new fields are additive: an old frontend ignores them, and the new frontend reads their absence as an older backend.

### Deploying practice and walkthrough status (migration 0012)

`rounds.is_practice` marks the five-minute practice (round id 1000, hidden from the round list) and `users.walkthrough` holds how far each pair is in its guided tour. Migrate first, then deploy the backend, then the frontend.

Rollback: redeploy the previous image; it ignores both columns. Do NOT run `migrate-down` while a practice round exists and anyone is playing: Down deletes it.

### Deploying three customer topics (migration 0013)

Customers no longer all want the same topic. A round's ideal `TOPIC` holds three, most wanted first (`"Work|Animals|Food"`): of every ten customers 5 want the first, 3 the second and 2 the third (`scoring.TopicShares`). A joke is still graded once; its topic point counts only for customers who want its topic (`scoring.FitFor`). `joke_fit.true_fit` is the fit for those customers, and feedback's `TOPIC` lands when the joke is about any of the three. A single topic is still accepted and means every customer wants it, so stored rounds and an older frontend keep working. `GET /v1/instructor/rounds/{rid}/topic-demand` (instructor only) compares customers, published jokes and sales by topic. The LLM is called exactly as before.

1. Migrate first: `DB_DSN=<DSN> make migrate-up`, then `make migrate-status` and confirm 0012 and 0013 are Applied. 0013 adds `ai_customers.topic`, empty for existing customers; an older backend ignores it.
2. Deploy the backend, then the frontend. The other way round, a new frontend's three topics are refused by the old backend.
3. Press **Reset Game** before the next class.

Rollback: redeploy the previous frontend and backend, then `make migrate-down` once (0013). It cuts stored ideals back to their most wanted topic, which the previous backend needs.

### Deploying the sales limit per joke and the new defaults (migration 0014)

One joke sells at most `max_sales_per_joke` times in a round (default 20, 0 = no limit, locked once the round starts), then it is sold out: it leaves the shelf, and `sold_out` is true on the market, batches and feedback endpoints. A team's copies of the same text (`jokes.text_key`: no case, no extra spaces) share the limit. `BuyJoke` counts under a lock on the team's row, so the limit holds however many polls serve customers at once, and a customer whose pick has just sold out picks another joke. New defaults: price $1, $0.25 per released joke, buy threshold 3.5 of 6, jitter 0.5.

1. Migrate first: `DB_DSN=<DSN> make migrate-up`, then `make migrate-status` and confirm 0014 is Applied. It adds `rounds.max_sales_per_joke` (0 for existing rounds) and the generated `jokes.text_key`; the new backend reads both, and an older backend ignores them.
2. Deploy the backend, then the frontend.
3. Press **Reset Game** before the next class: existing rounds keep their stored prices and no limit until then.

Rollback: redeploy the previous images; leave the columns in place.

## Make targets

```bash
make help          # list targets
make run build test lint fmt verify
make migrate-up migrate-down migrate-status
make docker-up docker-down
make deploy        # az acr build + update Container App (needs az login)
```

## CI / CD

- **PRs:** `.github/workflows/verify.yml` runs `make verify`.
- **Local deploy:** `make deploy` (or `SKIP_VERIFY=1 make deploy` after `az login`).
- **Push to `main`:** `.github/workflows/deploy.yml` (needs GitHub OIDC setup).

One-time GitHub Actions OIDC setup: see [`docs/GITHUB_DEPLOY.md`](docs/GITHUB_DEPLOY.md).

## License

See [LICENSE](LICENSE) if present.
