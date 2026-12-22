package httpapi

import (
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/enforce"
)

type exceptionDTO struct {
	Kind  enforce.ExceptionKind `json:"kind"`
	Start string                `json:"start"`
	Until string                `json:"until"`
}

// enforcementDTO is the router's state of a person's current block of an
// enforced group. Status is what the plan does (blocking, excepted,
// no_addresses, no_devices, truncated); Router says whether the router
// confirmed it (applied) or not (pending, failed, unavailable). Only
// applied_addresses were confirmed by the router.
type enforcementDTO struct {
	Status           enforce.Status      `json:"status"`
	Router           enforce.RouterState `json:"router"`
	Since            string              `json:"since"`
	Until            string              `json:"until"`
	ConfirmedAt      *string             `json:"confirmed_at"`
	Addresses        []string            `json:"addresses"`
	AppliedAddresses []string            `json:"applied_addresses"`
	Devices          int                 `json:"devices"`
	Exception        *exceptionDTO       `json:"exception"`
	LastError        string              `json:"last_error"`
}

func toEnforcement(b *enforce.BlockView, st domain.EnforcementStatus) *enforcementDTO {
	if b == nil {
		return nil
	}
	out := &enforcementDTO{
		Status: b.Status, Router: b.Router, Since: minuteTS(b.Since), Until: b.Until.UTC().Format(time.RFC3339),
		ConfirmedAt: ts(b.ConfirmedAt), Addresses: []string{}, AppliedAddresses: []string{}, Devices: len(b.Devices),
	}
	for _, a := range b.Addresses {
		out.Addresses = append(out.Addresses, a.String())
	}
	for _, a := range b.Applied {
		out.AppliedAddresses = append(out.AppliedAddresses, a.String())
	}
	if b.Exception != nil {
		out.Exception = &exceptionDTO{Kind: b.Exception.Kind, Start: b.Exception.Start.UTC().Format(time.RFC3339), Until: b.Exception.Until.UTC().Format(time.RFC3339)}
	}
	if b.Router == enforce.RouterFailed || b.Router == enforce.RouterUnavailable {
		out.LastError = st.LastError
	}
	return out
}

type unblockInput struct {
	PersonID domain.PersonID `json:"person_id"`
	GroupID  domain.GroupID  `json:"group_id"`
}

type unblockDTO struct {
	ID        int64           `json:"id"`
	PersonID  domain.PersonID `json:"person_id"`
	GroupID   domain.GroupID  `json:"group_id"`
	CreatedAt string          `json:"created_at"`
	Until     string          `json:"until"`
	CreatedBy string          `json:"created_by"`
}

func toUnblock(u domain.Unblock) unblockDTO {
	return unblockDTO{
		ID: u.ID, PersonID: u.Person, GroupID: u.Group, CreatedAt: u.CreatedAt.UTC().Format(time.RFC3339),
		Until: u.Until.UTC().Format(time.RFC3339), CreatedBy: u.CreatedBy,
	}
}
