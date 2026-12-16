package server_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"testing"
	"time"

	"jokefactory/src/app/server"
	"jokefactory/src/core/domain"
	"jokefactory/src/core/usecase/testutil"
	"jokefactory/src/infra/config"
)

type practiceClass struct {
	t          *testing.T
	st         *testutil.Store
	h          http.Handler
	instructor int64
	jm, mk     int64
	team       int64
}

// newPracticeClass signs in an instructor and two pairs; seat puts them on one team.
func newPracticeClass(t *testing.T, seat bool) *practiceClass {
	t.Helper()
	st := testutil.NewStore()
	cfg := &config.Config{Admin: config.AdminConfig{AdminPassword: "pw"}}
	c := &practiceClass{
		t: t, st: st,
		h: server.New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), st, nil, nil).Router(),
	}
	for id := int64(1); id <= 2; id++ {
		rc := domain.DefaultRoundConfigFor(int(id))
		if _, err := st.InsertRoundConfig(context.Background(), id, &rc); err != nil {
			t.Fatal(err)
		}
	}
	login := c.ok(http.MethodPost, "/v1/instructor/login", 0, map[string]any{"display_name": "I", "password": "pw"})
	c.instructor = int64(login["user"].(map[string]any)["user_id"].(float64))
	for _, name := range []string{"A", "B"} {
		c.ok(http.MethodPost, "/v1/session/join", 0, map[string]any{"display_name": name})
	}
	if !seat {
		return c
	}
	c.ok(http.MethodPost, "/v1/instructor/rounds/1/assign", c.instructor, map[string]any{"team_count": 1})
	for id, u := range st.Users {
		switch {
		case u.Role == nil:
		case *u.Role == domain.RoleJM:
			c.jm, c.team = id, *u.TeamID
		case *u.Role == domain.RoleMarketing:
			c.mk = id
		}
	}
	return c
}

func (c *practiceClass) ok(method, path string, user int64, body any) map[string]any {
	c.t.Helper()
	code, out := feesRequest(c.t, c.h, method, path, user, body)
	if code != http.StatusOK && code != http.StatusCreated {
		c.t.Fatalf("%s %s: %d %v", method, path, code, out)
	}
	return out
}

func (c *practiceClass) refused(path string, user int64, body any) {
	c.t.Helper()
	if code, out := feesRequest(c.t, c.h, http.MethodPost, path, user, body); code != http.StatusConflict {
		c.t.Fatalf("POST %s: %d %v; want 409", path, code, out)
	}
}

func (c *practiceClass) startPractice() {
	c.t.Helper()
	c.ok(http.MethodPost, "/v1/instructor/practice/start", c.instructor, practiceBody())
}

func (c *practiceClass) active() map[string]any {
	c.t.Helper()
	return c.ok(http.MethodGet, "/v1/rounds/active", 0, nil)["data"].(map[string]any)
}

// rewind makes the practice have started d ago.
func (c *practiceClass) rewind(d time.Duration) {
	at := time.Now().UTC().Add(-d)
	c.st.Rounds[domain.PracticeRoundID].StartedAt = &at
}

func practiceBody() map[string]any {
	p := map[string]any{}
	for k, v := range testutil.ValidIdealProfile() {
		p[string(k)] = v
	}
	return map[string]any{"ideal_profile": p}
}

const submitPractice = "/v1/rounds/1000/batches"

func (c *practiceClass) batch() map[string]any {
	return map[string]any{"team_id": c.team, "jokes": []string{"a", "b", "c", "d", "e"}}
}

// Practice copies Round 1's Setup, plays by Round 1's rules, and is never one
// of the game's rounds.
func TestPracticeStartsBesideTheRounds(t *testing.T) {
	c := newPracticeClass(t, true)
	if c.active()["practice"] != nil {
		t.Fatal("practice listed before it started")
	}
	c.ok(http.MethodPost, "/v1/instructor/rounds/1/config", c.instructor, map[string]any{"market_price": 3, "customer_budget": 9})
	c.startPractice()

	body := c.active()
	p, _ := body["practice"].(map[string]any)
	if p == nil {
		t.Fatalf("no practice in %v", body)
	}
	if p["status"] != "ACTIVE" || p["round_number"] != 1.0 || p["market_price"] != 3.0 || p["customer_budget"] != 9.0 || p["market_teams"] != 1.0 {
		t.Errorf("practice %v", p)
	}
	if left := p["seconds_left"].(float64); left < 299 || left > 300 {
		t.Errorf("seconds_left %v; want about 300", left)
	}
	rounds := body["rounds"].([]any)
	if len(rounds) != 2 {
		t.Fatalf("rounds %v; practice must not be one of them", rounds)
	}
	for _, r := range rounds {
		if s := r.(map[string]any)["status"]; s != "CONFIGURED" {
			t.Errorf("a game round is %v during practice", s)
		}
	}
	// Signing in again during practice still lands on the game's latest round.
	login := c.ok(http.MethodPost, "/v1/instructor/login", 0, map[string]any{"display_name": "I", "password": "pw"})
	if login["round_id"] == float64(domain.PracticeRoundID) {
		t.Error("login returned the practice round")
	}
	// Round 1's exact batch size applies.
	if code, _ := feesRequest(t, c.h, http.MethodPost, submitPractice, c.jm,
		map[string]any{"team_id": c.team, "jokes": []string{"only one"}}); code != http.StatusBadRequest {
		t.Errorf("one-joke batch in practice: %d; want 400", code)
	}
	c.ok(http.MethodPost, submitPractice, c.jm, c.batch())
}

