package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"geoxer/services/api-server/internal/geo"
	"geoxer/services/api-server/internal/optimize"
	"geoxer/services/api-server/internal/routing"
)

// Движок смен: время прибытия, расчёт маршрута, позиции от приложения,
// приход на точку, отклонения, завершение. Смена — отдельная сущность:
// оператор создаёт её на день, прикрепляет заказы, назначает исполнителя и
// отправляет «к выполнению»; параметры маршрута (время, начало и конец) хранятся в смене.

const (
	ArriveM = 40.0  // ближе — сотрудник пришёл на точку
	LeaveM  = 150.0 // дальше от точки без отметки — ушёл, не отметив
)

var openShift = map[string]bool{"draft": true, "ready": true}

// Endpoint — начало или конец маршрута: база или «Произвольное».
type Endpoint struct {
	Kind    string
	BaseID  *string
	Number  int
	Name    string
	Address string
	Lat     float64
	Lng     float64
}

func (e Endpoint) pos() geo.LatLng { return geo.LatLng{Lat: e.Lat, Lng: e.Lng} }

// env — то, что нужно движку о смене: организация, базы, часы.
type env struct {
	c     context.Context
	s     *Server
	org   *Org
	bases map[string]*Base
	now   time.Time
}

func (s *Server) newEnv(c context.Context, q querier, o *Org, now time.Time) *env {
	e := &env{c: c, s: s, org: o, bases: map[string]*Base{}, now: now}
	for _, b := range s.bases(c, q, o.ID) {
		e.bases[b.ID] = b
	}
	return e
}

func (e *env) endpoint(baseID *string) Endpoint {
	if baseID == nil {
		return Endpoint{Kind: "free"}
	}
	b, ok := e.bases[*baseID]
	if !ok {
		return Endpoint{Kind: "free"}
	}
	return Endpoint{Kind: "base", BaseID: &b.ID, Number: b.Number, Name: b.Name, Address: b.Address, Lat: b.Lat, Lng: b.Lng}
}

func (e *env) endpoints(sh *Shift) (Endpoint, Endpoint) {
	return e.endpoint(sh.StartBaseID), e.endpoint(sh.EndBaseID)
}

func remaining(sh *Shift) []*Order {
	var out []*Order
	for _, o := range sh.Orders {
		if o.open() {
			out = append(out, o)
		}
	}
	return out
}

func liveStops(sh *Shift) []*Order {
	var out []*Order
	for _, o := range sh.Orders {
		if o.Status != "cancelled" {
			out = append(out, o)
		}
	}
	return out
}

// serving — заказ, на точке которого сотрудник сейчас (пришёл, но не отметил).
func serving(sh *Shift) *Order {
	if sh.Status != "active" {
		return nil
	}
	for _, o := range sh.Orders {
		if o.open() && o.ArrivedAt != nil {
			return o
		}
	}
	return nil
}

func (e *env) nowSec(sh *Shift) int {
	loc := e.org.Loc()
	today := dateOf(e.now, loc)
	switch {
	case sh.Date == today:
		return secOf(e.now, loc)
	case sh.Date < today:
		return 24 * 3600
	}
	return 0
}

// workerStart — откуда и когда считать оставшийся маршрут.
func (e *env) workerStart(sh *Shift) (geo.LatLng, int) {
	nowSec := e.nowSec(sh)
	if sh.Status == "active" {
		if sv := serving(sh); sv != nil {
			t := secOf(*sv.ArrivedAt, e.org.Loc()) + sv.ServiceMin*60
			return sv.Pos(), max(nowSec, t)
		}
		switch {
		case sh.Pos != nil:
			return *sh.Pos, nowSec
		case sh.StartPos != nil:
			return *sh.StartPos, nowSec
		}
	}
	start, _ := e.endpoints(sh)
	t := max(sh.ShiftStart, nowSec)
	if start.Kind == "base" {
		return start.pos(), t
	}
	if rem := remaining(sh); len(rem) > 0 {
		return rem[0].Pos(), t
	}
	if c := cityCenter(e.org); c != nil {
		return *c, t
	}
	return geo.LatLng{}, t
}

