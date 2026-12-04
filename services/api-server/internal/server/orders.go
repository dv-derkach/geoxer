package server

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- Геокодер ----------

func (s *Server) hGeocode(c *reqCtx) any {
	q := strings.TrimSpace(c.query("q"))
	if runes(q) < 2 {
		return M{"items": []any{}}
	}
	items, err := s.geo.Search(c, q, 5, s.geoNear(c))
	if err != nil {
		fail(503, "geocoder_unavailable", "Геокодер недоступен: адрес можно поставить точкой на карте")
	}
	return M{"items": items}
}

// geoNear — центр баз организаций пользователя: поиск адреса сначала рядом с ними.
func (s *Server) geoNear(c *reqCtx) *[2]float64 {
	var lat, lng *float64
	err := s.db.QueryRow(c, `SELECT avg(b.lat), avg(b.lng) FROM bases b
		JOIN memberships m ON m.org_id = b.org_id AND m.status = 'active'
		WHERE m.user_id = $1`, c.user.ID).Scan(&lat, &lng)
	if err != nil || lat == nil || lng == nil {
		return nil
	}
	return &[2]float64{*lat, *lng}
}

func (s *Server) hReverse(c *reqCtx) any {
	lat, err1 := strconv.ParseFloat(c.query("lat"), 64)
	lng, err2 := strconv.ParseFloat(c.query("lng"), 64)
	if err1 != nil || err2 != nil {
		fail(422, "validation", "Нужны lat и lng")
	}
	r, err := s.geo.Reverse(c, lat, lng)
	if err != nil {
		return M{"item": nil}
	}
	if r == nil {
		return M{"item": nil}
	}
	return M{"item": r}
}

// ---------- Заказы ----------

var orderStatuses = []string{"created", "assigned", "enroute", "done", "failed", "cancelled"}

func (v *view) orderDto(o *Order, sh *Shift, history []M) M {
	inWork := o.Status == "assigned" || o.Status == "enroute"
	var seq *int
	if o.Status == "assigned" || o.Status == "enroute" || o.Status == "done" || o.Status == "failed" {
		seq = o.Seq
	}
	var eta *string
	late := 0
	if inWork {
		eta = fmtHMp(o.ETA)
		late = roundMin(o.LateSec)
	}
	var shiftBrief any
	if sh != nil {
		shiftBrief = v.shiftBrief(sh)
	}
	out := M{
		"id": o.ID, "number": o.Number, "date": o.Date, "address": o.Address, "addressExtra": o.AddressExtra, "point": o.Point, "lat": o.Lat, "lng": o.Lng,
		"windowFrom": fmtHMp(o.WindowFrom), "windowTo": fmtHMp(o.WindowTo), "exact": o.Exact, "serviceMin": o.ServiceMin, "comment": o.Comment,
		"status": o.Status, "shift": shiftBrief, "seq": seq, "inRoute": sh != nil && o.InRoute,
		"plannedArrival": fmtHMp(o.PlannedArrival), "eta": eta, "lateMin": late,
		"arrivedAt": iso(o.ArrivedAt), "completedAt": iso(o.CompletedAt),
		"failReason": o.FailReason, "failComment": o.FailComment, "failPhoto": o.FailPhoto,
		"doneComment": o.DoneComment, "donePhoto": o.DonePhoto,
		"cancelReason": o.CancelReason, "cancelledAt": iso(o.CancelledAt), "cancelledBy": o.CancelledBy, "createdAt": isoT(o.CreatedAt),
	}
	if history != nil {
		out["history"] = history
	}
	return out
}

func (s *Server) history(c context.Context, q querier, orderID string) []M {
	rows, err := q.Query(c, `SELECT at, title, subtitle, kind FROM order_history WHERE order_id=$1 ORDER BY at, id`, orderID)
	must(err)
	defer rows.Close()
	out := []M{}
	for rows.Next() {
		var at time.Time
		var title, sub, kind string
		must(rows.Scan(&at, &title, &sub, &kind))
		out = append(out, M{"at": isoT(at), "title": title, "subtitle": sub, "kind": kind})
	}
	return out
}

func (s *Server) dateParam(c *reqCtx, o *Org) string {
	d := c.query("date")
	if d == "" {
		d = dateOf(c.now, o.Loc())
	}
	if !validDate(d) {
		fail(422, "validation", "Дата в формате ГГГГ-ММ-ДД", field("date"))
	}
	return d
}

