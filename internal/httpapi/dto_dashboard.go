package httpapi

import (
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/service"
)

type deviceTodayDTO struct {
	Device    deviceDTO `json:"device"`
	ActiveMin int       `json:"active_min"`
	ExemptMin int       `json:"exempt_min"`
	Bytes     int64     `json:"bytes"`
	Active    []spanDTO `json:"active"`
}

type groupTodayDTO struct {
	GroupID     domain.GroupID         `json:"group_id"`
	Name        string                 `json:"name"`
	Mode        domain.EnforcementMode `json:"mode"`
	Enforcement *enforcementDTO        `json:"enforcement"`
	Reward      rewardDTO              `json:"reward"`
	EarnedMin   int                    `json:"earned_min"`
	ChargedMin  int                    `json:"charged_min"`
	Charged     []spanDTO              `json:"charged"`
	Quota       quotaStateDTO          `json:"quota"`
	Blocks      []blockDTO             `json:"would_be_blocks"`
	Devices     []deviceTodayDTO       `json:"devices"`
}

type todayDTO struct {
	Person   personDTO       `json:"person"`
	Date     string          `json:"date"`
	DayStart string          `json:"day_start"`
	DayEnd   string          `json:"day_end"`
	Now      string          `json:"now"`
	Groups   []groupTodayDTO `json:"groups"`
}

func toToday(t service.Today) todayDTO {
	out := todayDTO{
		Person: toPerson(t.Person), Date: t.Day.Date, DayStart: minuteTS(t.Day.Range.From),
		DayEnd: minuteTS(t.Day.Range.To), Now: minuteTS(t.Now), Groups: []groupTodayDTO{},
	}
	for _, g := range t.Groups {
		gd := groupTodayDTO{
			GroupID: g.Group.ID, Name: g.Group.Name, Mode: g.Group.Mode, Enforcement: toEnforcement(g.Enforcement, g.Status),
			Reward: rewardDTO(g.Group.Reward), EarnedMin: g.EarnedMin,
			ChargedMin: g.ChargedMin, Charged: toSpans(g.Charged),
			Quota: toQuotaState(g.Quota), Blocks: []blockDTO{}, Devices: []deviceTodayDTO{},
		}
		for _, b := range g.Blocks {
			gd.Blocks = append(gd.Blocks, toBlock(b))
		}
		for _, d := range g.Devices {
			gd.Devices = append(gd.Devices, deviceTodayDTO{
				Device: toDevice(d.Device), ActiveMin: d.ActiveMin, ExemptMin: d.ExemptMin, Bytes: d.Bytes, Active: toSpans(d.Active),
			})
		}
		out.Groups = append(out.Groups, gd)
	}
	return out
}

type historyGroupDTO struct {
	GroupID         domain.GroupID `json:"group_id"`
	ChargedMin      int            `json:"charged_min"`
	ActiveDeviceMin int            `json:"active_device_min"`
	ExemptMin       int            `json:"exempt_min"`
	Bytes           int64          `json:"bytes"`
	AmbiguousBytes  int64          `json:"ambiguous_bytes"`
	AmbiguousMin    int            `json:"ambiguous_min"`
	SharedBytes     int64          `json:"shared_bytes"`
	SharedActiveMin int            `json:"shared_active_min"`
	WouldBeBlocks   int            `json:"would_be_blocks"`
	EnforcedBlocks  int            `json:"enforced_blocks"`
}

type historyDayDTO struct {
	Date   string            `json:"date"`
	Groups []historyGroupDTO `json:"groups"`
}

type groupRefDTO struct {
	ID   domain.GroupID `json:"id"`
	Name string         `json:"name"`
}

type historyDTO struct {
	Person personDTO       `json:"person"`
	Groups []groupRefDTO   `json:"groups"`
	Days   []historyDayDTO `json:"days"`
}

func toHistory(h service.History) historyDTO {
	out := historyDTO{Person: toPerson(h.Person), Groups: []groupRefDTO{}, Days: []historyDayDTO{}}
	for _, g := range h.Groups {
		out.Groups = append(out.Groups, groupRefDTO{ID: g.ID, Name: g.Name})
	}
	for _, d := range h.Days {
		day := historyDayDTO{Date: d.Date, Groups: []historyGroupDTO{}}
		for _, g := range d.Groups {
			day.Groups = append(day.Groups, historyGroupDTO{
				GroupID: g.Group, ChargedMin: g.ChargedMin, ActiveDeviceMin: g.ActiveDeviceMin, ExemptMin: g.ExemptMin,
				Bytes: g.Bytes, AmbiguousBytes: g.AmbiguousBytes, AmbiguousMin: g.AmbiguousMin,
				SharedBytes: g.SharedBytes, SharedActiveMin: g.SharedActiveMin, WouldBeBlocks: g.WouldBeBlocks,
				EnforcedBlocks: g.EnforcedBlocks,
			})
		}
		out.Days = append(out.Days, day)
	}
	return out
}

