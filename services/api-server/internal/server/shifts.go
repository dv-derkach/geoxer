package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"geoxer/services/api-server/internal/geo"
)

var shiftStatuses = []string{"draft", "ready", "active", "done", "cancelled"}
var statusLabel = map[string]string{"draft": "Черновик", "ready": "К выполнению", "active": "Идёт", "done": "Завершена", "cancelled": "Отменена"}

// traveled — пройденный путь смен, м (PostGIS: длина линии по точкам пути).
func (s *Server) traveled(c context.Context, q querier, ids []string) map[string]float64 {
	out := map[string]float64{}
	if len(ids) == 0 {
		return out
	}
	rows, err := q.Query(c, `SELECT shift_id, coalesce(ST_Length(ST_MakeLine(geom::geometry ORDER BY t)::geography), 0)
		FROM track_points WHERE shift_id = ANY($1) GROUP BY shift_id`, ids)
	must(err)
	defer rows.Close()
	for rows.Next() {
		var id string
		var m float64
		must(rows.Scan(&id, &m))
		out[id] = m
	}
	return out
}

// openDeviations — текущие (незакрытые) отклонения смен.
func (s *Server) openDeviations(c context.Context, q querier, ids []string) map[string]*deviation {
	out := map[string]*deviation{}
	if len(ids) == 0 {
		return out
	}
	rows, err := q.Query(c, `SELECT DISTINCT ON (shift_id) shift_id, id, from_t, max_m FROM deviations WHERE shift_id = ANY($1) AND to_t IS NULL ORDER BY shift_id, from_t DESC`, ids)
	must(err)
	defer rows.Close()
	for rows.Next() {
		var sid string
		d := &deviation{}
		must(rows.Scan(&sid, &d.ID, &d.From, &d.MaxM))
		out[sid] = d
	}
	return out
}

func shiftIDs(list []*Shift) []string {
	ids := make([]string, len(list))
	for i, sh := range list {
		ids[i] = sh.ID
	}
	return ids
}

func (s *Server) hShifts(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "")
	date := s.dateParam(c, a.o)
	list := s.queryShifts(c, s.db, `org_id=$1 AND date=$2 ORDER BY number`, a.o.ID, date)
	v := s.newView(c, s.db, a.o, c.now)
	v.preloadUsers(list)
	ids := shiftIDs(list)
	tr := s.traveled(c, s.db, ids)
	devs := s.openDeviations(c, s.db, ids)
	all := []M{}
	counts := M{"all": len(list)}
	kp := map[string]int{}
	for _, sh := range list {
		all = append(all, v.shiftListItem(sh, tr[sh.ID], devs[sh.ID]))
		kp[sh.Status]++
	}
	for _, st := range shiftStatuses {
		counts[st] = kp[st]
	}
	day := s.queryOrders(c, s.db, `org_id=$1 AND date=$2 AND status <> 'cancelled'`, a.o.ID, date)
	done, without, lateF, lateS := 0, 0, 0, 0
	for _, o := range day {
		if o.Status == "done" {
			done++
		}
		if o.ShiftID == nil && o.Status == "created" {
			without++
		}
	}
	for _, sh := range list {
		if n := lateCount(sh); n > 0 {
			lateF += n
			lateS++
		}
	}
	kpis := M{"shifts": len(list) - kp["cancelled"], "draft": kp["draft"], "ready": kp["ready"], "active": kp["active"], "done": kp["done"],
		"ordersDone": done, "ordersTotal": len(day), "withoutShift": without, "lateForecast": lateF, "lateShifts": lateS}
	items := []M{}
	q := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(c.query("q")), "№"))
	statusF := c.query("status")
	for i, it := range all {
		sh := list[i]
		if q != "" {
			emp := ""
			if u := v.user(sh.UserID); u != nil {
				emp = strings.ToLower(u.Name)
			}
			if fmt.Sprint(sh.Number) != q && !strings.Contains(strings.ToLower(deref(sh.Name)), q) && !strings.Contains(emp, q) {
				continue
			}
		}
		if statusF != "" && !contains(strings.Split(statusF, ","), sh.Status) {
			continue
		}
		items = append(items, it)
	}
	return M{"date": date, "counts": counts, "kpis": kpis, "items": items}
}

