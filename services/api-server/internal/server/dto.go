package server

import (
	"context"
	"math"
	"strconv"
	"time"

	"geoxer/services/api-server/internal/geo"
)

// Представления данных в формате контракта openapi.yaml.

type M = map[string]any

// view — env + кэш пользователей для сборки ответов.
type view struct {
	*env
	q     querier
	users map[string]*User
}

func (s *Server) newView(c context.Context, q querier, o *Org, now time.Time) *view {
	return &view{env: s.newEnv(c, q, o, now), q: q, users: map[string]*User{}}
}

func (v *view) user(id *string) *User {
	if id == nil {
		return nil
	}
	if u, ok := v.users[*id]; ok {
		return u
	}
	u, err := v.s.getUser(v.c, v.q, *id)
	if err != nil {
		u = nil
	}
	v.users[*id] = u
	return u
}

// preloadUsers — пользователи смен одним запросом.
func (v *view) preloadUsers(shifts []*Shift) {
	var ids []string
	for _, sh := range shifts {
		if sh.UserID != nil {
			if _, ok := v.users[*sh.UserID]; !ok {
				ids = append(ids, *sh.UserID)
			}
		}
	}
	for id, u := range v.s.users(v.c, v.q, ids) {
		v.users[id] = u
	}
}

func orgDto(o *Org, role, status string) M {
	p := palette[o.Color%len(palette)]
	return M{"id": o.ID, "name": o.Name, "initials": initials(o.Name), "color": M{"bg": p[0], "fg": p[1]}, "logo": o.Logo, "role": role, "status": status}
}

func meDto(u *User) M {
	return M{"id": u.ID, "email": u.Email, "name": u.Name, "initials": initials(u.Name), "photo": u.Photo, "passwordChangedAt": isoT(u.PasswordChangedAt)}
}

func workDto(w Work) M {
	return M{"shiftStart": fmtHM(w.ShiftStart), "shiftEnd": fmtHM(w.ShiftEnd), "startBaseId": w.StartBaseID, "endBaseId": w.EndBaseID}
}

func cityCenter(o *Org) *geo.LatLng {
	if c := geoFindCity(o.City); c != nil {
		return &geo.LatLng{Lat: c.Lat, Lng: c.Lng}
	}
	return nil
}

func employeeBrief(u *User) any {
	if u == nil {
		return nil
	}
	return M{"id": u.ID, "name": u.Name, "email": u.Email, "initials": initials(u.Name), "photo": u.Photo}
}

func (v *view) shiftBrief(sh *Shift) any {
	if sh == nil {
		return nil
	}
	return M{"id": sh.ID, "number": sh.Number, "name": sh.Name, "status": sh.Status, "date": sh.Date, "employee": employeeBrief(v.user(sh.UserID))}
}

func epLabel(e Endpoint) M {
	if e.Kind == "base" {
		return M{"kind": "base", "baseId": e.BaseID, "label": "База " + itoa(e.Number), "name": e.Name, "address": e.Address, "lat": e.Lat, "lng": e.Lng}
	}
	return M{"kind": "free", "baseId": nil, "label": "Произвольное"}
}

func upcomingDto(o *Order) M {
	return M{"orderId": o.ID, "number": o.Number, "seq": o.Seq, "address": o.Address, "eta": fmtHMp(o.ETA), "windowFrom": fmtHMp(o.WindowFrom),
		"windowTo": fmtHMp(o.WindowTo), "exact": o.Exact, "lateMin": roundMin(o.LateSec)}
}

func roundMin(sec int) int { return int(math.Round(float64(sec) / 60)) }

// liveItem — смена в живом виде (карта, список смен, страница смены).
func (v *view) liveItem(sh *Shift, dev *deviation) M {
	stops := liveStops(sh)
	rem := remaining(sh)
	start, end := v.endpoints(sh)
	var next any
	upcoming := []M{}
	for i, o := range rem {
		if i == 0 {
			next = upcomingDto(o)
		}
		if i < 6 {
			upcoming = append(upcoming, upcomingDto(o))
		}
	}
	done, failed := 0, 0
	for _, o := range stops {
		switch o.Status {
		case "done":
			done++
		case "failed":
			failed++
		}
	}
	var position any
	if sh.Status == "active" && sh.Pos != nil {
		position = M{"lat": sh.Pos.Lat, "lng": sh.Pos.Lng, "at": iso(sh.LastSeenAt)}
	}
	var atStop *string
	if sv := serving(sh); sv != nil {
		atStop = iso(sv.ArrivedAt)
	}
	var devM any
	if dev != nil {
		devM = int(math.Round(dev.MaxM))
	}
	var endEta *string
	if sh.Status == "active" && end.Kind == "base" {
		endEta = fmtHMp(sh.EndETA)
	}
	return M{
		"shift": v.shiftBrief(sh), "shiftId": sh.ID, "number": sh.Number, "name": sh.Name, "shiftStatus": sh.Status, "stale": sh.Stale,
		"employee": employeeBrief(v.user(sh.UserID)), "shiftStart": fmtHM(sh.ShiftStart), "shiftEnd": fmtHM(sh.ShiftEnd),
		"status": liveStatus(v.org, sh, v.now), "startedAt": iso(sh.StartedAt), "endedAt": iso(sh.EndedAt),
		"position": position, "lastSeenAt": iso(sh.LastSeenAt), "atStopSince": atStop, "next": next, "upcoming": upcoming,
		"behindMin": roundMin(behindSec(sh)), "deviationM": devM, "done": done, "failed": failed, "total": len(stops),
		"start": epLabel(start), "end": epLabel(end), "endEta": endEta, "date": sh.Date, "serverOffsetMin": v.org.Offset(v.now),
	}
}

func routeState(sh *Shift) string {
	if len(liveStops(sh)) == 0 {
		return "empty"
	}
	if sh.CalculatedAt == nil {
		return "not_calculated"
	}
	if sh.Stale {
		return "stale"
	}
	return "ok"
}

func lateCount(sh *Shift) int {
	n := 0
	for _, o := range remaining(sh) {
		if o.LateSec > 60 {
			n++
		}
	}
	return n
}

// shiftListItem — строка раздела «Смены».
func (v *view) shiftListItem(sh *Shift, traveled float64, dev *deviation) M {
	li := v.liveItem(sh, dev)
	unrouted := 0
	for _, o := range liveStops(sh) {
		if !o.InRoute && o.open() {
			unrouted++
		}
	}
	li["id"] = sh.ID
	li["live"] = li["status"]
	li["status"] = sh.Status
	li["unrouted"] = unrouted
	li["routeState"] = routeState(sh)
	li["staleReason"] = sh.StaleReason
	li["calculatedAt"] = iso(sh.CalculatedAt)
	li["sentAt"] = iso(sh.SentAt)
	li["createdAt"] = isoT(sh.CreatedAt)
	li["traveledM"] = int(math.Round(traveled))
	li["lateCount"] = lateCount(sh)
	return li
}

func itoa(n int) string { return strconv.Itoa(n) }

func geoFindCity(name string) *geo.City { return geo.FindCity(name) }
