package httpapi

import (
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/quota"
	"github.com/mrRedSun/focus/internal/service"
	"github.com/mrRedSun/focus/internal/store"
)

// DTOs are the JSON shapes of the API. They are separate from the domain
// types so the wire format changes only on purpose.

func ts(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func minuteTS(m domain.Minute) string { return m.Time().Format(time.RFC3339) }

type personDTO struct {
	ID   domain.PersonID `json:"id"`
	Name string          `json:"name"`
}

func toPerson(p domain.Person) personDTO { return personDTO{ID: p.ID, Name: p.Name} }

type personInput struct {
	Name string `json:"name"`
}

type deviceDTO struct {
	ID        domain.DeviceID   `json:"id"`
	Kind      domain.DeviceKind `json:"kind"`
	Ident     string            `json:"ident"`
	Label     string            `json:"label"`
	Hostname  string            `json:"hostname"`
	PersonID  *domain.PersonID  `json:"person_id"`
	LastIP    string            `json:"last_ip"`
	FirstSeen *string           `json:"first_seen"`
	LastSeen  *string           `json:"last_seen"`
	ClaimedBy string            `json:"claimed_by"`
	Ignored   bool              `json:"ignored"`
	// AssignedAt is when usage storage started (null when unassigned or
	// assigned before this was recorded).
	AssignedAt *string `json:"assigned_at"`
	// LearnedName is the name the device announces on the network.
	LearnedName string `json:"learned_name"`
	// Recognised is set while the device is assigned because it was
	// recognised as another one.
	Recognised *recognitionDTO `json:"recognised"`
}

type recognitionDTO struct {
	DeviceID domain.DeviceID `json:"device_id"`
	At       *string         `json:"at"`
}

func toDevice(d domain.Device) deviceDTO {
	dto := deviceDTO{
		ID: d.ID, Kind: d.Key.Kind, Ident: d.Key.Ident, Label: d.Label, Hostname: d.Hostname,
		PersonID: d.PersonID, FirstSeen: ts(d.FirstSeen), LastSeen: ts(d.LastSeen), ClaimedBy: d.ClaimedBy,
		Ignored: d.Ignored, AssignedAt: ts(d.AssignedAt), LearnedName: d.LearnedName,
	}
	if r := d.Recognised; r != nil {
		dto.Recognised = &recognitionDTO{DeviceID: r.From, At: ts(r.At)}
	}
	if d.LastIP.IsValid() {
		dto.LastIP = d.LastIP.String()
	}
	return dto
}

type recentDTO struct {
	GroupID        domain.GroupID `json:"group_id"`
	Bytes          int64          `json:"bytes"`
	AmbiguousBytes int64          `json:"ambiguous_bytes"`
	ActiveMin      int            `json:"active_min"`
	ExemptMin      int            `json:"exempt_min"`
	LookupMin      int            `json:"lookup_min"`
	LastActivity   string         `json:"last_activity"`
}

type touchedDTO struct {
	GroupID  domain.GroupID `json:"group_id"`
	LastSeen string         `json:"last_seen"`
}

type deviceListItemDTO struct {
	deviceDTO
	Recent  []recentDTO  `json:"recent"`
	Touched []touchedDTO `json:"touched"`
}

func toDeviceListItem(v service.DeviceView) deviceListItemDTO {
	out := deviceListItemDTO{deviceDTO: toDevice(v.Device), Recent: []recentDTO{}, Touched: []touchedDTO{}}
	for _, t := range v.Recent {
		out.Recent = append(out.Recent, toRecent(t))
	}
	for _, g := range v.Touched {
		out.Touched = append(out.Touched, touchedDTO{GroupID: g.Group, LastSeen: g.LastSeen.Format(time.RFC3339)})
	}
	return out
}

func toRecent(t store.UsageTotal) recentDTO {
	return recentDTO{
		GroupID: t.Group, Bytes: t.Bytes, AmbiguousBytes: t.AmbiguousBytes, ActiveMin: t.ActiveMin,
		ExemptMin: t.ExemptMin, LookupMin: t.LookupMin, LastActivity: minuteTS(t.LastMinute),
	}
}

type deviceUpdateInput struct {
	Label    string           `json:"label"`
	PersonID *domain.PersonID `json:"person_id"`
}

type ignoreInput struct {
	Ignored bool `json:"ignored"`
}

type claimInput struct {
	PersonID domain.PersonID `json:"person_id"`
	Label    string          `json:"label"`
}

type meDTO struct {
	User     string     `json:"user"`
	Admin    bool       `json:"admin"`
	ClientIP string     `json:"client_ip"`
	Timezone string     `json:"timezone"`
	Pending  bool       `json:"pending"`
	Outside  bool       `json:"outside"`
	Resolved bool       `json:"resolved"`
	Kind     string     `json:"kind,omitempty"`
	Ident    string     `json:"ident,omitempty"`
	Hostname string     `json:"hostname,omitempty"`
	Device   *deviceDTO `json:"device"`
}

func toMe(m service.Me, tz string, admin bool) meDTO {
	dto := meDTO{User: m.User, Admin: admin, Timezone: tz, Pending: m.Pending, Outside: m.Outside, Resolved: m.Resolved, Hostname: m.Hostname}
	if m.ClientIP.IsValid() {
		dto.ClientIP = m.ClientIP.String()
	}
	if m.Resolved {
		dto.Kind, dto.Ident = string(m.Key.Kind), m.Key.Ident
	}
	if m.Device != nil {
		d := toDevice(*m.Device)
		dto.Device = &d
	}
	return dto
}

type domainDTO struct {
	Suffix string       `json:"suffix"`
	Class  domain.Class `json:"class"`
}

type detectionDTO struct {
	ActiveBytesPerMin     int64 `json:"active_bytes_per_min"`
	AudioMaxBytesPerMin   int64 `json:"audio_max_bytes_per_min"`
	ExemptMarkerWindowMin int   `json:"exempt_marker_window_min"`
	ForegroundWindowMin   int   `json:"foreground_window_min"`
	GapBridgeMin          int   `json:"gap_bridge_min"`
}

type quotaDTO struct {
	Model     domain.QuotaModel `json:"model"`
	LimitMin  int               `json:"limit_min"`
	ResetAt   string            `json:"reset_at"`
	WindowMin int               `json:"window_min"`
	BlockMin  int               `json:"block_min"`
}

type groupDTO struct {
	ID        domain.GroupID         `json:"id"`
	Name      string                 `json:"name"`
	Domains   []domainDTO            `json:"domains"`
	Detection detectionDTO           `json:"detection"`
	Quota     quotaDTO               `json:"quota"`
	Mode      domain.EnforcementMode `json:"mode"`
	Reward    rewardDTO              `json:"reward"`
}

// rewardDTO is what a won practice round earns during a block; rounds 0
// means no daily limit.
type rewardDTO struct {
	Minutes int `json:"minutes"`
	Rounds  int `json:"rounds"`
}

// groupInput is the body of create and update; the ID comes from the path.
// An omitted mode is shadow, an omitted reward the default.
type groupInput struct {
	Name      string                 `json:"name"`
	Domains   []domainDTO            `json:"domains"`
	Detection detectionDTO           `json:"detection"`
	Quota     quotaDTO               `json:"quota"`
	Mode      domain.EnforcementMode `json:"mode"`
	Reward    rewardDTO              `json:"reward"`
}

func toGroup(g domain.Group) groupDTO {
	out := groupDTO{
		ID: g.ID, Name: g.Name, Domains: []domainDTO{}, Mode: g.Mode, Reward: rewardDTO(g.Reward),
		Detection: detectionDTO(g.Detection),
		Quota: quotaDTO{
			Model: g.Quota.Model, LimitMin: g.Quota.LimitMin, ResetAt: g.Quota.ResetAt.String(),
			WindowMin: g.Quota.WindowMin, BlockMin: g.Quota.BlockMin,
		},
	}
	for _, d := range g.Domains {
		out.Domains = append(out.Domains, domainDTO(d))
	}
	return out
}

func (in groupInput) toDomain() (domain.Group, error) {
	g := domain.Group{
		Name: in.Name, Detection: domain.Detection(in.Detection), Mode: in.Mode, Reward: domain.Reward(in.Reward),
		Quota: domain.Quota{Model: in.Quota.Model, LimitMin: in.Quota.LimitMin, WindowMin: in.Quota.WindowMin, BlockMin: in.Quota.BlockMin},
	}
	for _, d := range in.Domains {
		g.Domains = append(g.Domains, domain.DomainRule(d))
	}
	if in.Quota.Model == domain.QuotaDaily || in.Quota.ResetAt != "" {
		reset, err := domain.ParseClockTime(in.Quota.ResetAt)
		if err != nil {
			return g, domain.Problems{"quota.reset_at": err.Error()}.Err()
		}
		g.Quota.ResetAt = reset
	}
	return g, nil
}

// quotaStateDTO: allowance_min is limit_min (the configured limit) plus
// earned_min, and what used_min and remaining_min are measured against.
type quotaStateDTO struct {
	Model        domain.QuotaModel `json:"model"`
	LimitMin     int               `json:"limit_min"`
	EarnedMin    int               `json:"earned_min"`
	AllowanceMin int               `json:"allowance_min"`
	UsedMin      int               `json:"used_min"`
	RemainingMin int               `json:"remaining_min"`
	// LimitUsed: the configured limit is used up, so a game can earn
	// minutes, also while earned ones are left.
	LimitUsed    bool    `json:"limit_used"`
	WouldBlock   bool    `json:"would_block"`
	BlockedUntil *string `json:"blocked_until"`
	WindowStart  string  `json:"window_start"`
	NextReset    *string `json:"next_reset"`
}

func toQuotaState(s quota.State) quotaStateDTO {
	out := quotaStateDTO{
		Model: s.Model, LimitMin: s.LimitMin, EarnedMin: s.EarnedMin, AllowanceMin: s.AllowanceMin(),
		UsedMin: s.UsedMin, RemainingMin: s.RemainingMin, LimitUsed: s.LimitUsed(),
		WouldBlock: s.Blocked, WindowStart: minuteTS(s.WindowStart),
	}
	if s.Blocked {
		v := minuteTS(s.BlockedUntil)
		out.BlockedUntil = &v
	}
	if s.NextReset != 0 {
		v := minuteTS(s.NextReset)
		out.NextReset = &v
	}
	return out
}

type spanDTO struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

func toSpans(s []service.Span) []spanDTO {
	out := make([]spanDTO, len(s))
	for i, v := range s {
		out[i] = spanDTO{Start: minuteTS(v.Start), End: minuteTS(v.End)}
	}
	return out
}

type blockDTO struct {
	PersonID domain.PersonID   `json:"person_id"`
	GroupID  domain.GroupID    `json:"group_id"`
	Start    string            `json:"start"`
	End      string            `json:"end"`
	UsedMin  int               `json:"used_min"`
	LimitMin int               `json:"limit_min"`
	Model    domain.QuotaModel `json:"model"`
}

func toBlock(b domain.WouldBeBlock) blockDTO {
	return blockDTO{
		PersonID: b.Person, GroupID: b.Group, Start: minuteTS(b.Start), End: minuteTS(b.End),
		UsedMin: b.UsedMin, LimitMin: b.LimitMin, Model: b.Model,
	}
}
