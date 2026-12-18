package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/ports"
)

func (r *Repositories) ReplaceAICustomers(ctx context.Context, roundID int64, customers []domain.AICustomer) error {
	return r.pg.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM ai_customers WHERE round_id = $1`, roundID); err != nil {
			return err
		}
		for _, c := range customers {
			if _, err := tx.Exec(ctx, `
				INSERT INTO ai_customers (round_id, personal_threshold, starting_budget, remaining_budget, arrives_at, topic)
				VALUES ($1, $2, $3, $4, $5, $6)`,
				roundID, c.PersonalThreshold, c.StartingBudget, c.RemainingBudget, c.ArrivesAt, c.Topic); err != nil {
				return err
			}
		}
		return nil
	})
}

// LastArrivalSeq returns the highest arrival_seq of the round's customers, 0
// when there are none.
func (r *Repositories) LastArrivalSeq(ctx context.Context, roundID int64) (int, error) {
	var last int
	err := r.pg.Pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(arrival_seq), 0) FROM ai_customers WHERE round_id = $1`, roundID).Scan(&last)
	return last, err
}

// InsertArrivals inserts steady-arrival customers in one transaction. The
// partial unique index on (round_id, arrival_seq) makes a concurrent
// caller's duplicate a no-op, so each arrival exists exactly once.
func (r *Repositories) InsertArrivals(ctx context.Context, roundID int64, customers []domain.AICustomer) error {
	if len(customers) == 0 {
		return nil
	}
	return r.pg.WithTx(ctx, func(tx pgx.Tx) error {
		for _, c := range customers {
			if _, err := tx.Exec(ctx, `
				INSERT INTO ai_customers
					(round_id, personal_threshold, starting_budget, remaining_budget, arrives_at, arrival_seq, topic)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT (round_id, arrival_seq) WHERE arrival_seq IS NOT NULL DO NOTHING`,
				roundID, c.PersonalThreshold, c.StartingBudget, c.RemainingBudget, c.ArrivesAt, c.ArrivalSeq, c.Topic); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repositories) ListAICustomers(ctx context.Context, roundID int64) ([]domain.AICustomer, error) {
	rows, err := r.pg.Pool.Query(ctx, `
		SELECT ai_customer_id, round_id, personal_threshold, starting_budget, remaining_budget, created_at,
		       arrives_at, shopped_at, topic
		FROM ai_customers WHERE round_id = $1 ORDER BY ai_customer_id`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.AICustomer
	for rows.Next() {
		var c domain.AICustomer
		if err := rows.Scan(
			&c.ID, &c.RoundID, &c.PersonalThreshold, &c.StartingBudget, &c.RemainingBudget, &c.CreatedAt,
			&c.ArrivesAt, &c.ShoppedAt, &c.Topic,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Repositories) ListCandidateJokes(ctx context.Context, jokeIDs []int64) ([]ports.CandidateJoke, error) {
	if len(jokeIDs) == 0 {
		return nil, nil
	}
	rows, err := r.pg.Pool.Query(ctx, `
		SELECT j.joke_id, b.team_id, b.round_id, jf.true_fit
		FROM jokes j
		JOIN batches b ON b.batch_id = j.batch_id
		JOIN joke_fit jf ON jf.joke_id = j.joke_id
		WHERE j.joke_id = ANY($1)
		  AND j.publish_status = 'PUBLISHED'
		  AND jf.joke_count = 1`, jokeIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ports.CandidateJoke
	for rows.Next() {
		var c ports.CandidateJoke
		if err := rows.Scan(&c.JokeID, &c.TeamID, &c.RoundID, &c.TrueFit); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Repositories) ListHoldings(ctx context.Context, roundID, aiCustomerID int64) ([]ports.HeldJoke, error) {
	rows, err := r.pg.Pool.Query(ctx, `
		SELECT p.joke_id, p.team_id, COALESCE(jf.true_fit, 0), p.price
		FROM purchases p
		LEFT JOIN joke_fit jf ON jf.joke_id = p.joke_id
		WHERE p.round_id = $1 AND p.ai_customer_id = $2
		ORDER BY p.joke_id`, roundID, aiCustomerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ports.HeldJoke
	for rows.Next() {
		var h ports.HeldJoke
		if err := rows.Scan(&h.JokeID, &h.TeamID, &h.TrueFit, &h.Price); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *Repositories) BuyJoke(
	ctx context.Context,
	roundID, aiCustomerID, jokeID, teamID int64,
	price float64,
	maxSales int,
) error {
	return r.pg.WithTx(ctx, func(tx pgx.Tx) error {
		var remaining float64
		err := tx.QueryRow(ctx, `
			SELECT remaining_budget FROM ai_customers
			WHERE ai_customer_id = $1 AND round_id = $2
			FOR UPDATE`, aiCustomerID, roundID).Scan(&remaining)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("ai_customer")
			}
			return err
		}
		if remaining < price {
			return domain.NewConflictError("insufficient budget")
		}
		if maxSales > 0 {
			if err := checkNotSoldOut(ctx, tx, roundID, jokeID, teamID, maxSales); err != nil {
				return err
			}
		}

		tag, err := tx.Exec(ctx, `
			INSERT INTO purchases (round_id, ai_customer_id, joke_id, team_id, price)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (round_id, ai_customer_id, joke_id) DO NOTHING`,
			roundID, aiCustomerID, jokeID, teamID, price)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil // already held
		}

		if _, err := tx.Exec(ctx, `
			UPDATE ai_customers SET remaining_budget = remaining_budget - $2
			WHERE ai_customer_id = $1`, aiCustomerID, price); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_events (round_id, ai_customer_id, joke_id, team_id, delta, price)
			VALUES ($1, $2, $3, $4, 1, $5)`,
			roundID, aiCustomerID, jokeID, teamID, price); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE team_rounds_state
			SET points_earned = points_earned + 1, updated_at = now()
			WHERE round_id = $1 AND team_id = $2`, roundID, teamID)
		return err
	})
}

// checkNotSoldOut returns ports.ErrSoldOut when the team's jokes with this
// joke's text have sold maxSales times this round. It locks the team's row
// first, so purchases of one team's jokes count and sell one after another and
// the limit holds however many polls serve customers at once.
func checkNotSoldOut(ctx context.Context, tx pgx.Tx, roundID, jokeID, teamID int64, maxSales int) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM teams WHERE id = $1 FOR NO KEY UPDATE`, teamID); err != nil {
		return err
	}
	var sold int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM purchases p
		JOIN jokes j ON j.joke_id = p.joke_id
		WHERE p.round_id = $1 AND p.team_id = $2
		  AND j.text_key = (SELECT text_key FROM jokes WHERE joke_id = $3)`,
		roundID, teamID, jokeID).Scan(&sold); err != nil {
		return err
	}
	if sold >= maxSales {
		return ports.ErrSoldOut
	}
	return nil
}

// soldOutJoins and soldOutExpr say whether a published joke is sold out: they join on
// jokes j and batches b, and take the round as $1. Only LEAN rounds have the
// limit (see BuyJoke's maxSales).
const (
	soldOutJoins = `
		JOIN rounds cap ON cap.round_id = b.round_id
		LEFT JOIN (
		  SELECT p.team_id, sj.text_key, COUNT(*)::int AS sold
		  FROM purchases p JOIN jokes sj ON sj.joke_id = p.joke_id
		  WHERE p.round_id = $1
		  GROUP BY p.team_id, sj.text_key
		) same ON same.team_id = b.team_id AND same.text_key = j.text_key`
	soldOutExpr = `(j.publish_status = 'PUBLISHED'
		        AND cap.market_mode = 'LEAN' AND cap.max_sales_per_joke > 0
		        AND COALESCE(same.sold, 0) >= cap.max_sales_per_joke)`
)

func (r *Repositories) SwapJoke(
	ctx context.Context,
	roundID, aiCustomerID, buyJokeID, buyTeamID, returnJokeID, returnTeamID int64,
	price float64,
) error {
	return r.pg.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			SELECT ai_customer_id FROM ai_customers
			WHERE ai_customer_id = $1 AND round_id = $2
			FOR UPDATE`, aiCustomerID, roundID); err != nil {
			return err
		}

		tag, err := tx.Exec(ctx, `
			DELETE FROM purchases
			WHERE round_id = $1 AND ai_customer_id = $2 AND joke_id = $3`,
			roundID, aiCustomerID, returnJokeID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.NewConflictError("held joke not found for swap")
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_events (round_id, ai_customer_id, joke_id, team_id, delta, price)
			VALUES ($1, $2, $3, $4, -1, $5)`,
			roundID, aiCustomerID, returnJokeID, returnTeamID, price); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE team_rounds_state
			SET points_earned = GREATEST(points_earned - 1, 0), updated_at = now()
			WHERE round_id = $1 AND team_id = $2`, roundID, returnTeamID); err != nil {
			return err
		}

		// Budget unchanged on swap (same market_price in/out).
		tag, err = tx.Exec(ctx, `
			INSERT INTO purchases (round_id, ai_customer_id, joke_id, team_id, price)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (round_id, ai_customer_id, joke_id) DO NOTHING`,
			roundID, aiCustomerID, buyJokeID, buyTeamID, price)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.NewConflictError("already holds buy target")
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_events (round_id, ai_customer_id, joke_id, team_id, delta, price)
			VALUES ($1, $2, $3, $4, 1, $5)`,
			roundID, aiCustomerID, buyJokeID, buyTeamID, price); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE team_rounds_state
			SET points_earned = points_earned + 1, updated_at = now()
			WHERE round_id = $1 AND team_id = $2`, roundID, buyTeamID)
		return err
	})
}

func (r *Repositories) ListMarket(ctx context.Context, roundID int64) ([]ports.MarketJoke, error) {
	rows, err := r.pg.Pool.Query(ctx, `
		SELECT j.joke_id, j.joke_text, j.joke_title, b.team_id, t.name,
		       COALESCE(sc.sold_count, 0), j.published_at, `+soldOutExpr+`
		FROM jokes j
		JOIN batches b ON b.batch_id = j.batch_id
		JOIN teams t ON t.id = b.team_id
		LEFT JOIN (
		  SELECT joke_id, COUNT(*)::int AS sold_count
		  FROM purchases
		  WHERE round_id = $1
		  GROUP BY joke_id
		) sc ON sc.joke_id = j.joke_id`+soldOutJoins+`
		WHERE b.round_id = $1 AND j.publish_status = 'PUBLISHED'
		ORDER BY j.published_at ASC NULLS LAST, j.joke_id ASC`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ports.MarketJoke
	for rows.Next() {
		var m ports.MarketJoke
		if err := rows.Scan(
			&m.JokeID, &m.JokeText, &m.JokeTitle, &m.TeamID, &m.TeamName,
			&m.SoldCount, &m.PublishedAt, &m.SoldOut,
		); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ClaimDueCustomers is a single UPDATE … RETURNING: under concurrency a second
// caller's UPDATE re-checks shopped_at IS NULL after the first commits, so a
// customer is claimed by exactly one caller. Uses idx_ai_customers_due.
//
// The now argument is ignored: arrives_at derives from rounds.started_at,
// which StartRound stamps with the database's now(), so the comparison uses
// the same clock and app-server clock skew cannot shift arrivals.
func (r *Repositories) ClaimDueCustomers(ctx context.Context, roundID int64, _ time.Time) ([]domain.AICustomer, error) {
	rows, err := r.pg.Pool.Query(ctx, `
		UPDATE ai_customers
		SET shopped_at = now()
		WHERE round_id = $1 AND shopped_at IS NULL AND arrives_at IS NOT NULL AND arrives_at <= now()
		RETURNING ai_customer_id, round_id, personal_threshold, starting_budget, remaining_budget,
		          created_at, arrives_at, shopped_at, topic`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AICustomer
	for rows.Next() {
		var c domain.AICustomer
		if err := rows.Scan(&c.ID, &c.RoundID, &c.PersonalThreshold, &c.StartingBudget, &c.RemainingBudget,
			&c.CreatedAt, &c.ArrivesAt, &c.ShoppedAt, &c.Topic); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListPublishedCandidates returns the round's current shelf: every published,
// classified joke with its team and true fit, leaving out texts that hold
// several jokes and jokes that are sold out (neither is for sale).
func (r *Repositories) ListPublishedCandidates(ctx context.Context, roundID int64) ([]ports.CandidateJoke, error) {
	rows, err := r.pg.Pool.Query(ctx, `
		SELECT j.joke_id, b.team_id, b.round_id, jf.true_fit, j.joke_text,
		       COALESCE(dv.category, ''), COALESCE(df.dim_fit, 0)
		FROM jokes j
		JOIN batches b ON b.batch_id = j.batch_id
		JOIN joke_fit jf ON jf.joke_id = j.joke_id
		LEFT JOIN joke_dimension_values dv ON dv.joke_id = j.joke_id AND dv.dimension = 'TOPIC'
		LEFT JOIN joke_dim_fit df ON df.joke_id = j.joke_id AND df.dimension = 'TOPIC'`+soldOutJoins+`
		WHERE b.round_id = $1 AND j.publish_status = 'PUBLISHED'
		  AND jf.joke_count = 1 AND NOT `+soldOutExpr, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.CandidateJoke
	for rows.Next() {
		var c ports.CandidateJoke
		if err := rows.Scan(&c.JokeID, &c.TeamID, &c.RoundID, &c.TrueFit, &c.Text, &c.Topics, &c.TopicFit); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// TopicCounts counts the round's customers who have shopped, its published and
// graded jokes, and its sales, by topic.
func (r *Repositories) TopicCounts(ctx context.Context, roundID int64) (*ports.TopicCounts, error) {
	out := &ports.TopicCounts{}
	var err error
	if out.Customers, err = r.countBy(ctx, `
		SELECT topic, COUNT(*)::int FROM ai_customers
		WHERE round_id = $1 AND shopped_at IS NOT NULL
		GROUP BY topic`, roundID); err != nil {
		return nil, err
	}
	if out.Jokes, err = r.countBy(ctx, `
		SELECT dv.category, COUNT(*)::int
		FROM jokes j
		JOIN batches b ON b.batch_id = j.batch_id
		JOIN joke_dimension_values dv ON dv.joke_id = j.joke_id AND dv.dimension = 'TOPIC'
		WHERE b.round_id = $1 AND j.publish_status = 'PUBLISHED'
		GROUP BY dv.category`, roundID); err != nil {
		return nil, err
	}
	rows, err := r.pg.Pool.Query(ctx, `
		SELECT COALESCE(dv.category, ''), c.topic, COUNT(*)::int
		FROM purchases p
		JOIN ai_customers c ON c.ai_customer_id = p.ai_customer_id
		LEFT JOIN joke_dimension_values dv ON dv.joke_id = p.joke_id AND dv.dimension = 'TOPIC'
		WHERE p.round_id = $1
		GROUP BY 1, 2`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s ports.TopicSales
		if err := rows.Scan(&s.JokeTopics, &s.CustomerTopic, &s.Count); err != nil {
			return nil, err
		}
		out.Sales = append(out.Sales, s)
	}
	return out, rows.Err()
}

// countBy runs a query of (text, count) rows for one round.
func (r *Repositories) countBy(ctx context.Context, sql string, roundID int64) (map[string]int, error) {
	rows, err := r.pg.Pool.Query(ctx, sql, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var key string
		var n int
		if err := rows.Scan(&key, &n); err != nil {
			return nil, err
		}
		out[key] = n
	}
	return out, rows.Err()
}
