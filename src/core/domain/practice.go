package domain

import "time"

// PracticeRoundID is the practice round's fixed id. Practice is a separate,
// hidden round (Round.IsPractice), not Round 1 wiped afterwards, so nothing of
// it, such as a joke still being scored when it ends, can reach Round 1.
const PracticeRoundID int64 = 1000

// PracticeDuration is how long practice runs. The server ends it.
const PracticeDuration = 5 * time.Minute

// PracticeExpired reports whether r is a practice round still marked ACTIVE
// after its five minutes.
func PracticeExpired(r *Round, now time.Time) bool {
	return r != nil && r.IsPractice && r.Status == RoundActive && r.StartedAt != nil &&
		now.Sub(*r.StartedAt) >= PracticeDuration
}

// WalkthroughStatus is how far a pair is in its role's guided tour. Empty: not
// opened yet.
type WalkthroughStatus string

const (
	WalkthroughNone    WalkthroughStatus = ""
	WalkthroughStarted WalkthroughStatus = "STARTED"
	WalkthroughDone    WalkthroughStatus = "DONE"
)
