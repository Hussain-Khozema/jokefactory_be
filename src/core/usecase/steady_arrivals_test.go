package usecase

import (
	"context"
	"log/slog"
	"math/rand"
	"sort"
	"sync"
	"testing"
	"time"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/ports"
	"jokefactory/src/core/usecase/testutil"
)

// steadyRate is the default steady arrival rate: customers per team per minute.
const steadyRate = 2

// steadyRound is leanRound on steady arrivals at steadyRate, sized for teams
// teams.
func steadyRound(t *testing.T, st *testutil.Store, teams int) *domain.Round {
	t.Helper()
	round, _, _ := leanRound(t, st)
	cfg := domain.ConfigFromRound(round)
	cfg.CustomersPerMinutePerTeam = steadyRate
	cfg.MarketTeams = teams
	stored, err := st.UpdateRoundConfig(context.Background(), round.ID, &cfg)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func TestSteadyArrivalsStartWithNoCustomers(t *testing.T) {
	st := testutil.NewStore()
	round := steadyRound(t, st, 3)
	svc := NewAICustomerService(st, rand.New(rand.NewSource(1)), slog.Default())
	if err := svc.GenerateCustomers(context.Background(), round); err != nil {
		t.Fatal(err)
	}
	if n := len(mustList(t, st, round.ID)); n != 0 {
		t.Fatalf("%d customers at start; want 0 (they arrive as the round runs)", n)
	}
}

// 2 per team per minute with 3 teams is 6 a minute, one every 10 seconds:
// after 95 seconds 9 have arrived, each once, at 10 s, 20 s, … 90 s.
func TestSteadyArrivalsArriveAtTheRateAndOnlyOnce(t *testing.T) {
	st := testutil.NewStore()
	round := steadyRound(t, st, 3)
	svc := NewAICustomerService(st, rand.New(rand.NewSource(1)), slog.Default())
	ctx := context.Background()

	at := round.StartedAt.Add(95 * time.Second)
	for i := 0; i < 3; i++ { // repeated polls at the same instant add nobody
		if err := svc.ServeArrivals(ctx, round.ID, at); err != nil {
			t.Fatal(err)
		}
	}
	custs := mustList(t, st, round.ID)
	if len(custs) != 9 {
		t.Fatalf("%d customers after 95 s; want 9", len(custs))
	}
	sort.Slice(custs, func(i, j int) bool { return *custs[i].ArrivalSeq < *custs[j].ArrivalSeq })
	for i, c := range custs {
		if *c.ArrivalSeq != i+1 {
			t.Fatalf("arrival %d has seq %d", i+1, *c.ArrivalSeq)
		}
		if off := c.ArrivesAt.Sub(*round.StartedAt); off != time.Duration(i+1)*10*time.Second {
			t.Fatalf("arrival %d at %v; want %v", i+1, off, time.Duration(i+1)*10*time.Second)
		}
		if c.ShoppedAt == nil {
			t.Fatalf("arrival %d was not served", i+1)
		}
		if c.PersonalThreshold != round.BuyThreshold || c.StartingBudget != round.CustomerBudget {
			t.Fatalf("arrival %d threshold %v budget %v; want %v and %v (jitter 0)",
				i+1, c.PersonalThreshold, c.StartingBudget, round.BuyThreshold, round.CustomerBudget)
		}
	}

	// Later polls add only the new arrivals.
	if err := svc.ServeArrivals(ctx, round.ID, round.StartedAt.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n := len(mustList(t, st, round.ID)); n != 60 {
		t.Fatalf("%d customers after 10 minutes; want 60", n)
	}
}

// Customers keep arriving for as long as the round runs: there is no window.
func TestSteadyArrivalsHaveNoEnd(t *testing.T) {
	st := testutil.NewStore()
	round := steadyRound(t, st, 1)
	svc := NewAICustomerService(st, rand.New(rand.NewSource(1)), slog.Default())
	if err := svc.ServeArrivals(context.Background(), round.ID, round.StartedAt.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := len(mustList(t, st, round.ID)); n != 360 {
		t.Fatalf("%d customers after 3 hours; want 360", n)
	}
}

// Concurrent polls compute the same arrivals; the store keeps one of each.
func TestSteadyArrivalsUnderConcurrentPolls(t *testing.T) {
	st := testutil.NewStore()
	round := steadyRound(t, st, 2)
	svc := NewAICustomerService(st, rand.New(rand.NewSource(1)), slog.Default())
	at := round.StartedAt.Add(time.Minute)
	locked := &lockedStore{Store: st}
	svc.repo = locked
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = svc.ServeArrivals(context.Background(), round.ID, at)
		}()
	}
	wg.Wait()
	if n := len(mustList(t, st, round.ID)); n != 4 {
		t.Fatalf("%d customers after one minute of 2 teams × 2; want 4", n)
	}
}

func TestSteadyArrivalsNeverRunInClassic(t *testing.T) {
	st := testutil.NewStore()
	round := steadyRound(t, st, 1)
	cfg := domain.ConfigFromRound(round)
	cfg.MarketMode = domain.MarketClassic
	if _, err := st.UpdateRoundConfig(context.Background(), round.ID, &cfg); err != nil {
		t.Fatal(err)
	}
	svc := NewAICustomerService(st, rand.New(rand.NewSource(1)), slog.Default())
	if err := svc.ServeArrivals(context.Background(), round.ID, round.StartedAt.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := len(mustList(t, st, round.ID)); n != 0 {
		t.Fatalf("%d customers in a CLASSIC round; want 0", n)
	}
}

// lockedStore serialises the calls ServeArrivals makes, as Postgres would;
// the in-memory store itself is not goroutine-safe. Each call is atomic on
// its own, so two pollers can still both read the same last arrival before
// either inserts — the race the unique arrival number must absorb.
type lockedStore struct {
	*testutil.Store
	mu sync.Mutex
}

func (s *lockedStore) GetRoundByID(ctx context.Context, id int64) (*domain.Round, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Store.GetRoundByID(ctx, id)
}

func (s *lockedStore) LastArrivalSeq(ctx context.Context, roundID int64) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Store.LastArrivalSeq(ctx, roundID)
}

func (s *lockedStore) InsertArrivals(ctx context.Context, roundID int64, cs []domain.AICustomer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Store.InsertArrivals(ctx, roundID, cs)
}

func (s *lockedStore) ClaimDueCustomers(ctx context.Context, roundID int64, now time.Time) ([]domain.AICustomer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Store.ClaimDueCustomers(ctx, roundID, now)
}

func (s *lockedStore) ListPublishedCandidates(ctx context.Context, roundID int64) ([]ports.CandidateJoke, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Store.ListPublishedCandidates(ctx, roundID)
}

func (s *lockedStore) BuyJoke(ctx context.Context, roundID, customerID, jokeID, teamID int64, price float64, maxSales int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Store.BuyJoke(ctx, roundID, customerID, jokeID, teamID, price, maxSales)
}