func TestPracticeEndsByItselfAfterFiveMinutes(t *testing.T) {
	c := newPracticeClass(t, true)
	c.startPractice()
	c.rewind(298 * time.Second)
	if s := c.active()["practice"].(map[string]any)["status"]; s != "ACTIVE" {
		t.Fatalf("practice %v at 298 s; want ACTIVE", s)
	}
	c.rewind(300 * time.Second)
	// A student's poll ends it: the instructor's laptop may be asleep.
	p := c.active()["practice"].(map[string]any)
	if p["status"] != "ENDED" || p["seconds_left"] != 0.0 {
		t.Fatalf("practice %v at 300 s; want ENDED, 0 left", p)
	}
	c.refused(submitPractice, c.jm, c.batch())
}

// Even before any poll, a batch sent after the five minutes is refused.
func TestPracticeRefusesALateBatchBeforeAnyPoll(t *testing.T) {
	c := newPracticeClass(t, true)
	c.startPractice()
	c.rewind(301 * time.Second)
	c.refused(submitPractice, c.jm, c.batch())
}

func TestRoundOneIsUntouchedByPractice(t *testing.T) {
	c := newPracticeClass(t, true)
	c.startPractice()
	c.ok(http.MethodPost, submitPractice, c.jm, c.batch())
	c.refused("/v1/instructor/rounds/1/start", c.instructor, practiceBody())
	c.ok(http.MethodPost, "/v1/instructor/rounds/1000/end", c.instructor, nil)

	c.ok(http.MethodPost, "/v1/instructor/rounds/1/start", c.instructor, practiceBody())
	sum := c.ok(http.MethodGet, "/v1/rounds/1/teams/1/summary", c.jm, nil)["data"].(map[string]any)
	for _, k := range []string{"batches_created", "total_sales", "jokes_created", "published_jokes", "profit"} {
		if sum[k] != 0.0 {
			t.Errorf("Round 1 starts with %s = %v", k, sum[k])
		}
	}
	if sum["balance"] != domain.DefaultStartingBalance {
		t.Errorf("Round 1 balance %v; want the full starting balance", sum["balance"])
	}
	if u := c.st.Users[c.jm]; u.TeamID == nil || *u.TeamID != c.team {
		t.Error("the pair lost its team")
	}
	// Practice is over for good once a round has started.
	c.refused("/v1/instructor/practice/start", c.instructor, practiceBody())
}

func TestRoundOneStartsOnceAnExpiredPracticeWasNeverPolled(t *testing.T) {
	c := newPracticeClass(t, true)
	c.startPractice()
	c.rewind(10 * time.Minute)
	c.ok(http.MethodPost, "/v1/instructor/rounds/1/start", c.instructor, practiceBody())
}

func TestPracticeIsRefusedWhenItMakesNoSense(t *testing.T) {
	const start = "/v1/instructor/practice/start"
	empty := newPracticeClass(t, false)
	empty.refused(start, empty.instructor, practiceBody())

	c := newPracticeClass(t, true)
	if code, _ := feesRequest(t, c.h, http.MethodPost, start, c.jm, practiceBody()); code == http.StatusOK {
		t.Error("a student started practice")
	}
	c.startPractice()
	c.refused(start, c.instructor, practiceBody())
	c.ok(http.MethodPost, "/v1/instructor/rounds/1000/end", c.instructor, nil)
	c.refused(start, c.instructor, practiceBody())
}

func TestResetGameAllowsPracticeAgain(t *testing.T) {
	c := newPracticeClass(t, true)
	c.startPractice()
	c.ok(http.MethodPost, "/v1/admin/reset", c.instructor, map[string]any{})
	if c.active()["practice"] != nil {
		t.Error("practice survived Reset Game")
	}
	for _, name := range []string{"C", "D"} {
		c.ok(http.MethodPost, "/v1/session/join", 0, map[string]any{"display_name": name})
	}
	c.ok(http.MethodPost, "/v1/instructor/rounds/1/assign", c.instructor, map[string]any{"team_count": 1})
	c.startPractice()
}

// Each pair's walkthrough shows in the lobby, and starts over when its role changes.
func TestWalkthroughStatusReachesTheLobby(t *testing.T) {
	c := newPracticeClass(t, true)
	status := func(user int64) string {
		t.Helper()
		lobby := c.ok(http.MethodGet, "/v1/instructor/rounds/1/lobby", c.instructor, nil)["data"].(map[string]any)
		for _, team := range lobby["Teams"].([]any) {
			for _, m := range team.(map[string]any)["Members"].([]any) {
				if mm := m.(map[string]any); int64(mm["UserID"].(float64)) == user {
					return mm["Walkthrough"].(string)
				}
			}
		}
		t.Fatalf("user %d not in the lobby", user)
		return ""
	}
	if got := status(c.jm); got != "" {
		t.Errorf("before the tour: %q", got)
	}
	for _, s := range []string{"STARTED", "DONE"} {
		c.ok(http.MethodPost, "/v1/session/walkthrough", c.jm, map[string]any{"status": s})
		if got := status(c.jm); got != s {
			t.Errorf("walkthrough %q; want %q", got, s)
		}
	}
	if got := status(c.mk); got != "" {
		t.Errorf("the other pair reads %q", got)
	}
	if code, _ := feesRequest(t, c.h, http.MethodPost, "/v1/session/walkthrough", c.jm, map[string]any{"status": "nope"}); code != http.StatusBadRequest {
		t.Errorf("bad status: %d; want 400", code)
	}
	c.ok(http.MethodPatch, "/v1/instructor/rounds/1/users/"+strconv.FormatInt(c.jm, 10), c.instructor,
		map[string]any{"status": "ASSIGNED", "role": "MARKETING", "team_id": c.team})
	if got := status(c.jm); got != "" {
		t.Errorf("after a role change: %q; the new role's tour has not run", got)
	}
}
