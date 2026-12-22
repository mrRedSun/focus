package httpapi

import (
	"net/http"

	"github.com/mrRedSun/focus/internal/domain"
)

func (a *api) me(w http.ResponseWriter, r *http.Request) {
	id := identityFrom(r.Context())
	me, err := a.svc.Devices.WhoAmI(r.Context(), id.User, id.ClientIP)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toMe(me, a.tz, id.Admin))
}

func (a *api) listPeople(w http.ResponseWriter, r *http.Request) {
	people, err := a.svc.People.List(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]personDTO, len(people))
	for i, p := range people {
		out[i] = toPerson(p)
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) createPerson(w http.ResponseWriter, r *http.Request) {
	var in personInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	p, err := a.svc.People.Create(r.Context(), in.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toPerson(p))
}

func (a *api) listDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := a.svc.Devices.List(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]deviceListItemDTO, len(devices))
	for i, d := range devices {
		out[i] = toDeviceListItem(d)
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) updateDevice(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in deviceUpdateInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	d, err := a.svc.Devices.Update(r.Context(), domain.DeviceID(id), in.Label, in.PersonID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toDevice(d))
}

func (a *api) setDeviceIgnored(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in ignoreInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	d, err := a.svc.Devices.SetIgnored(r.Context(), domain.DeviceID(id), in.Ignored)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toDevice(d))
}

func (a *api) claimDevice(w http.ResponseWriter, r *http.Request) {
	var in claimInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	id := identityFrom(r.Context())
	d, err := a.svc.Devices.Claim(r.Context(), id.User, id.ClientIP, in.PersonID, in.Label)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toDevice(d))
}

func (a *api) listGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := a.svc.Groups.List(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]groupDTO, len(groups))
	for i, g := range groups {
		out[i] = toGroup(g)
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) getGroup(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	g, err := a.svc.Groups.Get(r.Context(), domain.GroupID(id))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toGroup(g))
}

func (a *api) createGroup(w http.ResponseWriter, r *http.Request) {
	g, ok := a.groupBody(w, r)
	if !ok {
		return
	}
	created, err := a.svc.Groups.Create(r.Context(), g)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toGroup(created))
}

func (a *api) updateGroup(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	g, ok := a.groupBody(w, r)
	if !ok {
		return
	}
	updated, err := a.svc.Groups.Update(r.Context(), domain.GroupID(id), g)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toGroup(updated))
}

func (a *api) groupBody(w http.ResponseWriter, r *http.Request) (domain.Group, bool) {
	var in groupInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return domain.Group{}, false
	}
	g, err := in.toDomain()
	if err != nil {
		writeError(w, r, err)
		return domain.Group{}, false
	}
	return g, true
}

func (a *api) today(w http.ResponseWriter, r *http.Request) {
	person, err := queryID(r, "person")
	if err != nil {
		writeError(w, r, err)
		return
	}
	t, err := a.svc.Dashboard.Today(r.Context(), domain.PersonID(person))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toToday(t))
}

func (a *api) history(w http.ResponseWriter, r *http.Request) {
	person, err := queryID(r, "person")
	if err != nil {
		writeError(w, r, err)
		return
	}
	q := r.URL.Query()
	h, err := a.svc.Dashboard.History(r.Context(), domain.PersonID(person), q.Get("from"), q.Get("to"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toHistory(h))
}

func (a *api) collector(w http.ResponseWriter, r *http.Request) {
	v, err := a.svc.Status.Collector(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toCollector(v))
}

func (a *api) unblock(w http.ResponseWriter, r *http.Request) {
	var in unblockInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	u, err := a.svc.Enforcement.Unblock(r.Context(), identityFrom(r.Context()).User, in.PersonID, in.GroupID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toUnblock(u))
}