// visit — расписание точки.
type visit struct {
	arrive int
	late   int
}

type schedResult struct {
	items     map[string]visit
	endArrive int
	meters    float64
}

// schedule — проход по точкам в заданном порядке: приход (не раньше начала окна),
// опоздание к концу окна, время на точке; путь до конечной базы.
func (e *env) schedule(pos geo.LatLng, t int, stops []*Order, end *geo.LatLng) schedResult {
	r := schedResult{items: map[string]visit{}}
	ft := float64(t)
	for _, o := range stops {
		m := e.s.router.Meters(pos, o.Pos())
		r.meters += m
		arrive := ft + routing.Seconds(m)
		if o.WindowFrom != nil && arrive < float64(*o.WindowFrom) {
			arrive = float64(*o.WindowFrom)
		}
		late := 0.0
		if o.WindowTo != nil && arrive > float64(*o.WindowTo) {
			late = arrive - float64(*o.WindowTo)
		}
		r.items[o.ID] = visit{arrive: int(math.Round(arrive)), late: int(math.Round(late))}
		ft = arrive + float64(o.ServiceMin*60)
		pos = o.Pos()
	}
	if end != nil {
		m := e.s.router.Meters(pos, *end)
		r.meters += m
		ft += routing.Seconds(m)
	}
	r.endArrive = int(math.Round(ft))
	return r
}

// markStale — маршрут устарел: состав или параметры поменялись после расчёта.
func markStale(sh *Shift, reason string) {
	if sh.CalculatedAt == nil {
		return // ещё не считали — устаревать нечему
	}
	sh.Stale = true
	sh.StaleReason = &reason
}

// computeEta пересчитывает время прибытия по текущему порядку;
// setBaseline — запомнить его как плановое.
func (e *env) computeEta(sh *Shift, setBaseline bool) schedResult {
	_, end := e.endpoints(sh)
	rem := remaining(sh)
	sv := serving(sh)
	var ahead []*Order
	for _, o := range rem {
		if o != sv {
			ahead = append(ahead, o)
		}
	}
	pos, t := e.workerStart(sh)
	var endPos *geo.LatLng
	if end.Kind == "base" {
		p := end.pos()
		endPos = &p
	}
	sch := e.schedule(pos, t, ahead, endPos)
	// Номер в маршруте есть только у заказов из последнего расчёта.
	n := 0
	for _, o := range sh.Orders {
		if o.InRoute {
			n++
			o.Seq = ptr(n)
		} else {
			o.Seq = nil
		}
	}
	for _, o := range rem {
		if o == sv {
			eta := secOf(*o.ArrivedAt, e.org.Loc())
			o.ETA = &eta
			if setBaseline || o.PlannedArrival == nil {
				o.PlannedArrival = ptr(eta)
			}
			o.LateSec = 0
			if o.WindowTo != nil {
				o.LateSec = max(0, eta-*o.WindowTo)
			}
			continue
		}
		it, ok := sch.items[o.ID]
		if !ok {
			continue
		}
		o.ETA = ptr(it.arrive)
		o.LateSec = it.late
		if setBaseline || o.PlannedArrival == nil {
			o.PlannedArrival = ptr(it.arrive)
		}
	}
	for _, o := range rem {
		next := sh.Status == "active" && (o == sv || (sv == nil && len(ahead) > 0 && o == ahead[0]))
		if next {
			o.Status = "enroute"
		} else {
			o.Status = "assigned"
		}
	}
	sh.RemainingM = ptr(sch.meters)
	sh.EndETA = ptr(sch.endArrive)
	return sch
}