func contains(a []string, s string) bool {
	for _, x := range a {
		if x == s {
			return true
		}
	}
	return false
}

// shiftWorkIn — параметры смены (время, начало и конец) поверх base.
func (s *Server) shiftWorkIn(c context.Context, q querier, orgID string, b obj, base Work) Work {
	sub := obj{}
	for _, k := range []string{"shiftStart", "shiftEnd", "startBaseId", "endBaseId"} {
		if b.Has(k) {
			sub[k] = b[k]
		}
	}
	return s.workIn(c, q, orgID, sub, base)
}

func (s *Server) employeeOf(c context.Context, q querier, orgID, userID string) *Member {
	m := s.membership(c, q, orgID, userID)
	if m == nil || m.Role != "employee" {
		fail(422, "validation", "Сотрудник не найден", field("userId"))
	}
	return m
}

func overlaps(a, b *Shift) bool {
	return a.Date == b.Date && a.ShiftStart < b.ShiftEnd && b.ShiftStart < a.ShiftEnd
}

// checkOverlap — у сотрудника не должно быть двух пересекающихся по времени смен.
func (s *Server) checkOverlap(c context.Context, q querier, sh *Shift, userID, fieldName string) {
	others := s.queryShifts(c, q, `org_id=$1 AND user_id=$2 AND date=$3 AND status <> 'cancelled' AND id <> $4`, sh.OrgID, userID, sh.Date, sh.ID)
	for _, o := range others {
		if overlaps(o, sh) {
			u, _ := s.getUser(c, q, userID)
			fail(409, "shift_overlap", fmt.Sprintf("%s уже работает в смене № %d, %s–%s", u.Name, o.Number, fmtHM(o.ShiftStart), fmtHM(o.ShiftEnd)),
				M{"field": fieldName, "shiftId": o.ID})
		}
	}
}

func (s *Server) hShiftCreate(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "dispatch")
	var out M
	s.tx(c, a.o.ID, func(t *Tx) {
		b := c.body
		date := b.Str("date")
		if date == "" {
			date = a.today
		}
		if !validDate(date) {
			fail(422, "validation", "Неверная дата", field("date"))
		}
		if date < a.today {
			fail(422, "validation", "Смену на прошедший день создать нельзя", field("date"))
		}
		var m *Member
		if uid := b.StrP("userId"); uid != nil && *uid != "" {
			m = s.employeeOf(c, t, a.o.ID, *uid)
		}
		base := a.o.Defaults
		if m != nil {
			base = m.Work
		}
		w := s.shiftWorkIn(c, t, a.o.ID, b, base)
		sh := &Shift{ID: newID("sh"), OrgID: a.o.ID, Name: strp(b.Str("name")), Date: date, Status: "draft",
			ShiftStart: w.ShiftStart, ShiftEnd: w.ShiftEnd, StartBaseID: w.StartBaseID, EndBaseID: w.EndBaseID, CreatedAt: c.now, CreatedBy: &c.user.ID}
		if m != nil {
			sh.UserID = &m.UserID
			s.checkOverlap(c, t, sh, m.UserID, "userId")
		}
		must(t.QueryRow(c, `UPDATE orgs SET shift_counter = shift_counter + 1 WHERE id = $1 RETURNING shift_counter`, a.o.ID).Scan(&sh.Number))
		s.insertShift(c, t, sh)
		t.emit(a.o.ID, "changed", M{"scope": "routes"})
		out = s.shiftDetail(c, t, a.o, sh)
	})
	c.status = 201
	return out
}

func (s *Server) shiftFor(c *reqCtx, q querier, need string) (orgAccess, *Shift) {
	a := s.orgCtx(c, q, need)
	sh := s.getShift(c, q, a.o.ID, c.param("shiftId"))
	if sh == nil {
		fail(404, "not_found", "Смена не найдена")
	}
	return a, sh
}

type trackRow struct {
	t        time.Time
	lat, lng float64
}

func (s *Server) track(c context.Context, q querier, shiftID string) []trackRow {
	rows, err := q.Query(c, `SELECT t, lat, lng FROM track_points WHERE shift_id = $1 ORDER BY t`, shiftID)
	must(err)
	defer rows.Close()
	var out []trackRow
	for rows.Next() {
		var r trackRow
		must(rows.Scan(&r.t, &r.lat, &r.lng))
		out = append(out, r)
	}
	return out
}

