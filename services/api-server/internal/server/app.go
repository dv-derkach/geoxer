package server

import (
	"encoding/json"
	"math"
	"sort"
	"time"

	"geoxer/services/api-server/internal/geo"
)

// API мобильного приложения сотрудника (расширение контракта, префикс /api/app).
// Вход — тот же POST /api/auth/login с client: "app", дальше Authorization: Bearer.

func (s *Server) appShift(c *reqCtx, q querier) (*Org, *Shift) {
	o := s.getOrg(c, q, c.param("orgId"))
	if o == nil {
		fail(404, "org_not_found", "Организация не найдена")
	}
	m := s.membership(c, q, o.ID, c.user.ID)
	if m == nil {
		fail(403, "not_member", "Вы не состоите в этой организации")
	}
	sh := s.getShift(c, q, o.ID, c.param("shiftId"))
	if sh == nil || sh.UserID == nil || *sh.UserID != c.user.ID {
		fail(404, "not_found", "Смена не найдена")
	}
	return o, sh
}

func (s *Server) appShiftTx(c *reqCtx, fn func(t *Tx, o *Org, sh *Shift, e *env) any) any {
	o := s.getOrg(c, s.db, c.param("orgId"))
	if o == nil {
		fail(404, "org_not_found", "Организация не найдена")
	}
	var out any
	s.tx(c, o.ID, func(t *Tx) {
		o, sh := s.appShift(c, t)
		out = fn(t, o, sh, s.newEnv(c, t, o, c.now))
	})
	return out
}

// appShiftDto — смена для приложения: точки по порядку и линия маршрута по дорогам.
func (s *Server) appShiftDto(c *reqCtx, q querier, o *Org, sh *Shift) M {
	now := s.clock.Now()
	v := s.newView(c, q, o, now)
	start, end := v.endpoints(sh)
	rem := remaining(sh)
	sv := serving(sh)
	var pts []geo.LatLng
	if sh.Status == "active" {
		p, _ := v.workerStart(sh)
		pts = append(pts, p)
	} else if start.Kind == "base" {
		pts = append(pts, start.pos())
	}
	for _, x := range rem {
		if x != sv {
			pts = append(pts, x.Pos())
		}
	}
	if end.Kind == "base" && len(rem) > 0 {
		pts = append(pts, end.pos())
	}
	line := s.router.Polyline(pts)
	if line == nil {
		line = geo.Line{}
	}
	// Все заказы смены по порядку, в том числе отменённые: в приложении они
	// остаются зачёркнутыми и открываются только для чтения.
	stops := []M{}
	for _, x := range sh.Orders {
		comment := x.DoneComment
		if x.Status == "failed" {
			comment = x.FailComment
		}
		stops = append(stops, M{"orderId": x.ID, "number": x.Number, "seq": x.Seq, "address": x.Address, "addressExtra": x.AddressExtra,
			"lat": x.Lat, "lng": x.Lng, "windowFrom": fmtHMp(x.WindowFrom), "windowTo": fmtHMp(x.WindowTo), "exact": x.Exact,
			"serviceMin": x.ServiceMin, "comment": x.Comment, "status": x.Status, "eta": fmtHMp(x.ETA), "lateMin": roundMin(x.LateSec),
			"arrivedAt": iso(x.ArrivedAt), "completedAt": iso(x.CompletedAt), "failReason": x.FailReason, "resultComment": comment,
			"hasPhoto": x.DonePhoto != nil || x.FailPhoto != nil, "cancelReason": x.CancelReason, "cancelledAt": iso(x.CancelledAt)})
	}
	remM := 0.0
	if sh.RemainingM != nil {
		remM = *sh.RemainingM
	}
	// Длина и длительность маршрута для «6 заказов · 14,6 км · ~5 ч 05 мин».
	routeM := geo.LineMeters(line)
	durMin := 0
	if sh.EndETA != nil {
		from := sh.ShiftStart
		if sh.Status == "active" {
			from = v.nowSec(sh)
		}
		if *sh.EndETA > from {
			durMin = (*sh.EndETA - from) / 60
		}
	}
	endT := toTime(sh.Date, sh.ShiftEnd, o.Loc())
	autoCloseAt := endT.Add(time.Duration(o.Tracking.AutoCloseHours) * time.Hour)
	var routeVersion *string
	if sh.CalculatedAt != nil {
		routeVersion = iso(sh.CalculatedAt)
	}
	return M{"id": sh.ID, "orgId": o.ID, "orgName": o.Name, "number": sh.Number, "name": sh.Name, "date": sh.Date, "status": sh.Status,
		"shiftStart": fmtHM(sh.ShiftStart), "shiftEnd": fmtHM(sh.ShiftEnd), "start": epLabel(start), "end": epLabel(end),
		"startedAt": iso(sh.StartedAt), "endedAt": iso(sh.EndedAt), "autoClosed": sh.AutoClosed, "stale": sh.Stale, "stops": stops, "route": line,
		"routeM": int(math.Round(routeM)), "durationMin": durMin, "routeVersion": routeVersion,
		"remainingM": int(math.Round(remM)), "endEta": fmtHMp(sh.EndETA), "serverTime": isoT(now),
		"shiftEndAt": isoT(endT), "autoCloseAt": isoT(autoCloseAt),
		"org": M{"trackRetentionDays": o.Tracking.TrackRetentionDays, "autoCloseHours": o.Tracking.AutoCloseHours, "timezone": o.Timezone},
		"tracking": M{"intervalSec": 15, "minDistanceM": 0}}
}