// replan — рассчитать оптимальный порядок оставшихся заказов (свой алгоритм TSP
// с мягкими окнами, см. internal/optimize). Закрытые заказы остаются в начале,
// заказ, на точке которого сотрудник сейчас, — следом.
func (e *env) replan(sh *Shift, setBaseline bool) {
	var fixed, free []*Order
	sv := serving(sh)
	for _, o := range sh.Orders {
		switch {
		case !o.open():
			fixed = append(fixed, o)
		case o != sv:
			free = append(free, o)
		}
	}
	pos, t := e.workerStart(sh)
	_, end := e.endpoints(sh)
	pts := []geo.LatLng{pos}
	for _, o := range free {
		pts = append(pts, o.Pos())
	}
	if end.Kind == "base" {
		pts = append(pts, end.pos())
	}
	order := []int{}
	if len(free) > 0 {
		m := e.s.router.Matrix(pts)
		dur := make([][]float64, len(m))
		for i := range m {
			dur[i] = make([]float64, len(m))
			for j := range m[i] {
				dur[i][j] = routing.Seconds(m[i][j])
			}
		}
		p := &optimize.Problem{StartT: t, HasEnd: end.Kind == "base", ShiftEnd: ptr(sh.ShiftEnd), Dur: dur}
		for _, o := range free {
			p.Stops = append(p.Stops, optimize.Stop{ID: o.ID, From: o.WindowFrom, To: o.WindowTo, Service: o.ServiceMin * 60})
		}
		order = optimize.Solve(p, optimize.Options{TimeLimit: 500 * time.Millisecond})
	}
	seq := append([]*Order{}, fixed...)
	if sv != nil {
		seq = append(seq, sv)
	}
	for _, i := range order {
		seq = append(seq, free[i])
	}
	for i, o := range seq {
		o.SeqPos = ptr(i + 1)
		o.InRoute = true
	}
	sh.Orders = seq
	sh.Stale = false
	sh.StaleReason = nil
	sh.CalculatedAt = ptr(e.now)
	if sh.Status == "active" && sh.Pos != nil && sv == nil {
		sh.LegFrom = ptr(*sh.Pos)
	}
	e.computeEta(sh, setBaseline)
}

// behindSec — отставание от плана по ближайшей точке.
func behindSec(sh *Shift) int {
	if sh.Status != "active" {
		return 0
	}
	rem := remaining(sh)
	if len(rem) == 0 || rem[0].ETA == nil || rem[0].PlannedArrival == nil {
		return 0
	}
	return max(0, *rem[0].ETA-*rem[0].PlannedArrival)
}

func liveStatus(o *Org, sh *Shift, now time.Time) string {
	switch sh.Status {
	case "done":
		if sh.AutoClosed {
			return "autoclosed"
		}
		return "finished"
	case "cancelled":
		return "cancelled"
	case "draft", "ready":
		if len(liveStops(sh)) > 0 {
			return "not_started"
		}
		return "no_orders"
	}
	if sh.LastSeenAt != nil && now.Sub(*sh.LastSeenAt) > time.Duration(o.Alerts.OfflineMin)*time.Minute {
		return "offline"
	}
	if behindSec(sh) >= o.Alerts.LateMin*60 {
		return "late"
	}
	if serving(sh) != nil {
		return "at_stop"
	}
	if len(sh.Orders) == 0 {
		return "idle"
	}
	return "moving"
}

// ---------- Изменения смены (выполняются внутри Tx) ----------