// shiftDetail — страница смены: параметры, заказы, план по дорогам, путь, время прибытия.
func (s *Server) shiftDetail(c context.Context, q querier, o *Org, sh *Shift) M {
	now := s.clock.Now()
	v := s.newView(c, q, o, now)
	start, end := v.endpoints(sh)
	stops := liveStops(sh)
	rem := remaining(sh)
	sv := serving(sh)
	tr := s.track(c, q, sh.ID)
	traveled := s.traveled(c, q, []string{sh.ID})[sh.ID]
	devs := s.deviations(c, q, sh.ID)
	var open *deviation
	for _, d := range devs {
		if d.To == nil {
			open = d
		}
	}
	li := v.shiftListItem(sh, traveled, open)

	// Плановая линия по дорогам: от текущей позиции (или начала) через оставшиеся точки к концу.
	var planPts []geo.LatLng
	if sh.Status == "active" {
		p, _ := v.workerStart(sh)
		planPts = append(planPts, p)
	} else if start.Kind == "base" {
		planPts = append(planPts, start.pos())
	}
	for _, x := range rem {
		if x.InRoute && (sh.Status != "active" || x != sv) {
			planPts = append(planPts, x.Pos())
		}
	}
	if end.Kind == "base" && len(rem) > 0 {
		planPts = append(planPts, end.pos())
	}
	plan := s.router.Polyline(planPts)
	// План всего дня.
	var sp *geo.LatLng
	if sh.StartPos != nil {
		sp = sh.StartPos
	} else if start.Kind == "base" {
		sp = ptr(start.pos())
	}
	var fullPts []geo.LatLng
	if sp != nil {
		fullPts = append(fullPts, *sp)
	}
	var routed []*Order
	for _, x := range stops {
		if x.InRoute {
			routed = append(routed, x)
			fullPts = append(fullPts, x.Pos())
		}
	}
	if end.Kind == "base" && len(fullPts) > 0 {
		fullPts = append(fullPts, end.pos())
	}
	planFull := s.router.Polyline(fullPts)
	if plan == nil {
		plan = geo.Line{}
	}
	if planFull == nil {
		planFull = geo.Line{}
	}
	gaps := []M{}
	track := make([][3]float64, len(tr))
	for i, p := range tr {
		track[i] = [3]float64{float64(ms(p.t)), p.lat, p.lng}
		if i > 0 && p.t.Sub(tr[i-1].t) > 5*time.Minute {
			gaps = append(gaps, M{"from": isoT(tr[i-1].t), "to": isoT(p.t)})
		}
	}
	live := liveStatus(o, sh, now)
	if sh.Status == "active" && live == "offline" {
		gaps = append(gaps, M{"from": iso(sh.LastSeenAt), "to": nil})
	}
	lateN, lateMax := 0, 0
	for _, x := range rem {
		if x.LateSec > 60 {
			lateN++
			lateMax = max(lateMax, x.LateSec)
		}
	}
	var shiftMin, offlineMin any
	if sh.StartedAt != nil {
		endT := now
		if sh.EndedAt != nil {
			endT = *sh.EndedAt
		}
		shiftMin = int(math.Round(endT.Sub(*sh.StartedAt).Minutes()))
	}
	if live == "offline" {
		offlineMin = int(math.Round(now.Sub(*sh.LastSeenAt).Minutes()))
	}
	// План всего дня от начала смены (для показателей).
	var schStart geo.LatLng
	switch {
	case sp != nil:
		schStart = *sp
	case len(routed) > 0:
		schStart = routed[0].Pos()
	default:
		schStart, _ = v.workerStart(sh)
	}
	var endPos *geo.LatLng
	if end.Kind == "base" {
		endPos = ptr(end.pos())
	}
	sch := v.schedule(schStart, sh.ShiftStart, routed, endPos)
	var planEnd *string
	if len(routed) > 0 {
		planEnd = ptr(fmtHM(sch.endArrive))
	}
	remM := 0.0
	if sh.Status != "done" && sh.RemainingM != nil {
		remM = *sh.RemainingM
	}
	var profile any
	if sh.UserID != nil {
		if m := s.membership(c, q, o.ID, *sh.UserID); m != nil {
			profile = workDto(m.Work)
		}
	}
	var createdBy any
	if u := v.user(sh.CreatedBy); u != nil {
		createdBy = u.Name
	}
	var startPoint any
	if sh.StartPos != nil {
		startPoint = M{"lat": sh.StartPos.Lat, "lng": sh.StartPos.Lng, "at": iso(sh.StartedAt)}
	}
	stopsOut := []M{}
	firstRem := ""
	if len(rem) > 0 {
		firstRem = rem[0].ID
	}
	for _, x := range sh.Orders {
		inWork := x.open() && x.InRoute
		var eta *string
		late := 0
		if inWork {
			eta = fmtHMp(x.ETA)
			late = roundMin(x.LateSec)
		}
		stopsOut = append(stopsOut, M{
			"orderId": x.ID, "number": x.Number, "seq": x.Seq, "inRoute": x.InRoute, "address": x.Address, "addressExtra": x.AddressExtra,
			"lat": x.Lat, "lng": x.Lng, "windowFrom": fmtHMp(x.WindowFrom), "windowTo": fmtHMp(x.WindowTo), "exact": x.Exact, "status": x.Status,
			"comment": x.Comment, "plannedArrival": fmtHMp(x.PlannedArrival), "eta": eta, "lateMin": late, "completedAt": iso(x.CompletedAt),
			"failReason": x.FailReason, "isNext": x.ID == firstRem && sh.Status == "active", "atStop": sv != nil && sv.ID == x.ID,
		})
	}
	devOut := []M{}
	for _, d := range devs {
		devOut = append(devOut, M{"id": d.ID, "from": isoT(d.From), "to": iso(d.To), "maxM": int(math.Round(d.MaxM)), "path": nonNilPath(d.Path), "acknowledged": d.Ack})
	}
	loc := o.Loc()
	to := sh.ShiftEnd
	if sh.EndedAt != nil {
		to = max(to, secOf(*sh.EndedAt, loc))
	}
	var tlNow *string
	if sh.Date == dateOf(now, loc) {
		tlNow = ptr(fmtHM(secOf(now, loc)))
	}
	li["params"] = workDto(sh.work())
	li["profile"] = profile
	li["createdBy"] = createdBy
	li["cancelledAt"] = iso(sh.CancelledAt)
	li["endpoints"] = M{"start": epLabel(start), "end": epLabel(end)}
	li["startPoint"] = startPoint
	li["stops"] = stopsOut
	li["plan"] = plan
	li["planFull"] = planFull
	li["track"] = track
	li["gaps"] = gaps
	li["deviations"] = devOut
	li["stats"] = M{"traveledM": int(math.Round(traveled)), "remainingM": int(math.Round(remM)), "planM": int(math.Round(sch.meters)),
		"planMin": int(math.Round(float64(sch.endArrive-sh.ShiftStart) / 60)), "planEnd": planEnd, "lateCount": lateN, "lateMaxMin": roundMin(lateMax),
		"shiftMin": shiftMin, "offlineMin": offlineMin}
	li["timeline"] = M{"from": fmtHM(sh.ShiftStart), "to": fmtHM(to), "now": tlNow}
	return li
}