// hAppShifts — мои смены (по умолчанию — на сегодня и вперёд, во всех организациях):
// «К выполнению» и «Идёт» (черновики сотруднику не видны) и завершённые сегодня.
// notices — смены, которые сервер закрыл сам за последние сутки (плашка на главном экране).
func (s *Server) hAppShifts(c *reqCtx) any {
	items := []M{}
	notices := []M{}
	for _, m := range s.myOrgs(c, s.db, c.user.ID) {
		if m["role"] != "employee" || m["status"] != "active" {
			continue
		}
		o := s.getOrg(c, s.db, m["id"].(string))
		if o == nil {
			continue
		}
		today := dateOf(c.now, o.Loc())
		from := c.query("date")
		if from == "" || !validDate(from) {
			from = today
		}
		e := s.newEnv(c, s.db, o, c.now)
		list := s.queryShifts(c, s.db, `org_id=$1 AND user_id=$2 AND ((date >= $3 AND status IN ('ready','active')) OR (date = $3 AND status = 'done') OR status = 'active')
			ORDER BY date, shift_start`, o.ID, c.user.ID, from)
		for _, sh := range list {
			stops, done := 0, 0
			for _, x := range liveStops(sh) {
				stops++
				if x.closed() {
					done++
				}
			}
			items = append(items, M{"id": sh.ID, "orgId": o.ID, "orgName": o.Name, "number": sh.Number, "name": sh.Name, "date": sh.Date,
				"status": sh.Status, "shiftStart": fmtHM(sh.ShiftStart), "shiftEnd": fmtHM(sh.ShiftEnd), "stops": stops, "closed": done,
				"timezone": o.Timezone, "today": today,
				"start": epLabel(e.endpoint(sh.StartBaseID)), "end": epLabel(e.endpoint(sh.EndBaseID))})
		}
		for _, sh := range s.queryShifts(c, s.db, `org_id=$1 AND user_id=$2 AND status='done' AND auto_closed AND ended_at > $3 ORDER BY ended_at DESC`,
			o.ID, c.user.ID, c.now.Add(-24*time.Hour)) {
			notices = append(notices, M{"kind": "autoclosed", "shiftId": sh.ID, "orgId": o.ID, "orgName": o.Name, "number": sh.Number,
				"date": sh.Date, "endedAt": iso(sh.EndedAt)})
		}
	}
	return M{"items": items, "notices": notices, "serverTime": isoT(c.now)}
}

func (s *Server) hAppShift(c *reqCtx) any {
	o, sh := s.appShift(c, s.db)
	return s.appShiftDto(c, s.db, o, sh)
}

func posIn(b obj) geo.LatLng {
	lat, ok1 := b.Num("lat")
	lng, ok2 := b.Num("lng")
	if !ok1 || !ok2 || math.Abs(lat) > 90 || math.Abs(lng) > 180 {
		fail(422, "validation", "Нужна позиция: lat, lng", field("lat"))
	}
	return geo.LatLng{Lat: lat, Lng: lng}
}

func timeIn(b obj, k string, now time.Time) time.Time {
	if v := b.Str(k); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil && !t.After(now.Add(time.Minute)) {
			return t
		}
	}
	return now
}

