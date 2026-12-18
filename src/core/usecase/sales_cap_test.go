package usecase

import (
	"context"
	"log/slog"
	"math/rand"
	"sync"
	"testing"
	"time"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/ports"
	"jokefactory/src/core/usecase/testutil"
)

// cappedRound is leanRound (10 customers, $3 each, price $1) with a limit of
// maxSales per joke and the extra jokes on the shelf.
func cappedRound(t *testing.T, st *testutil.Store, maxSales int, extra ...domain.Batch) (*domain.Round, int64, int64) {
	t.Helper()
	round, hi, lo := leanRound(t, st)
	round.MaxSalesPerJoke = maxSales
	st.Rounds[round.ID] = round
	for i := range extra {
		b := extra[i]
		b.RoundID, b.Status = round.ID, domain.BatchProcessed
		for k := range b.Jokes {
			b.Jokes[k].PublishStatus = domain.PublishPublished
			st.JokeFits[b.Jokes[k].ID] = &domain.JokeFit{JokeID: b.Jokes[k].ID, RoundID: round.ID, TrueFit: 5.5}
		}
		st.Batches[b.ID] = &b
	}
	return round, hi, lo
}

func serveAll(t *testing.T, st ports.Store, round *domain.Round) {
	t.Helper()
	svc := NewAICustomerService(st, rand.New(rand.NewSource(1)), slog.Default())
	if err := svc.GenerateCustomers(context.Background(), round); err != nil {
		t.Fatal(err)
	}
	if err := svc.ServeArrivals(context.Background(), round.ID, round.StartedAt.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func TestAJokeStopsSellingAtTheLimit(t *testing.T) {
	for _, tc := range []struct{ limit, want int }{{4, 4}, {10, 10}, {0, 10}} {
		st := testutil.NewStore()
		round, hi, lo := cappedRound(t, st, tc.limit)
		serveAll(t, st, round)
		if soldCount(t, st, hi) != tc.want || soldCount(t, st, lo) != tc.want {
			t.Errorf("limit %d: sold %d and %d; want %d each", tc.limit, soldCount(t, st, hi), soldCount(t, st, lo), tc.want)
		}
		market, err := st.ListMarket(context.Background(), round.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range market {
			if m.SoldOut != (tc.limit > 0) {
				t.Errorf("limit %d: joke %d sold_out %v after %d sales", tc.limit, m.JokeID, m.SoldOut, m.SoldCount)
			}
		}
	}
}

// Publishing a hit again must not restart its count; another team's joke with
// the same words has a count of its own.
func TestATeamsCopiesShareTheLimit(t *testing.T) {
	st := testutil.NewStore()
	const again, rival int64 = 301, 302
	round, hi, _ := cappedRound(t, st, 4,
		domain.Batch{ID: 3, TeamID: 1, Jokes: []domain.Joke{{ID: again, BatchID: 3, Text: "  STRONG "}}},
		domain.Batch{ID: 4, TeamID: 2, Jokes: []domain.Joke{{ID: rival, BatchID: 4, Text: "strong"}}})
	serveAll(t, st, round)
	if n := soldCount(t, st, hi) + soldCount(t, st, again); n != 4 {
		t.Errorf("team 1 sold its joke %d times over two copies; want 4", n)
	}
	if n := soldCount(t, st, rival); n != 4 {
		t.Errorf("team 2's own joke sold %d times; want 4", n)
	}
	market, _ := st.ListMarket(context.Background(), round.ID)
	for _, m := range market {
		if m.TeamID == 1 && !m.SoldOut {
			t.Errorf("copy %d (%d sales) is not marked sold out", m.JokeID, m.SoldCount)
		}
	}
}

// staleShelf lists every joke even once sold out, as a shelf read just before
// another poll's sale would.
type staleShelf struct{ *testutil.Store }

func (s staleShelf) ListPublishedCandidates(ctx context.Context, roundID int64) ([]ports.CandidateJoke, error) {
	rd := s.Rounds[roundID]
	limit := rd.MaxSalesPerJoke
	rd.MaxSalesPerJoke = 0
	defer func() { rd.MaxSalesPerJoke = limit }()
	return s.Store.ListPublishedCandidates(ctx, roundID)
}

// A customer whose pick has just sold out buys another joke they like instead.
func TestASoldOutPickIsReplaced(t *testing.T) {
	st := testutil.NewStore()
	var more []domain.Joke
	for i := int64(0); i < 6; i++ {
		more = append(more, domain.Joke{ID: 301 + i, BatchID: 3, Text: string(rune('a' + i))})
	}
	// 8 jokes × 4 sales = 32 to sell; 10 customers want 3 each.
	round, hi, _ := cappedRound(t, st, 4, domain.Batch{ID: 3, TeamID: 1, Jokes: more})
	for i := 0; i < 4; i++ { // the first joke is already sold out
		id := int64(9000 + i)
		st.AICustomers[id] = &domain.AICustomer{ID: id, RoundID: round.ID, RemainingBudget: 1}
		if err := st.BuyJoke(context.Background(), round.ID, id, hi, 1, 1, 4); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewAICustomerService(staleShelf{st}, rand.New(rand.NewSource(3)), slog.Default())
	if err := svc.GenerateCustomers(context.Background(), round); err != nil {
		t.Fatal(err)
	}
	if err := svc.ServeArrivals(context.Background(), round.ID, round.StartedAt.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if soldCount(t, st, hi) != 4 {
		t.Fatalf("sold-out joke sold %d times", soldCount(t, st, hi))
	}
	if n := len(st.Purchases); n < 4+26 { // 28 left on 7 jokes; a last customer may lack 3 different ones
		t.Errorf("only %d sales: customers left money unspent beside jokes they like", n-4)
	}
	for _, c := range mustList(t, st, round.ID) {
		if c.RemainingBudget < 0 {
			t.Fatalf("customer overspent: %+v", c)
		}
	}
}

func TestTheLimitHoldsUnderConcurrentPolls(t *testing.T) {
	st := testutil.NewStore()
	round, hi, lo := cappedRound(t, st, 5)
	locked := &lockedStore{Store: st}
	svc := NewAICustomerService(locked, rand.New(rand.NewSource(1)), slog.Default())
	if err := svc.GenerateCustomers(context.Background(), round); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 1; i <= 10; i++ {
		wg.Add(1)
		go func(at time.Time) {
			defer wg.Done()
			_ = svc.ServeArrivals(context.Background(), round.ID, at)
		}(round.StartedAt.Add(time.Duration(i*10) * time.Second))
	}
	wg.Wait()
	if soldCount(t, st, hi) != 5 || soldCount(t, st, lo) != 5 {
		t.Fatalf("sold %d and %d; want 5 each", soldCount(t, st, hi), soldCount(t, st, lo))
	}
}