func nonNilPath(p [][2]float64) [][2]float64 {
	if p == nil {
		return [][2]float64{}
	}
	return p
}

func (s *Server) deviations(c context.Context, q querier, shiftID string) []*deviation {
	rows, err := q.Query(c, `SELECT id, from_t, to_t, max_m, path, ack FROM deviations WHERE shift_id=$1 ORDER BY from_t`, shiftID)
	must(err)
	defer rows.Close()
	var out []*deviation
	for rows.Next() {
		d := &deviation{}
		var path []byte
		must(rows.Scan(&d.ID, &d.From, &d.To, &d.MaxM, &path, &d.Ack))
		json.Unmarshal(path, &d.Path)
		out = append(out, d)
	}
	return out
}

func (s *Server) hShift(c *reqCtx) any {
	a, sh := s.shiftFor(c, s.db, "")
	return s.shiftDetail(c, s.db, a.o, sh)
}

func editable(sh *Shift) {
	if sh.Status == "done" {
		fail(409, "shift_finished", "Смена завершена, её нельзя изменить")
	}
	if sh.Status == "cancelled" {
		fail(409, "shift_cancelled", "Смена отменена, её нельзя изменить")
	}
}

func changedShift(t *Tx, orgID, shiftID string) {
	t.emit(orgID, "route_updated", M{"shiftId": shiftID})
	t.emit(orgID, "changed", M{"scope": "routes"})
}