func (s *Server) shiftsByID(c context.Context, q querier, orgID string, orders []*Order) map[string]*Shift {
	ids := map[string]bool{}
	var list []string
	for _, o := range orders {
		if o.ShiftID != nil && !ids[*o.ShiftID] {
			ids[*o.ShiftID] = true
			list = append(list, *o.ShiftID)
		}
	}
	out := map[string]*Shift{}
	if len(list) == 0 {
		return out
	}
	for _, sh := range s.queryShifts(c, q, `org_id=$1 AND id = ANY($2)`, orgID, list) {
		out[sh.ID] = sh
	}
	return out
}

func (s *Server) hOrders(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "")
	date := s.dateParam(c, a.o)
	allDays := c.query("allDays") == "true"
	q := strings.TrimSpace(strings.ToLower(c.query("q")))
	q = strings.TrimSpace(strings.TrimPrefix(q, "№"))
	var items []*Order
	if allDays {
		items = s.queryOrders(c, s.db, `org_id=$1`, a.o.ID)
	} else {
		items = s.queryOrders(c, s.db, `org_id=$1 AND date=$2`, a.o.ID, date)
	}
	counts := M{"all": len(items)}
	for _, st := range orderStatuses {
		n := 0
		for _, o := range items {
			if o.Status == st {
				n++
			}
		}
		counts[st] = n
	}
	filtered := items[:0:0]
	statusF := map[string]bool{}
	if st := c.query("status"); st != "" {
		for _, x := range strings.Split(st, ",") {
			statusF[x] = true
		}
	}
	shiftF := c.query("shift")
	for _, o := range items {
		if q != "" {
			hay := strings.ToLower(o.Address + " " + deref(o.AddressExtra))
			num := strings.TrimLeft(q, "0")
			if !strings.Contains(hay, q) && strconv.Itoa(o.Number) != num && pad2(o.Number) != q {
				continue
			}
		}
		if len(statusF) > 0 && !statusF[o.Status] {
			continue
		}
		if shiftF == "none" && o.ShiftID != nil {
			continue
		}
		if shiftF != "" && shiftF != "none" && (o.ShiftID == nil || *o.ShiftID != shiftF) {
			continue
		}
		filtered = append(filtered, o)
	}
	shifts := s.shiftsByID(c, s.db, a.o.ID, filtered)
	num := func(o *Order) int {
		if o.ShiftID != nil {
			if sh := shifts[*o.ShiftID]; sh != nil {
				return sh.Number
			}
		}
		return 0
	}
	grp := func(o *Order) int {
		switch {
		case o.Status == "created":
			return 0
		case o.ShiftID != nil:
			return 1
		}
		return 2
	}
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	seqOr := func(o *Order) int {
		if o.Seq != nil {
			return *o.Seq
		}
		return 99
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		x, y := filtered[i], filtered[j]
		if x.Date != y.Date {
			return x.Date > y.Date
		}
		if grp(x) != grp(y) {
			return grp(x) < grp(y)
		}
		if num(x) != num(y) {
			return num(x) < num(y)
		}
		if cx, cy := b2i(x.Status == "cancelled"), b2i(y.Status == "cancelled"); cx != cy {
			return cx < cy
		}
		if seqOr(x) != seqOr(y) {
			return seqOr(x) < seqOr(y)
		}
		return x.Number < y.Number
	})
	v := s.newView(c, s.db, a.o, c.now)
	out := []M{}
	for _, o := range filtered {
		var sh *Shift
		if o.ShiftID != nil {
			sh = shifts[*o.ShiftID]
		}
		out = append(out, v.orderDto(o, sh, nil))
	}
	return M{"date": date, "counts": counts, "items": out}
}

func (s *Server) orderFull(c *reqCtx, q querier, o *Org, ord *Order) M {
	v := s.newView(c, q, o, c.now)
	var sh *Shift
	if ord.ShiftID != nil {
		sh = s.getShift(c, q, o.ID, *ord.ShiftID)
	}
	return v.orderDto(ord, sh, s.history(c, q, ord.ID))
}

func (s *Server) hOrder(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "")
	ord := s.getOrder(c, s.db, a.o.ID, c.param("orderId"))
	if ord == nil {
		fail(404, "not_found", "Заказ не найден")
	}
	return s.orderFull(c, s.db, a.o, ord)
}