type collectorDTO struct {
	Ready           bool                `json:"ready"`
	PollIntervalSec int                 `json:"poll_interval_sec"`
	LastPollAt      *string             `json:"last_poll_at"`
	LastSuccessAt   *string             `json:"last_success_at"`
	LastError       string              `json:"last_error"`
	LastDurationMS  int64               `json:"last_duration_ms"`
	RouterNow       *string             `json:"router_now"`
	Flows           int                 `json:"flows"`
	NewFlows        int                 `json:"new_flows"`
	QuerylogLines   int                 `json:"querylog_lines"`
	QuerylogBytes   int64               `json:"querylog_bytes"`
	SkippedBytes    int64               `json:"skipped_bytes"`
	ParseErrors     int                 `json:"parse_errors"`
	UnresolvedIPs   int                 `json:"unresolved_ips"`
	AttributionSize int                 `json:"attribution_size"`
	PendingFlows    int                 `json:"pending_flows"`
	BackfilledBytes int64               `json:"backfilled_bytes"`
	PendingDropped  int                 `json:"pending_dropped"`
	Shared          sharedTableDTO      `json:"shared"`
	Collisions      []collisionGroupDTO `json:"collisions"`
	Enforcement     routerApplyDTO      `json:"enforcement"`
}

type routerApplyDTO struct {
	State           domain.ApplyState `json:"state"`
	LastAttemptAt   *string           `json:"last_attempt_at"`
	LastSuccessAt   *string           `json:"last_success_at"`
	LastError       string            `json:"last_error"`
	LANElements     int               `json:"lan_elements"`
	WGElements      int               `json:"wg_elements"`
	ActiveBlocks    int               `json:"active_blocks"`
	DroppedElements int               `json:"dropped_elements"`
	MinSightings    int               `json:"min_sightings"`
}

type collisionDTO struct {
	// Domain is the registrable domain of the colliding names; empty for
	// sightings stored without a cause.
	Domain    string               `json:"domain"`
	Kind      domain.CollisionKind `json:"kind"`
	Addresses int                  `json:"addresses"`
	LastSeen  *string              `json:"last_seen"`
}

type collisionGroupDTO struct {
	GroupID domain.GroupID `json:"group_id"`
	Name    string         `json:"name"`
	Causes  []collisionDTO `json:"causes"`
}

type sharedGroupDTO struct {
	GroupID   domain.GroupID `json:"group_id"`
	Name      string         `json:"name"`
	Exclusive int            `json:"exclusive"`
	Ambiguous int            `json:"ambiguous"`
}

type sharedTableDTO struct {
	Fallback bool             `json:"fallback"`
	Size     int              `json:"size"`
	Dropped  int              `json:"dropped"`
	Bytes    int64            `json:"bytes"`
	Groups   []sharedGroupDTO `json:"groups"`
}

func toCollector(v service.CollectorView) collectorDTO {
	return collectorDTO{
		Ready: v.Ready, PollIntervalSec: int(v.PollInterval / time.Second),
		LastPollAt: ts(v.LastPollAt), LastSuccessAt: ts(v.LastSuccessAt), LastError: v.LastError,
		LastDurationMS: v.LastDurationMS, RouterNow: ts(v.RouterNow), Flows: v.Flows, NewFlows: v.NewFlows,
		QuerylogLines: v.QuerylogLines, QuerylogBytes: v.QuerylogBytes, SkippedBytes: v.SkippedBytes,
		ParseErrors: v.ParseErrors, UnresolvedIPs: v.UnresolvedIPs, AttributionSize: v.AttributionSize,
		PendingFlows: v.PendingFlows, BackfilledBytes: v.BackfilledBytes, PendingDropped: v.PendingDropped,
		Shared: toSharedTable(v), Collisions: toCollisions(v),
		Enforcement: routerApplyDTO{
			State: v.Enforcement.State, LastAttemptAt: ts(v.Enforcement.LastAttemptAt), LastSuccessAt: ts(v.Enforcement.LastSuccessAt),
			LastError: v.Enforcement.LastError, LANElements: v.Enforcement.LANElements, WGElements: v.Enforcement.WGElements,
			ActiveBlocks: v.ActiveBlocks, DroppedElements: v.DroppedElements, MinSightings: v.BlockMinSightings,
		},
	}
}

func toCollisions(v service.CollectorView) []collisionGroupDTO {
	out := []collisionGroupDTO{}
	for _, g := range v.Collisions {
		gd := collisionGroupDTO{GroupID: g.Group, Name: g.Name, Causes: []collisionDTO{}}
		for _, c := range g.Causes {
			gd.Causes = append(gd.Causes, collisionDTO{Domain: c.Domain, Kind: c.Kind, Addresses: c.Addresses, LastSeen: ts(c.LastSeen)})
		}
		out = append(out, gd)
	}
	return out
}

func toSharedTable(v service.CollectorView) sharedTableDTO {
	out := sharedTableDTO{Fallback: v.SharedFallback, Size: v.SharedSize, Dropped: v.SharedDropped, Bytes: v.SharedBytes, Groups: []sharedGroupDTO{}}
	for _, g := range v.SharedGroups {
		out.Groups = append(out.Groups, sharedGroupDTO{GroupID: g.Group, Name: g.Name, Exclusive: g.Exclusive, Ambiguous: g.Ambiguous})
	}
	return out
}