// shiftTx — изменение одной смены: замок организации, транзакция, свежая смена.
func (s *Server) shiftTx(c *reqCtx, need string, fn func(t *Tx, a orgAccess, sh *Shift, e *env) any) any {
	a := s.orgCtx(c, s.db, need)
	var out any
	s.tx(c, a.o.ID, func(t *Tx) {
		sh := s.getShift(c, t, a.o.ID, c.param("shiftId"))
		if sh == nil {
			fail(404, "not_found", "Смена не найдена")
		}
		out = fn(t, a, sh, s.newEnv(c, t, a.o, c.now))
	})
	return out
}

func (s *Server) hShiftPatch(c *reqCtx) any {
	return s.shiftTx(c, "dispatch", func(t *Tx, a orgAccess, sh *Shift, e *env) any {
		editable(sh)
		b := c.body
		if b.Has("name") {
			sh.Name = strp(b.Str("name"))
		}
		if b.Has("date") && b.Str("date") != sh.Date {
			d := b.Str("date")
			if sh.Status == "active" {
				fail(409, "shift_started", "Смена уже идёт: дату не меняют")
			}
			if !validDate(d) || d < a.today {
				fail(422, "validation", "Неверная дата", field("date"))
			}
			if len(sh.Orders) > 0 {
				fail(409, "shift_has_orders", "В смене есть заказы на этот день. Уберите их, чтобы перенести смену", field("date"))
			}
			sh.Date = d
		}
		keys := []string{"shiftStart", "shiftEnd", "startBaseId", "endBaseId"}
		touched := false
		for _, k := range keys {
			touched = touched || b.Has(k)
		}
		if touched {
			old := sh.work()
			w := s.shiftWorkIn(c, t, a.o.ID, b, old)
			if sh.Status == "active" && !eqStrP(w.StartBaseID, sh.StartBaseID) {
				fail(409, "shift_started", "Смена уже идёт: начало маршрута не меняется", field("startBaseId"))
			}
			diff := w.ShiftStart != old.ShiftStart || w.ShiftEnd != old.ShiftEnd || !eqStrP(w.StartBaseID, old.StartBaseID) || !eqStrP(w.EndBaseID, old.EndBaseID)
			if sh.UserID != nil && (w.ShiftStart != old.ShiftStart || w.ShiftEnd != old.ShiftEnd) {
				probe := *sh
				probe.ShiftStart, probe.ShiftEnd = w.ShiftStart, w.ShiftEnd
				s.checkOverlap(c, t, &probe, *sh.UserID, "shiftStart")
			}
			sh.ShiftStart, sh.ShiftEnd, sh.StartBaseID, sh.EndBaseID = w.ShiftStart, w.ShiftEnd, w.StartBaseID, w.EndBaseID
			if diff {
				markStale(sh, "Изменены параметры смены")
				e.computeEta(sh, false)
			}
		}
		s.saveShift(c, t, sh)
		changedShift(t, a.o.ID, sh.ID)
		return s.shiftDetail(c, t, a.o, sh)
	})
}