// orderIn — разбор полей заказа поверх текущих значений o.
func orderIn(b obj, o *Order) {
	if b.Has("date") {
		d := b.Str("date")
		if !validDate(d) {
			fail(422, "validation", "Неверная дата", field("date"))
		}
		o.Date = d
	}
	if b.Has("lat") || b.Has("lng") {
		lat, ok1 := b.Num("lat")
		lng, ok2 := b.Num("lng")
		if !ok1 || !ok2 {
			fail(422, "validation", "Выберите адрес из подсказок или поставьте точку на карте", field("address"))
		}
		o.Lat, o.Lng = lat, lng
	}
	if b.Has("point") {
		o.Point = b.Bool("point")
	}
	if b.Has("address") {
		o.Address = strings.TrimSpace(b.Str("address"))
		if o.Address == "" {
			o.Address = "Точка на карте"
		}
	}
	if b.Has("addressExtra") {
		o.AddressExtra = strp(b.Str("addressExtra"))
	}
	if b.Has("comment") {
		o.Comment = strp(b.Str("comment"))
	}
	if b.Has("serviceMin") {
		n, ok := b.Num("serviceMin")
		if !ok || n != math.Trunc(n) || n < 0 || n > 240 {
			fail(422, "validation", "От 0 до 240 минут", field("serviceMin"))
		}
		o.ServiceMin = int(n)
	}
	if b.Has("windowFrom") || b.Has("windowTo") || b.Has("exact") {
		exact := o.Exact
		if b.Has("exact") {
			exact = b.Bool("exact")
		}
		fromS := deref(fmtHMp(o.WindowFrom))
		if b.Has("windowFrom") {
			fromS = b.Str("windowFrom")
		}
		f, err := parseHM(fromS)
		if err != nil {
			fail(422, "validation", "Время в формате ЧЧ:ММ", field("windowFrom"))
		}
		t := f
		if !exact {
			toS := deref(fmtHMp(o.WindowTo))
			if b.Has("windowTo") {
				toS = b.Str("windowTo")
			}
			if t, err = parseHM(toS); err != nil {
				fail(422, "validation", "Время в формате ЧЧ:ММ", field("windowTo"))
			}
		}
		if (f == nil) != (t == nil) {
			fl := "windowTo"
			if f == nil {
				fl = "windowFrom"
			}
			fail(422, "validation", "Укажите и начало, и конец окна", field(fl))
		}
		if f != nil && *t < *f {
			fail(422, "validation", "Конец окна раньше начала", field("windowTo"))
		}
		o.WindowFrom, o.WindowTo = f, t
		o.Exact = exact && f != nil
	}
}

func windowLabel(f, t *int) string {
	if f == nil {
		return "без окна"
	}
	return fmtHM(*f) + "–" + fmtHM(*t)
}

// attachOrder — заказ в смену того же дня: встаёт в конец, маршрут устаревает.
func (t *Tx) attachOrder(e *env, ord *Order, sh *Shift, who *User) {
	if sh.Date != ord.Date {
		fail(409, "date_mismatch", fmt.Sprintf("Смена № %d на другой день", sh.Number))
	}
	if sh.Status != "draft" && sh.Status != "ready" && sh.Status != "active" {
		fail(409, "shift_closed", "Смена завершена или отменена")
	}
	if ord.Status != "created" && !ord.open() {
		fail(409, "order_closed", "Заказ № "+pad2(ord.Number)+" уже закрыт")
	}
	if ord.ShiftID != nil && *ord.ShiftID == sh.ID {
		return
	}
	if ord.ShiftID != nil {
		if prev := t.s.getShift(e.c, t, e.org.ID, *ord.ShiftID); prev != nil {
			t.detachOrder(e, ord, prev, who, false)
		}
	}
	pos := 1
	for _, o := range sh.Orders {
		if o.SeqPos != nil && *o.SeqPos >= pos {
			pos = *o.SeqPos + 1
		}
	}
	ord.ShiftID = &sh.ID
	ord.Status = "assigned"
	ord.SeqPos = ptr(pos)
	ord.InRoute = false
	ord.Seq, ord.ETA, ord.PlannedArrival, ord.LateSec, ord.ArrivedAt = nil, nil, nil, 0, nil
	sh.Orders = append(sh.Orders, ord)
	markStale(sh, "Добавлен заказ № "+pad2(ord.Number))
	e.computeEta(sh, false)
	sub := who.Name
	if u := t.userName(e.c, sh.UserID); u != "" {
		sub += " · " + u
	}
	t.s.addHistory(e.c, t, ord.ID, e.now, fmt.Sprintf("Добавлен в смену № %d", sh.Number), sub, "assigned")
	t.s.saveShift(e.c, t, sh)
	t.emit(e.org.ID, "route_updated", M{"shiftId": sh.ID})
}