// pushAlert — уведомление оператору (сохраняется и уходит в поток SSE).
func (t *Tx) pushAlert(c context.Context, a Alert) {
	a.ID = newID("al")
	_, err := t.Exec(c, `INSERT INTO alerts (id, org_id, kind, user_id, shift_id, order_id, at, title, text, ack) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		a.ID, a.OrgID, a.Kind, a.UserID, a.ShiftID, a.OrderID, a.at, a.Title, a.Text, a.Ack)
	must(err)
	a.At = isoT(a.at)
	t.emit(a.OrgID, "alert", a)
}

// Alert — уведомление (контракт Alert).
type Alert struct {
	ID      string    `json:"id"`
	OrgID   string    `json:"orgId"`
	Kind    string    `json:"kind"`
	UserID  *string   `json:"userId"`
	ShiftID *string   `json:"shiftId"`
	OrderID *string   `json:"orderId,omitempty"`
	At      string    `json:"at"`
	Title   string    `json:"title"`
	Text    string    `json:"text"`
	Ack     bool      `json:"ack"`
	at      time.Time `json:"-"`
}

func (t *Tx) userName(c context.Context, id *string) string {
	if id == nil {
		return ""
	}
	u, err := t.s.getUser(c, t, *id)
	if err != nil {
		return ""
	}
	return u.Name
}

// startShift — сотрудник нажал «Начать смену».
func (t *Tx) startShift(e *env, sh *Shift, pos geo.LatLng, at time.Time) {
	sh.Status = "active"
	sh.StartedAt = ptr(at)
	sh.StartPos = ptr(pos)
	sh.Pos = ptr(pos)
	sh.LegFrom = ptr(pos)
	sh.LastSeenAt = ptr(at)
	unrouted := false
	for _, o := range remaining(sh) {
		if !o.InRoute {
			unrouted = true
		}
	}
	if sh.Stale || sh.CalculatedAt == nil || unrouted {
		e.replan(sh, true)
	} else {
		e.computeEta(sh, true)
	}
	t.insertTrack(e.c, sh.ID, []TrackPoint{{T: at, Lat: pos.Lat, Lng: pos.Lng}})
	t.s.saveShift(e.c, t, sh)
	t.emit(sh.OrgID, "changed", map[string]any{"scope": "routes"})
	t.emit(sh.OrgID, "route_updated", map[string]any{"shiftId": sh.ID})
}

// TrackPoint — точка пути от телефона.
type TrackPoint struct {
	T   time.Time
	Lat float64
	Lng float64
}

func (t *Tx) insertTrack(c context.Context, shiftID string, pts []TrackPoint) {
	if len(pts) == 0 {
		return
	}
	ts := make([]time.Time, len(pts))
	lats := make([]float64, len(pts))
	lngs := make([]float64, len(pts))
	for i, p := range pts {
		ts[i], lats[i], lngs[i] = p.T, geo.Round6(p.Lat), geo.Round6(p.Lng)
	}
	_, err := t.Exec(c, `INSERT INTO track_points (shift_id, t, lat, lng)
		SELECT $1, x.t, x.lat, x.lng FROM unnest($2::timestamptz[], $3::float8[], $4::float8[]) AS x(t, lat, lng)
		ON CONFLICT DO NOTHING`, shiftID, ts, lats, lngs)
	must(err)
}

type deviation struct {
	ID    string
	From  time.Time
	To    *time.Time
	MaxM  float64
	Path  [][2]float64
	Ack   bool
	isNew bool
	dirty bool
}

func (t *Tx) openDeviation(c context.Context, shiftID string) *deviation {
	d := &deviation{}
	var path []byte
	err := t.QueryRow(c, `SELECT id, from_t, to_t, max_m, path, ack FROM deviations WHERE shift_id=$1 AND to_t IS NULL ORDER BY from_t DESC LIMIT 1`, shiftID).
		Scan(&d.ID, &d.From, &d.To, &d.MaxM, &path, &d.Ack)
	if notFound(err) {
		return nil
	}
	must(err)
	json.Unmarshal(path, &d.Path)
	return d
}

func (t *Tx) saveDeviation(c context.Context, shiftID string, d *deviation) {
	if d == nil || !d.dirty {
		return
	}
	if d.isNew {
		_, err := t.Exec(c, `INSERT INTO deviations (id, shift_id, from_t, to_t, max_m, path, ack) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			d.ID, shiftID, d.From, d.To, d.MaxM, d.Path, d.Ack)
		must(err)
		return
	}
	_, err := t.Exec(c, `UPDATE deviations SET to_t=$2, max_m=$3, path=$4 WHERE id=$1`, d.ID, d.To, d.MaxM, d.Path)
	must(err)
}

