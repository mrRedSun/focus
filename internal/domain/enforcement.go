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