// detachOrder — заказ из смены в «Без смены».
func (t *Tx) detachOrder(e *env, ord *Order, sh *Shift, who *User, withHistory bool) {
	if sv := serving(sh); sv != nil && sv.ID == ord.ID {
		fail(409, "order_in_service", "Сотрудник уже на этой точке")
	}
	ord.ShiftID = nil
	ord.Status = "created"
	ord.SeqPos, ord.Seq, ord.ETA, ord.PlannedArrival, ord.LateSec, ord.InRoute, ord.ArrivedAt = nil, nil, nil, nil, 0, false, nil
	kept := sh.Orders[:0:0]
	for _, o := range sh.Orders {
		if o.ID != ord.ID {
			kept = append(kept, o)
		}
	}
	sh.Orders = kept
	if sh.Status != "done" {
		e.computeEta(sh, false)
	}
	if withHistory {
		t.s.addHistory(e.c, t, ord.ID, e.now, fmt.Sprintf("Убран из смены № %d", sh.Number), who.Name, "info")
	}
	t.s.saveOrder(e.c, t, ord)
	t.s.saveShift(e.c, t, sh)
	t.emit(e.org.ID, "route_updated", M{"shiftId": sh.ID})
}

func (s *Server) shiftOf(c context.Context, q querier, orgID string, id *string, fieldName string) *Shift {
	if id == nil {
		return nil
	}
	sh := s.getShift(c, q, orgID, *id)
	if sh == nil {
		fail(422, "validation", "Смена не найдена", field(fieldName))
	}
	return sh
}

func (s *Server) hOrderCreate(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "dispatch")
	var out M
	s.tx(c, a.o.ID, func(t *Tx) {
		b := c.body
		ord := &Order{ID: newID("ord"), OrgID: a.o.ID, Date: a.today, ServiceMin: a.o.Tracking.DefaultServiceMin, Status: "created",
			CreatedAt: c.now, CreatedBy: &c.user.ID, Address: "Точка на карте"}
		ord.Lat, ord.Lng = math.NaN(), math.NaN()
		orderIn(b, ord)
		if math.IsNaN(ord.Lat) {
			fail(422, "validation", "Выберите адрес из подсказок или поставьте точку на карте", field("address"))
		}
		ord.Number = s.nextOrderNumber(c, t, a.o.ID, ord.Date)
		s.insertOrder(c, t, ord)
		s.addHistory(c, t, ord.ID, c.now, "Создан", c.user.Name+", "+roleLabel[a.m.Role], "created")
		if src := b.Str("repeatOf"); src != "" {
			if so := s.getOrder(c, t, a.o.ID, src); so != nil {
				s.addHistory(c, t, ord.ID, c.now, "Повтор заказа № "+pad2(so.Number)+" от "+ruDate(so.Date), c.user.Name, "info")
			}
		}
		if id := b.StrP("shiftId"); id != nil && *id != "" {
			sh := s.shiftOf(c, t, a.o.ID, id, "shiftId")
			e := s.newEnv(c, t, a.o, c.now)
			t.attachOrder(e, ord, sh, c.user)
		}
		t.emit(a.o.ID, "changed", M{"scope": "orders"})
		out = s.orderFull(c, t, a.o, ord)
	})
	c.status = 201
	return out
}