// ingest — точки пути от приложения (в том числе накопленные без сети).
// Для каждой точки: приход на точку заказа и уход с маршрута; затем
// пересчёт времени прибытия и прогноз опозданий.
func (t *Tx) ingest(e *env, sh *Shift, pts []TrackPoint) int {
	if sh.Status != "active" {
		return 0
	}
	var fresh []TrackPoint
	for _, p := range pts {
		if sh.LastSeenAt == nil || p.T.After(*sh.LastSeenAt) {
			fresh = append(fresh, p)
		}
	}
	if len(fresh) == 0 {
		return 0
	}
	t.insertTrack(e.c, sh.ID, fresh)
	dev := t.openDeviation(e.c, sh.ID)
	userName := t.userName(e.c, sh.UserID)
	for _, p := range fresh {
		pos := geo.LatLng{Lat: p.Lat, Lng: p.Lng}
		sh.Pos = &pos
		sh.LastSeenAt = ptr(p.T)
		recent := e.now.Sub(p.T) < 3*time.Minute
		// Приход и уход с точки.
		if sv := serving(sh); sv != nil {
			if geo.Haversine(pos, sv.Pos()) > LeaveM {
				sv.ArrivedAt = nil
				sh.LegFrom = ptr(sv.Pos())
			}
		} else {
			rem := remaining(sh)
			for i, o := range rem {
				lim := ArriveM
				if i > 0 {
					lim = ArriveM * 0.6
				}
				if geo.Haversine(pos, o.Pos()) <= lim {
					o.ArrivedAt = ptr(p.T)
					break
				}
			}
		}
		// Ушёл с маршрута: расстояние до линии текущего отрезка по дорогам.
		if sv := serving(sh); sv == nil {
			rem := remaining(sh)
			if len(rem) > 0 {
				from := sh.LegFrom
				if from == nil {
					from = sh.StartPos
				}
				dist := 0.0
				if from != nil {
					line, _ := e.s.router.Path(*from, rem[0].Pos())
					dist = geo.DistToLine(pos, line)
				}
				if dist > float64(e.org.Alerts.DeviationM) {
					if dev == nil {
						dev = &deviation{ID: newID("dev"), From: p.T, MaxM: dist, isNew: true}
						if recent && e.org.Notifications.Deviation {
							t.pushAlert(e.c, Alert{OrgID: e.org.ID, Kind: "deviation", UserID: sh.UserID, ShiftID: &sh.ID, at: p.T,
								Title: userName + " ушёл с маршрута", Text: fmt.Sprintf("%d м от плановой линии", int(math.Round(dist)))})
						}
					}
					dev.MaxM = math.Max(dev.MaxM, dist)
					dev.Path = append(dev.Path, [2]float64{geo.Round6(p.Lat), geo.Round6(p.Lng)})
					dev.dirty = true
				} else if dev != nil {
					dev.To = ptr(p.T)
					dev.dirty = true
					t.saveDeviation(e.c, sh.ID, dev)
					dev = nil
					t.emit(e.org.ID, "changed", map[string]any{"scope": "routes"})
				}
			}
		}
	}
	t.saveDeviation(e.c, sh.ID, dev)
	e.computeEta(sh, false)
	t.lateAlerts(e, sh, userName)
	t.s.saveShift(e.c, t, sh)
	return len(fresh)
}

// lateAlerts — прогноз опоздания к окну (одно уведомление на заказ, пока прогноз не исправится).
func (t *Tx) lateAlerts(e *env, sh *Shift, userName string) {
	for _, o := range remaining(sh) {
		if o.LateSec > 60 && !o.LateAlerted {
			o.LateAlerted = true
			if e.org.Notifications.Late {
				t.pushAlert(e.c, Alert{OrgID: e.org.ID, Kind: "late", UserID: sh.UserID, ShiftID: &sh.ID, OrderID: &o.ID, at: e.now,
					Title: userName + " опаздывает",
					Text: fmt.Sprintf("Прогноз: заказ № %s опоздает на %d мин (окно %s–%s)", pad2(o.Number), int(math.Round(float64(o.LateSec)/60)),
						deref(fmtHMp(o.WindowFrom)), deref(fmtHMp(o.WindowTo)))})
			}
		}
		if o.LateSec == 0 {
			o.LateAlerted = false
		}
	}
}