func (s *Server) hAppStart(c *reqCtx) any {
	return s.appShiftTx(c, func(t *Tx, o *Org, sh *Shift, e *env) any {
		if sh.Status == "active" {
			return s.appShiftDto(c, t, o, sh)
		}
		if sh.Status != "ready" {
			fail(409, "bad_status", "Смена не отправлена к выполнению")
		}
		if sh.Date != dateOf(c.now, o.Loc()) {
			fail(409, "not_today", "Смену можно начать только в её день")
		}
		var busy int
		must(t.QueryRow(c, `SELECT count(*) FROM shifts WHERE user_id=$1 AND status='active'`, c.user.ID).Scan(&busy))
		if busy > 0 {
			fail(409, "shift_active", "Сначала завершите идущую смену")
		}
		t.startShift(e, sh, posIn(c.body), timeIn(c.body, "at", c.now))
		return s.appShiftDto(c, t, o, sh)
	})
}

// hAppPoints — пачка точек пути (в том числе накопленных без сети).
func (s *Server) hAppPoints(c *reqCtx) any {
	var raw []struct {
		T   string  `json:"t"`
		Lat float64 `json:"lat"`
		Lng float64 `json:"lng"`
	}
	if v, ok := c.body["points"]; ok {
		if err := jsonUnmarshal(v, &raw); err != nil {
			fail(422, "validation", "Неверный формат точек", field("points"))
		}
	}
	var pts []TrackPoint
	for _, p := range raw {
		tm, err := time.Parse(time.RFC3339, p.T)
		if err != nil || tm.After(c.now.Add(time.Minute)) || math.Abs(p.Lat) > 90 || math.Abs(p.Lng) > 180 {
			continue
		}
		pts = append(pts, TrackPoint{T: tm, Lat: p.Lat, Lng: p.Lng})
	}
	sortPoints(pts)
	return s.appShiftTx(c, func(t *Tx, o *Org, sh *Shift, e *env) any {
		if sh.Status != "active" {
			fail(409, "bad_status", "Смена не идёт")
		}
		n := t.ingest(e, sh, pts)
		return M{"accepted": n, "shift": s.appShiftDto(c, t, o, sh)}
	})
}

func (s *Server) hAppComplete(c *reqCtx) any {
	return s.appShiftTx(c, func(t *Tx, o *Org, sh *Shift, e *env) any {
		if sh.Status != "active" {
			fail(409, "bad_status", "Смена не идёт")
		}
		var ord *Order
		for _, x := range sh.Orders {
			if x.ID == c.param("orderId") {
				ord = x
			}
		}
		if ord == nil {
			fail(404, "not_found", "Заказа нет в этой смене")
		}
		if !ord.open() {
			fail(409, "order_closed", "Заказ уже закрыт")
		}
		b := c.body
		done := b.Bool("done")
		reason := b.StrP("reason")
		if !done && (reason == nil || *reason == "") {
			fail(422, "validation", "Укажите причину", field("reason"))
		}
		comment, photo := b.StrP("comment"), b.StrP("photo")
		if comment != nil && *comment == "" {
			comment = nil
		}
		if photo != nil && !reImage.MatchString(*photo) {
			fail(422, "validation", "Фото — изображение PNG, JPEG или WebP", field("photo"))
		}
		t.completeOrder(e, sh, ord, done, reason, comment, photo, timeIn(b, "at", c.now))
		return s.appShiftDto(c, t, o, sh)
	})
}

func (s *Server) hAppRecalculate(c *reqCtx) any {
	return s.appShiftTx(c, func(t *Tx, o *Org, sh *Shift, e *env) any {
		if sh.Status != "active" {
			fail(409, "bad_status", "Смена не идёт")
		}
		if len(remaining(sh)) > 0 {
			t.calculate(e, sh, c.user, false)
		}
		return s.appShiftDto(c, t, o, sh)
	})
}

func (s *Server) hAppFinish(c *reqCtx) any {
	return s.appShiftTx(c, func(t *Tx, o *Org, sh *Shift, e *env) any {
		if sh.Status == "done" {
			return s.appShiftDto(c, t, o, sh)
		}
		if sh.Status != "active" {
			fail(409, "bad_status", "Смена не идёт")
		}
		t.finishShift(e, sh, timeIn(c.body, "at", c.now), false)
		return s.appShiftDto(c, t, o, sh)
	})
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

func sortPoints(p []TrackPoint) { sort.Slice(p, func(i, j int) bool { return p[i].T.Before(p[j].T) }) }
