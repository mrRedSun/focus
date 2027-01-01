package httpapi

import (
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/enforce"
)

// enforcementDTO is the router's state of a person's current block of an
// enforced group. Status is what the plan does (blocking,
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
	if b.Router == enforce.RouterFailed || b.Router == enforce.RouterUnavailable {
		out.LastError = st.LastError
	}
	return out
}