// completeOrder — сотрудник отметил заказ «Выполнен» или «Не выполнен».
// Если заказ выполнен не по порядку, маршрут перестраивается от текущей точки.
func (t *Tx) completeOrder(e *env, sh *Shift, o *Order, done bool, reason, comment, photo *string, at time.Time) {
	rem := remaining(sh)
	wasNext := len(rem) > 0 && rem[0] == o
	userName := t.userName(e.c, sh.UserID)
	o.CompletedAt = ptr(at)
	o.LateSec = 0
	if o.ArrivedAt == nil {
		o.ArrivedAt = ptr(at)
	}
	if done {
		o.Status = "done"
		o.DoneComment, o.DonePhoto = comment, photo
		t.s.addHistory(e.c, t, o.ID, at, "Выполнен", userName+commentSuffix(comment), "done")
	} else {
		o.Status = "failed"
		o.FailReason, o.FailComment, o.FailPhoto = reason, comment, photo
		t.s.addHistory(e.c, t, o.ID, at, "Не выполнен", "Причина: "+deref(reason), "fail")
		if e.org.Notifications.Failed {
			text := "Причина: " + deref(reason)
			if comment != nil {
				text += ". " + *comment
			}
			t.pushAlert(e.c, Alert{OrgID: e.org.ID, Kind: "failed", UserID: sh.UserID, ShiftID: &sh.ID, OrderID: &o.ID, at: at,
				Title: fmt.Sprintf("%s: заказ № %s не выполнен", userName, pad2(o.Number)), Text: text})
		}
	}
	sh.LegFrom = ptr(o.Pos())
	if !wasNext && len(remaining(sh)) > 0 {
		e.replan(sh, true)
		for _, x := range remaining(sh) {
			t.s.addHistory(e.c, t, x.ID, e.now, "Маршрут перестроен: заказ выполнен не по порядку", userName, "info")
		}
		t.emit(e.org.ID, "route_updated", map[string]any{"shiftId": sh.ID})
	} else {
		e.computeEta(sh, false)
	}
	t.s.saveShift(e.c, t, sh)
	t.emit(e.org.ID, "changed", map[string]any{"scope": "orders"})
	t.emit(e.org.ID, "route_updated", map[string]any{"shiftId": sh.ID})
}

func commentSuffix(c *string) string {
	if c == nil {
		return ""
	}
	return " · " + *c
}

// finishShift — «Завершить смену» или автозакрытие. Заказы, до которых не
// дошли, получают «Не выполнен» и возвращаются оператору.
func (t *Tx) finishShift(e *env, sh *Shift, at time.Time, auto bool) {
	for _, o := range remaining(sh) {
		o.Status = "failed"
		o.FailReason = ptr("смена завершена")
		o.CompletedAt = ptr(at)
		o.LateSec = 0
		o.ETA = nil
		t.s.addHistory(e.c, t, o.ID, at, "Не выполнен", "Смена завершена, до заказа не дошли", "fail")
	}
	sh.Status = "done"
	sh.EndedAt = ptr(at)
	sh.AutoClosed = auto
	_, err := t.Exec(e.c, `UPDATE deviations SET to_t=$2 WHERE shift_id=$1 AND to_t IS NULL`, sh.ID, at)
	must(err)
	if auto && e.org.Notifications.Autoclosed {
		t.pushAlert(e.c, Alert{OrgID: e.org.ID, Kind: "autoclosed", UserID: sh.UserID, ShiftID: &sh.ID, at: at,
			Title: fmt.Sprintf("Смена № %d (%s) закрыта автоматически", sh.Number, t.userName(e.c, sh.UserID)), Text: "Сотрудник не нажал «Завершить смену»"})
	}
	t.s.saveShift(e.c, t, sh)
	t.emit(e.org.ID, "changed", map[string]any{"scope": "routes"})
	t.emit(e.org.ID, "changed", map[string]any{"scope": "orders"})
	t.emit(e.org.ID, "route_updated", map[string]any{"shiftId": sh.ID})
}
