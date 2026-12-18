package domain

import "testing"

// The defaults the course asks for: one cost ($0.25 per released joke), a
// $1 price against a $5 customer budget, a $20 starting balance, buy threshold
// 3.5 of 6 give or take 0.5, 2 customers per team arriving every minute, and 20
// sales at most per joke.
func TestDefaults(t *testing.T) {
	for _, n := range []int{1, 2} {
		cfg := DefaultRoundConfigFor(n)
		if cfg.BuyThreshold != 3.5 || cfg.Jitter != 0.5 || cfg.PreferenceBase != 5 {
			t.Fatalf("round %d buy threshold %v, jitter %v, preference base %v; want 3.5, 0.5, 5",
				n, cfg.BuyThreshold, cfg.Jitter, cfg.PreferenceBase)
		}
		if cfg.CostOfPublishing != 0.25 || cfg.HostingFeePerJokeMinute != 0 || cfg.StorageFeePerJokeMinute != 0 ||
			cfg.ShippingFeeSmall != 0 || cfg.ShippingFeeStandard != 0 || cfg.ShippingFeeLarge != 0 ||
			cfg.CostOfDiscard != 0 || cfg.SetupCostPerBatch != 0 || cfg.CarryingCostPerJokeMinute != 0 {
			t.Fatalf("round %d costs %+v; want only $0.25 per released joke", n, cfg)
		}
		if cfg.CustomerBudget != 5 || cfg.MarketPrice != 1 || cfg.StartingBalance != 20 {
			t.Fatalf("round %d budget %v, price %v, starting balance %v; want 5, 1, 20",
				n, cfg.CustomerBudget, cfg.MarketPrice, cfg.StartingBalance)
		}
		if cfg.MaxSalesPerJoke != 20 {
			t.Fatalf("round %d sells one joke %d times at most; want 20", n, cfg.MaxSalesPerJoke)
		}
		if cfg.CustomersPerMinutePerTeam != 2 || cfg.CustomersPerTeam != 0 || cfg.MarketTeams != 0 {
			t.Fatalf("round %d arrivals: %v per minute per team, %d per team, %d market teams; want 2, 0, 0",
				n, cfg.CustomersPerMinutePerTeam, cfg.CustomersPerTeam, cfg.MarketTeams)
		}
	}
}

func TestConfigFromRoundCarriesMarketSettings(t *testing.T) {
	got := ConfigFromRound(&Round{
		CustomersPerTeam: 7, CustomersPerMinutePerTeam: 1.5, MarketTeams: 4, StartingBalance: 12.5, MaxSalesPerJoke: 8,
	})
	if got.CustomersPerTeam != 7 || got.CustomersPerMinutePerTeam != 1.5 || got.MarketTeams != 4 ||
		got.StartingBalance != 12.5 || got.MaxSalesPerJoke != 8 {
		t.Fatalf("ConfigFromRound %+v; want 7 per team, 1.5 per minute, 4 teams, balance 12.5, 8 sales per joke", got)
	}
}