func (s *Server) hShiftAssignee(c *reqCtx) any {
	return s.shiftTx(c, "dispatch", func(t *Tx, a orgAccess, sh *Shift, e *env) any {
		editable(sh)
		b := c.body
		uid := b.StrP("userId")
		if uid == nil || *uid == "" {
			if sh.Status == "active" {
				fail(409, "shift_started", "Смена уже идёт: исполнителя можно только сменить")
			}
			sh.UserID = nil
			if sh.Status == "ready" {
				sh.Status = "draft"
			}
			s.saveShift(c, t, sh)
			changedShift(t, a.o.ID, sh.ID)
			return s.shiftDetail(c, t, a.o, sh)
		}
		m := s.employeeOf(c, t, a.o.ID, *uid)
		w := sh.work()
		if b.Bool("applyProfile") {
			w = m.Work
			if sh.Status == "active" {
				w.StartBaseID = sh.StartBaseID
			}
		}
		probe := *sh
		probe.ShiftStart, probe.ShiftEnd = w.ShiftStart, w.ShiftEnd
		s.checkOverlap(c, t, &probe, m.UserID, "userId")
		prev := sh.UserID
		sh.UserID = &m.UserID
		if b.Bool("applyProfile") {
			old := sh.work()
			diff := w.ShiftStart != old.ShiftStart || w.ShiftEnd != old.ShiftEnd || !eqStrP(w.StartBaseID, old.StartBaseID) || !eqStrP(w.EndBaseID, old.EndBaseID)
			sh.ShiftStart, sh.ShiftEnd, sh.StartBaseID, sh.EndBaseID = w.ShiftStart, w.ShiftEnd, w.StartBaseID, w.EndBaseID
			if diff {
				markStale(sh, "Параметры взяты из профиля нового исполнителя")
				e.computeEta(sh, false)
			}
		}
		if !eqStrP(prev, sh.UserID) {
			name := t.userName(c, sh.UserID)
			for _, o := range sh.Orders {
				if o.open() {
					s.addHistory(c, t, o.ID, c.now, fmt.Sprintf("Исполнитель смены № %d: %s", sh.Number, name), c.user.Name, "assigned")
				}
			}
		}
		s.saveShift(c, t, sh)
		changedShift(t, a.o.ID, sh.ID)
		return s.shiftDetail(c, t, a.o, sh)
	})
}

func (s *Server) hShiftAssignees(c *reqCtx) any {
	a, sh := s.shiftFor(c, s.db, "dispatch")
	others := s.queryShifts(c, s.db, `org_id=$1 AND date=$2 AND status <> 'cancelled' AND id <> $3 AND user_id IS NOT NULL ORDER BY shift_start`, a.o.ID, sh.Date, sh.ID)
	type cand struct {
		m        M
		uid      string
		name     string
		conflict bool
	}
	var list []cand
	for _, m := range s.members(c, s.db, a.o.ID, true) {
		if m.Role != "employee" {
			continue
		}
		u, _ := s.getUser(c, s.db, m.UserID)
		mine := []M{}
		var conflict any
		for _, x := range others {
			if *x.UserID != m.UserID {
				continue
			}
			mine = append(mine, M{"id": x.ID, "number": x.Number, "from": fmtHM(x.ShiftStart), "to": fmtHM(x.ShiftEnd), "status": x.Status})
			if conflict == nil && overlaps(x, sh) {
				conflict = M{"id": x.ID, "number": x.Number, "from": fmtHM(x.ShiftStart), "to": fmtHM(x.ShiftEnd)}
			}
		}
		list = append(list, cand{uid: u.ID, name: u.Name, conflict: conflict != nil, m: M{"userId": u.ID, "name": u.Name, "initials": initials(u.Name),
			"photo": u.Photo, "work": workDto(m.Work), "shifts": mine, "conflict": conflict}})
	}
	cur := deref(sh.UserID)
	sort.SliceStable(list, func(i, j int) bool {
		x, y := list[i], list[j]
		if (x.uid == cur) != (y.uid == cur) {
			return x.uid == cur
		}
		if x.conflict != y.conflict {
			return !x.conflict
		}
		return x.name < y.name
	})
	items := []M{}
	for _, x := range list {
		items = append(items, x.m)
	}
	return M{"items": items}
}

func (s *Server) hShiftAddOrders(c *reqCtx) any {
	return s.shiftTx(c, "dispatch", func(t *Tx, a orgAccess, sh *Shift, e *env) any {
		editable(sh)
		ids := c.body.Strings("orderIds")
		if len(ids) == 0 {
			fail(422, "validation", "Выберите заказы", field("orderIds"))
		}
		var list []*Order
		for _, id := range ids {
			o := s.getOrder(c, t, a.o.ID, id)
			if o == nil {
				fail(422, "validation", "Заказ не найден", field("orderIds"))
			}
			list = append(list, o)
		}
		for _, o := range list {
			if o.Date != sh.Date {
				fail(409, "date_mismatch", "Заказ № "+pad2(o.Number)+" на другой день")
			}
			if o.Status != "created" && !o.open() {
				fail(409, "order_closed", "Заказ № "+pad2(o.Number)+" уже закрыт")
			}
		}
		for _, o := range list {
			t.attachOrder(e, o, sh, c.user)
		}
		t.emit(a.o.ID, "changed", M{"scope": "orders"})
		return s.shiftDetail(c, t, a.o, sh)
	})
}

