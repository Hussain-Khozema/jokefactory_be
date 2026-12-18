package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"jokefactory/src/core/domain"
)

func (r *Repositories) GetActiveRound(ctx context.Context) (*domain.Round, error) {
	rd, err := scanRound(r.pg.Pool.QueryRow(ctx, `
		SELECT `+roundColumns+` FROM rounds WHERE status = 'ACTIVE' LIMIT 1`))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return rd, nil
}

func (r *Repositories) GetRoundByID(ctx context.Context, roundID int64) (*domain.Round, error) {
	rd, err := scanRound(r.pg.Pool.QueryRow(ctx, `
		SELECT `+roundColumns+` FROM rounds WHERE round_id = $1`, roundID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("round")
		}
		return nil, err
	}
	return rd, nil
}

func (r *Repositories) GetLatestRound(ctx context.Context) (*domain.Round, error) {
	rd, err := scanRound(r.pg.Pool.QueryRow(ctx, `
		SELECT `+roundColumns+` FROM rounds WHERE NOT is_practice ORDER BY round_id DESC LIMIT 1`))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return rd, nil
}

func (r *Repositories) ListRounds(ctx context.Context) ([]domain.Round, error) {
	rows, err := r.pg.Pool.Query(ctx, `SELECT `+roundColumns+` FROM rounds WHERE NOT is_practice ORDER BY round_id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rounds []domain.Round
	for rows.Next() {
		rd, err := scanRound(rows)
		if err != nil {
			return nil, err
		}
		rounds = append(rounds, *rd)
	}
	return rounds, rows.Err()
}

func (r *Repositories) UpdateRoundConfig(ctx context.Context, roundID int64, cfg *domain.RoundConfig) (*domain.Round, error) {
	rd, err := scanRound(r.pg.Pool.QueryRow(ctx, `
		UPDATE rounds
		SET customer_budget = $2,
		    batch_size = $3,
		    market_price = $4,
		    cost_of_publishing = $5,
		    cost_of_discard = $6,
		    customer_count = $7,
		    buy_threshold = $8,
		    jitter = $9,
		    swap_margin = $10,
		    feedback_joke_count = $11,
		    feedback_pass_threshold = $12,
		    market_mode = $13,
		    arrival_window_seconds = $14,
		    setup_cost_per_batch = $15,
		    carrying_cost_per_joke_minute = $16,
		    wip_limit = $17,
		    preference_base = $18,
		    shipping_fee_small = $19,
		    shipping_fee_standard = $20,
		    shipping_fee_large = $21,
		    storage_fee_per_joke_minute = $22,
		    hosting_fee_per_joke_minute = $23,
		    customers_per_team = $24,
		    customers_per_minute_per_team = $25,
		    market_teams = $26,
		    starting_balance = $27,
		    max_sales_per_joke = $28
		WHERE round_id = $1
		RETURNING `+roundColumns, roundID,
		cfg.CustomerBudget, cfg.BatchSize, cfg.MarketPrice, cfg.CostOfPublishing,
		cfg.CostOfDiscard, cfg.CustomerCount, cfg.BuyThreshold, cfg.Jitter,
		cfg.SwapMargin, cfg.FeedbackJokeCount, cfg.FeedbackPassThreshold,
		string(cfg.MarketMode), cfg.ArrivalWindowSeconds, cfg.SetupCostPerBatch,
		cfg.CarryingCostPerJokeMinute, cfg.WIPLimit, cfg.PreferenceBase,
		cfg.ShippingFeeSmall, cfg.ShippingFeeStandard, cfg.ShippingFeeLarge,
		cfg.StorageFeePerJokeMinute, cfg.HostingFeePerJokeMinute, cfg.CustomersPerTeam,
		cfg.CustomersPerMinutePerTeam, cfg.MarketTeams, cfg.StartingBalance, cfg.MaxSalesPerJoke))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("round")
		}
		return nil, err
	}
	return rd, nil
}

func (r *Repositories) InsertRoundConfig(ctx context.Context, roundID int64, cfg *domain.RoundConfig) (*domain.Round, error) {
	rd, err := r.UpdateRoundConfig(ctx, roundID, cfg)
	if err == nil {
		return rd, nil
	}
	if !domain.IsNotFound(err) {
		return nil, err
	}
	return r.insertRound(ctx, roundID, int(roundID), false, cfg)
}

func (r *Repositories) InsertPracticeRound(ctx context.Context, cfg *domain.RoundConfig) (*domain.Round, error) {
	// A start that failed half way leaves a CONFIGURED row behind: it was never
	// played, so it must not use up the game's one practice.
	if _, err := r.pg.Pool.Exec(ctx, `
		DELETE FROM rounds WHERE round_id = $1 AND is_practice AND status = 'CONFIGURED'`,
		domain.PracticeRoundID); err != nil {
		return nil, err
	}
	rd, err := r.insertRound(ctx, domain.PracticeRoundID, 1, true, cfg)
	if isUniqueViolation(err) {
		return nil, domain.NewConflictError("practice was already played")
	}
	return rd, err
}

// EndExpiredPractice compares and stores the database's own clock, the one
// started_at was written with.
func (r *Repositories) EndExpiredPractice(ctx context.Context) error {
	_, err := r.pg.Pool.Exec(ctx, `
		UPDATE rounds
		SET status = 'ENDED', ended_at = started_at + make_interval(secs => $2)
		WHERE round_id = $1 AND is_practice AND status = 'ACTIVE'
		  AND started_at <= now() - make_interval(secs => $2)`,
		domain.PracticeRoundID, domain.PracticeDuration.Seconds())
	return err
}

func (r *Repositories) insertRound(ctx context.Context, roundID int64, number int, practice bool, cfg *domain.RoundConfig) (*domain.Round, error) {
	return scanRound(r.pg.Pool.QueryRow(ctx, `
		INSERT INTO rounds (
			round_id, round_number, status,
			customer_budget, batch_size, market_price, cost_of_publishing,
			cost_of_discard, customer_count, buy_threshold, jitter, swap_margin,
			feedback_joke_count, feedback_pass_threshold,
			market_mode, arrival_window_seconds, setup_cost_per_batch,
			carrying_cost_per_joke_minute, wip_limit, preference_base,
			shipping_fee_small, shipping_fee_standard, shipping_fee_large,
			storage_fee_per_joke_minute, hosting_fee_per_joke_minute,
			customers_per_team, customers_per_minute_per_team, market_teams,
			starting_balance, max_sales_per_joke, is_practice
		)
		VALUES ($1, $2, 'CONFIGURED', $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13,
			$14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30)
		RETURNING `+roundColumns,
		roundID, number,
		cfg.CustomerBudget, cfg.BatchSize, cfg.MarketPrice, cfg.CostOfPublishing,
		cfg.CostOfDiscard, cfg.CustomerCount, cfg.BuyThreshold, cfg.Jitter,
		cfg.SwapMargin, cfg.FeedbackJokeCount, cfg.FeedbackPassThreshold,
		string(cfg.MarketMode), cfg.ArrivalWindowSeconds, cfg.SetupCostPerBatch,
		cfg.CarryingCostPerJokeMinute, cfg.WIPLimit, cfg.PreferenceBase,
		cfg.ShippingFeeSmall, cfg.ShippingFeeStandard, cfg.ShippingFeeLarge,
		cfg.StorageFeePerJokeMinute, cfg.HostingFeePerJokeMinute, cfg.CustomersPerTeam,
		cfg.CustomersPerMinutePerTeam, cfg.MarketTeams, cfg.StartingBalance, cfg.MaxSalesPerJoke, practice))
}

func (r *Repositories) UpsertIdealProfile(ctx context.Context, roundID int64, profile domain.IdealProfile) error {
	return r.pg.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM round_ideal_profile WHERE round_id = $1`, roundID); err != nil {
			return err
		}
		for dim, cat := range profile {
			if _, err := tx.Exec(ctx, `
				INSERT INTO round_ideal_profile (round_id, dimension, ideal_category)
				VALUES ($1, $2, $3)`, roundID, string(dim), cat); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repositories) GetIdealProfile(ctx context.Context, roundID int64) (domain.IdealProfile, error) {
	rows, err := r.pg.Pool.Query(ctx, `
		SELECT dimension, ideal_category
		FROM round_ideal_profile
		WHERE round_id = $1`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	profile := make(domain.IdealProfile)
	for rows.Next() {
		var dim, cat string
		if err := rows.Scan(&dim, &cat); err != nil {
			return nil, err
		}
		profile[domain.Dimension(dim)] = cat
	}
	return profile, rows.Err()
}

func (r *Repositories) StartRound(ctx context.Context, roundID int64) (*domain.Round, error) {
	var rd *domain.Round
	err := r.pg.WithTx(ctx, func(tx pgx.Tx) error {
		var err error
		rd, err = scanRound(tx.QueryRow(ctx, `
			UPDATE rounds
			SET status = 'ACTIVE',
			    started_at = COALESCE(started_at, now()),
			    ended_at = NULL
			WHERE round_id = $1
			RETURNING `+roundColumns, roundID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NewNotFoundError("round")
			}
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO team_rounds_state (round_id, team_id)
			SELECT $1, t.id FROM teams t
			ON CONFLICT DO NOTHING`, roundID)
		return err
	})
	return rd, err
}

func (r *Repositories) EndRound(ctx context.Context, roundID int64) (*domain.Round, error) {
	rd, err := scanRound(r.pg.Pool.QueryRow(ctx, `
		UPDATE rounds
		SET status = 'ENDED', ended_at = now()
		WHERE round_id = $1
		RETURNING `+roundColumns, roundID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("round")
		}
		return nil, err
	}
	return rd, nil
}

func (r *Repositories) SetRoundPopupState(ctx context.Context, roundID int64, isActive bool) (*domain.Round, error) {
	rd, err := scanRound(r.pg.Pool.QueryRow(ctx, `
		UPDATE rounds
		SET is_popped_active = $2
		WHERE round_id = $1
		RETURNING `+roundColumns, roundID, isActive))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("round")
		}
		return nil, err
	}
	return rd, nil
}

func (r *Repositories) EnsureTeamRoundState(ctx context.Context, roundID, teamID int64) error {
	_, err := r.pg.Pool.Exec(ctx, `
		INSERT INTO team_rounds_state (round_id, team_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, roundID, teamID)
	return err
}

// ResetGame clears all game data and puts every round back to CONFIGURED with
// the defaults: one Lean rule set, with batch_size 5 (exact) for Round 1 and
// 10 (a cap) for Round 2 and later.
func (r *Repositories) ResetGame(ctx context.Context) error {
	cfg := domain.DefaultRoundConfig()
	round2 := domain.DefaultRoundConfigFor(2)
	return r.pg.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			TRUNCATE TABLE
				purchase_events,
				purchases,
				ai_customers,
				classification_jobs,
				joke_fit,
				joke_dim_fit,
				joke_dimension_values,
				batch_submission_events,
				round_ideal_profile,
				jokes,
				batches,
				team_rounds_state
			RESTART IDENTITY CASCADE`); err != nil {
			return err
		}
		// Practice goes entirely, so the next class can have one.
		if _, err := tx.Exec(ctx, `DELETE FROM rounds WHERE is_practice`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE rounds
			SET status = 'CONFIGURED',
			    customer_budget = $1,
			    batch_size = CASE WHEN round_number >= 2 THEN $18::int ELSE $2::int END,
			    market_price = $3,
			    cost_of_publishing = $4,
			    cost_of_discard = $5,
			    customer_count = $6,
			    buy_threshold = $7,
			    jitter = $8,
			    swap_margin = $9,
			    feedback_joke_count = $10,
			    feedback_pass_threshold = $11,
			    market_mode = $12,
			    arrival_window_seconds = $13,
			    setup_cost_per_batch = $14,
			    carrying_cost_per_joke_minute = $15,
			    wip_limit = $16,
			    preference_base = $17,
			    shipping_fee_small = $19,
			    shipping_fee_standard = $20,
			    shipping_fee_large = $21,
			    storage_fee_per_joke_minute = $22,
			    hosting_fee_per_joke_minute = $23,
			    customers_per_team = $24,
			    customers_per_minute_per_team = $25,
			    market_teams = 0,
			    starting_balance = $26,
			    max_sales_per_joke = $27,
			    started_at = NULL,
			    ended_at = NULL,
			    is_popped_active = FALSE`,
			cfg.CustomerBudget,
			cfg.BatchSize,
			cfg.MarketPrice,
			cfg.CostOfPublishing,
			cfg.CostOfDiscard,
			cfg.CustomerCount,
			cfg.BuyThreshold,
			cfg.Jitter,
			cfg.SwapMargin,
			cfg.FeedbackJokeCount,
			cfg.FeedbackPassThreshold,
			string(cfg.MarketMode),
			cfg.ArrivalWindowSeconds,
			cfg.SetupCostPerBatch,
			cfg.CarryingCostPerJokeMinute,
			cfg.WIPLimit,
			cfg.PreferenceBase,
			round2.BatchSize,
			cfg.ShippingFeeSmall,
			cfg.ShippingFeeStandard,
			cfg.ShippingFeeLarge,
			cfg.StorageFeePerJokeMinute,
			cfg.HostingFeePerJokeMinute,
			cfg.CustomersPerTeam,
			cfg.CustomersPerMinutePerTeam,
			cfg.StartingBalance,
			cfg.MaxSalesPerJoke,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM users WHERE role IS DISTINCT FROM 'INSTRUCTOR'`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM teams`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `ALTER SEQUENCE teams_id_seq RESTART WITH 1`)
		return err
	})
}