func (s *Server) hOrderPatch(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "dispatch")
	var out M
	s.tx(c, a.o.ID, func(t *Tx) {
		ord := s.getOrder(c, t, a.o.ID, c.param("orderId"))
		if ord == nil {
			fail(404, "not_found", "Заказ не найден")
		}
		if ord.closed() {
			fail(409, "order_closed", "Заказ закрыт, его нельзя изменить")
		}
		e := s.newEnv(c, t, a.o, c.now)
		b := c.body
		beforeFrom, beforeTo, beforeAddr := ord.WindowFrom, ord.WindowTo, ord.Address
		oldDate := ord.Date
		orderIn(b, ord)
		if ord.Date != oldDate && ord.ShiftID != nil && !b.Has("shiftId") {
			sh := s.getShift(c, t, a.o.ID, *ord.ShiftID)
			t.detachOrder(e, ord, sh, c.user, true)
		}
		var changes []string
		if !eqIntP(beforeFrom, ord.WindowFrom) || !eqIntP(beforeTo, ord.WindowTo) {
			changes = append(changes, "Окно изменено: было "+windowLabel(beforeFrom, beforeTo))
		}
		if beforeAddr != ord.Address {
			changes = append(changes, "Адрес изменён: было "+beforeAddr)
		}
		if b.Has("shiftId") {
			want := b.StrP("shiftId")
			if want != nil && *want == "" {
				want = nil
			}
			cur := ord.ShiftID
			if !eqStrP(want, cur) {
				if want != nil {
					t.attachOrder(e, ord, s.shiftOf(c, t, a.o.ID, want, "shiftId"), c.user)
				} else if cur != nil {
					t.detachOrder(e, ord, s.getShift(c, t, a.o.ID, *cur), c.user, true)
				}
			}
		}
		s.saveOrder(c, t, ord)
		if len(changes) > 0 {
			// Окно или адрес поменялись: порядок не трогаем, маршрут помечаем устаревшим.
			sub := c.user.Name
			if ord.ShiftID != nil {
				sh := s.getShift(c, t, a.o.ID, *ord.ShiftID)
				sub += fmt.Sprintf(" · смена № %d", sh.Number)
				if sh.Status != "done" {
					markStale(sh, "Изменён заказ № "+pad2(ord.Number))
					e.computeEta(sh, false)
					s.saveShift(c, t, sh)
					t.emit(a.o.ID, "route_updated", M{"shiftId": sh.ID})
				}
			}
			for _, ch := range changes {
				s.addHistory(c, t, ord.ID, c.now, ch, sub, "info")
			}
		}
		t.emit(a.o.ID, "changed", M{"scope": "orders"})
		out = s.orderFull(c, t, a.o, s.getOrder(c, t, a.o.ID, ord.ID))
	})
	return out
}

func eqIntP(a, b *int) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

func eqStrP(a, b *string) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

func (s *Server) hOrderCancel(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "dispatch")
	var out M
	s.tx(c, a.o.ID, func(t *Tx) {
		ord := s.getOrder(c, t, a.o.ID, c.param("orderId"))
		if ord == nil {
			fail(404, "not_found", "Заказ не найден")
		}
		if ord.closed() {
			fail(409, "order_closed", "Заказ уже закрыт")
		}
		reason := strp(c.body.Str("reason"))
		var sh *Shift
		if ord.ShiftID != nil {
			sh = s.getShift(c, t, a.o.ID, *ord.ShiftID)
			for _, o := range sh.Orders {
				if o.ID == ord.ID {
					ord = o
				}
			}
			if sv := serving(sh); sv != nil && sv.ID == ord.ID {
				fail(409, "order_in_service", "Сотрудник уже на этой точке")
			}
		}
		ord.Status = "cancelled"
		ord.CancelReason = reason
		ord.CancelledAt = ptr(c.now)
		ord.CancelledBy = ptr(c.user.Name)
		ord.ETA, ord.LateSec = nil, 0
		sub := c.user.Name
		if reason != nil {
			sub += " · " + *reason
		}
		s.addHistory(c, t, ord.ID, c.now, "Отменён", sub, "cancel")
		if sh != nil {
			// Заказ остаётся в смене зачёркнутым; остальные точки идут в прежнем порядке.
			if sh.Status != "done" {
				s.newEnv(c, t, a.o, c.now).computeEta(sh, false)
			}
			s.saveShift(c, t, sh)
			t.emit(a.o.ID, "route_updated", M{"shiftId": sh.ID})
		} else {
			s.saveOrder(c, t, ord)
		}
		t.emit(a.o.ID, "changed", M{"scope": "orders"})
		out = s.orderFull(c, t, a.o, ord)
	})
	return out
}