func (s *Server) hShiftRemoveOrder(c *reqCtx) any {
	return s.shiftTx(c, "dispatch", func(t *Tx, a orgAccess, sh *Shift, e *env) any {
		editable(sh)
		var ord *Order
		for _, o := range sh.Orders {
			if o.ID == c.param("orderId") {
				ord = o
			}
		}
		if ord == nil {
			fail(404, "not_found", "Заказа нет в этой смене")
		}
		if !ord.open() {
			fail(409, "order_closed", "Закрытый заказ из смены не убирают")
		}
		t.detachOrder(e, ord, sh, c.user, true)
		t.emit(a.o.ID, "changed", M{"scope": "orders"})
		return s.shiftDetail(c, t, a.o, sh)
	})
}

// hShiftCalculate — оптимальный маршрут смены (идущей — от текущей точки);
// dryRun — только «было/станет», ничего не меняет.
func (s *Server) hShiftCalculate(c *reqCtx) any {
	dry := c.body.Bool("dryRun")
	need := "dispatch"
	if dry {
		need = ""
	}
	return s.shiftTx(c, need, func(t *Tx, a orgAccess, sh *Shift, e *env) any {
		editable(sh)
		if len(remaining(sh)) == 0 {
			fail(409, "no_orders", "В смене нет заказов для маршрута")
		}
		if sh.Status == "active" && liveStatus(a.o, sh, c.now) == "offline" {
			fail(409, "position_unknown", "Позиция сотрудника неизвестна")
		}
		return t.calculate(e, sh, c.user, dry)
	})
}

type before struct {
	eta  *int
	late int
	seq  *int
}

func (t *Tx) calculate(e *env, sh *Shift, who *User, dry bool) M {
	c := e.c
	beforeM := 0.0
	if sh.RemainingM != nil {
		beforeM = *sh.RemainingM
	}
	prev := map[string]before{}
	for _, o := range remaining(sh) {
		b := before{seq: o.Seq}
		if o.InRoute {
			b.eta, b.late = o.ETA, o.LateSec
		}
		prev[o.ID] = b
	}
	e.replan(sh, !dry)
	after := remaining(sh)
	rows := []M{}
	lateBefore, lateAfter := 0, 0
	for _, b := range prev {
		if b.late > 60 {
			lateBefore++
		}
	}
	for _, o := range after {
		b := prev[o.ID]
		if o.LateSec > 60 {
			lateAfter++
		}
		rows = append(rows, M{"orderId": o.ID, "number": o.Number, "address": o.Address, "windowFrom": fmtHMp(o.WindowFrom), "windowTo": fmtHMp(o.WindowTo),
			"exact": o.Exact, "seqBefore": b.seq, "seqAfter": o.Seq, "etaBefore": fmtHMp(b.eta), "etaAfter": fmtHMp(o.ETA), "isNew": b.eta == nil && b.seq == nil,
			"lateBeforeMin": roundMin(b.late), "lateAfterMin": roundMin(o.LateSec)})
	}
	afterM := 0.0
	if sh.RemainingM != nil {
		afterM = *sh.RemainingM
	}
	res := M{"remainingBeforeM": int(math.Round(beforeM)), "remainingAfterM": int(math.Round(afterM)), "lateBefore": lateBefore, "lateAfter": lateAfter,
		"positionAt": iso(sh.LastSeenAt), "rows": rows, "applied": !dry}
	if dry {
		// Ничего не сохраняем: транзакция только читала.
		return res
	}
	label := fmt.Sprintf("Рассчитан маршрут смены № %d", sh.Number)
	if sh.Status == "active" {
		label = "Маршрут смены пересчитан от текущей точки"
	}
	for _, o := range after {
		t.s.addHistory(c, t, o.ID, e.now, label, who.Name, "info")
	}
	t.s.saveShift(c, t, sh)
	changedShift(t, e.org.ID, sh.ID)
	t.emit(e.org.ID, "changed", M{"scope": "orders"})
	return res
}

