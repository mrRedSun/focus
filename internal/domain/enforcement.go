package domain

import "time"

// Unblock lifts a person's block of a group until Until ("Unblock for
// today": the block's end, which for a daily quota is the next reset). The
// rows are also the log of who unblocked what.
type Unblock struct {
	ID        int64
	Person    PersonID
	Group     GroupID
	CreatedAt time.Time
	Until     time.Time
	// CreatedBy is the dashboard user (forward-auth identity).
	CreatedBy string
}

// EnforcedBlock is a block the router confirmed, as opposed to a
// WouldBeBlock, which the policy computes in both modes.
type EnforcedBlock struct {
	Person       PersonID
	Group        GroupID
	Start        Minute
	End          Minute
	FirstApplied time.Time
	LastApplied  time.Time
	// Addresses and Devices are the counts in the latest confirmed apply.
	Addresses int
	Devices   int
}

// ApplyState is the outcome of the latest apply on the router.
type ApplyState string

const (
	// ApplyNever: nothing was applied yet (no group enforced so far).
	ApplyNever ApplyState = ""
	// ApplyOK: the router confirmed the latest desired state.
	ApplyOK ApplyState = "ok"
	// ApplyFailed: the latest apply failed (connection, nft, invalid input).
	ApplyFailed ApplyState = "failed"
	// ApplyUnavailable: the installed router agent has no apply command.
	ApplyUnavailable ApplyState = "unavailable"
)

// EnforcementStatus is the outcome of the latest apply.
type EnforcementStatus struct {
	State         ApplyState
	LastAttemptAt time.Time
	LastSuccessAt time.Time
	LastError     string
	// LANElements and WGElements are what the router holds after the last
	// successful apply (MAC and tunnel-address elements).
	LANElements int
	WGElements  int
}

// Grant is an earned break: an exception to a person's block of a group
// over [Start, Until), for a won practice round.
type Grant struct {
	ID        int64
	Person    PersonID
	Group     GroupID
	RoundID   string
	CreatedAt time.Time
	Start     time.Time
	Until     time.Time
}

// RoundStatus is where a practice round is.
type RoundStatus string

const (
	RoundActive    RoundStatus = "active"
	RoundWon       RoundStatus = "won"
	RoundExpired   RoundStatus = "expired"
	RoundAbandoned RoundStatus = "abandoned"
)

// GameRound is a stored practice round. State is the game's own round
// state, opaque here.
type GameRound struct {
	ID     string
	Person PersonID
	// Group is the blocked group the round may earn minutes for; nil for
	// practice without a block.
	Group *GroupID
	Game  string
	// Status and Seq are kept apart from State so a concurrent answer can
	// be detected (see store.SaveAnswer).
	Status RoundStatus
	// Rewarded says the round was started while it could earn minutes.
	Rewarded   bool
	StartedAt  time.Time
	ExpiresAt  time.Time
	FinishedAt time.Time
	// AskedAt is when the current question was shown.
	AskedAt time.Time
	Seq     int
	State   []byte
}

// FactStat is a person's record for one fact of a game.
type FactStat struct {
	Fact     string
	Attempts int
	Wrong    int
	Streak   int
	TotalMS  int64
	LastAt   time.Time
}