func (s *Server) hShiftSend(c *reqCtx) any {
	return s.shiftTx(c, "dispatch", func(t *Tx, a orgAccess, sh *Shift, e *env) any {
		if sh.Status != "draft" {
			fail(409, "bad_status", "Смена уже в статусе «"+statusLabel[sh.Status]+"»")
		}
		if sh.UserID == nil {
			fail(409, "no_assignee", "Назначьте исполнителя, чтобы отправить смену к выполнению")
		}
		rem := remaining(sh)
		if len(rem) == 0 {
			fail(409, "no_orders", "Добавьте в смену хотя бы один заказ")
		}
		s.checkOverlap(c, t, sh, *sh.UserID, "userId")
		calc := sh.CalculatedAt == nil || sh.Stale
		for _, o := range rem {
			if !o.InRoute {
				calc = true
			}
		}
		if calc {
			e.replan(sh, true)
		}
		sh.Status = "ready"
		sh.SentAt = ptr(c.now)
		for _, o := range sh.Orders {
			if o.Status == "assigned" {
				s.addHistory(c, t, o.ID, c.now, fmt.Sprintf("Смена № %d отправлена к выполнению", sh.Number), c.user.Name, "info")
			}
		}
		s.saveShift(c, t, sh)
		changedShift(t, a.o.ID, sh.ID)
		out := s.shiftDetail(c, t, a.o, sh)
		out["autoCalculated"] = calc
		return out
	})
}

func (s *Server) hShiftReturn(c *reqCtx) any {
	return s.shiftTx(c, "dispatch", func(t *Tx, a orgAccess, sh *Shift, e *env) any {
		if sh.Status != "ready" {
			msg := "Вернуть в черновик можно только смену «К выполнению»"
			if sh.Status == "active" {
				msg = "Смена уже идёт: вернуть в черновик нельзя"
			}
			fail(409, "bad_status", msg)
		}
		sh.Status = "draft"
		sh.SentAt = nil
		s.saveShift(c, t, sh)
		changedShift(t, a.o.ID, sh.ID)
		return s.shiftDetail(c, t, a.o, sh)
	})
}

// hShiftCancel — отмена: заказы возвращаются в «Без смены», смена остаётся в списке отменённой.
func (s *Server) hShiftCancel(c *reqCtx) any {
	return s.shiftTx(c, "dispatch", func(t *Tx, a orgAccess, sh *Shift, e *env) any {
		if !openShift[sh.Status] {
			msg := "Смена уже закрыта"
			if sh.Status == "active" {
				msg = "Смена уже идёт: её завершает сотрудник"
			}
			fail(409, "bad_status", msg)
		}
		for _, o := range append([]*Order{}, sh.Orders...) {
			if o.open() {
				t.detachOrder(e, o, sh, c.user, true)
			}
		}
		sh.Status = "cancelled"
		sh.CancelledAt = ptr(c.now)
		s.saveShift(c, t, sh)
		t.emit(a.o.ID, "changed", M{"scope": "orders"})
		changedShift(t, a.o.ID, sh.ID)
		return s.shiftDetail(c, t, a.o, sh)
	})
}

func (s *Server) hShiftDelete(c *reqCtx) any {
	s.shiftTx(c, "dispatch", func(t *Tx, a orgAccess, sh *Shift, e *env) any {
		if sh.Status != "draft" {
			fail(409, "bad_status", "Удалить можно только черновик")
		}
		for _, o := range append([]*Order{}, sh.Orders...) {
			if o.open() {
				t.detachOrder(e, o, sh, c.user, true)
			}
		}
		_, err := t.Exec(c, `UPDATE orders SET shift_id = NULL WHERE shift_id = $1`, sh.ID)
		must(err)
		_, err = t.Exec(c, `DELETE FROM shifts WHERE id = $1`, sh.ID)
		must(err)
		t.emit(a.o.ID, "changed", M{"scope": "orders"})
		t.emit(a.o.ID, "changed", M{"scope": "routes"})
		return nil
	})
	c.status = 204
	return nil
}

func (s *Server) hDeviationAck(c *reqCtx) any {
	_, sh := s.shiftFor(c, s.db, "")
	tag, err := s.db.Exec(c, `UPDATE deviations SET ack = true WHERE id = $1 AND shift_id = $2`, c.param("devId"), sh.ID)
	must(err)
	if tag.RowsAffected() == 0 {
		fail(404, "not_found", "Отклонение не найдено")
	}
	c.status = 204
	return nil
}
