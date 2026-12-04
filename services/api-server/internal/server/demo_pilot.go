package server

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"

	"geoxer/services/api-server/internal/geo"
	"geoxer/services/api-server/internal/routing"
)

// Автопилот демо-режима: ведёт сотрудников демо-смен по дорогам (граф
// internal/routing) и делает то же, что мобильное приложение: «Начать смену»,
// точки пути (пачками, а без сети — копит и досылает), отметки заказов,
// «Завершить смену». Всё идёт через движок смен (engine.go), поэтому прибытие,
// отклонения, опоздания и уведомления считает сервер, как для настоящего телефона.

type span struct{ from, to time.Time }

func (s *span) has(t time.Time) bool { return s != nil && !t.Before(s.from) && t.Before(s.to) }

type detour struct {
	span
	meters float64
}

type failSpec struct {
	reason, comment string
	photo           bool
}

// script — сценарий смены.
type script struct {
	startAt time.Time
	pace    float64 // доля обычной скорости
	detour  *detour // уход в сторону от маршрута
	fail    map[int]failSpec
	offline *span // телефон без сети: точки копятся
	pauses  []span
}

type stopInfo struct {
	id      string
	number  int
	pos     geo.LatLng
	from    *int
	service int
}

type action struct {
	t      time.Time
	finish bool
	stop   stopInfo
}

type walker struct {
	shiftID, orgID string
	sc             script
	started, done  bool
	phase          string // move, service, toEnd, idle, finished
	stops          []stopInfo
	end            *geo.LatLng
	hasStops       bool
	serving        string
	serviceUntil   time.Time

	path    geo.Line
	pathLen float64
	along   float64
	pathTo  string

	linePos, pos, legFrom geo.LatLng
	buf                   []TrackPoint
	actions               []action
	loc                   *time.Location
}

type pilot struct {
	s        *Server
	mu       sync.Mutex
	walkers  map[string]*walker
	simT     time.Time
	lastScan time.Time
}

const (
	fastStep = 15 * time.Second // прокрутка: точка раз в 15 с
	liveStep = 5 * time.Second  // в реальном времени — чаще, плавнее на карте
)

func newPilot(s *Server) *pilot { return &pilot{s: s, walkers: map[string]*walker{}} }

func (p *pilot) add(sh *Shift, sc script) {
	if sc.pace == 0 {
		sc.pace = 1
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.walkers[sh.ID] = &walker{shiftID: sh.ID, orgID: sh.OrgID, sc: sc}
}

// run — прокрутка от from до to шагами fastStep.
func (p *pilot) run(ctx context.Context, from, to time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.simT.IsZero() || p.simT.Before(from) {
		p.simT = from
	}
	for !p.simT.Add(fastStep).After(to) {
		p.simT = p.simT.Add(fastStep)
		p.step(ctx, p.simT, fastStep, false)
	}
}

// tick — хук фоновых задач: догнать виртуальные часы.
func (p *pilot) tick(ctx context.Context, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.simT.IsZero() {
		p.simT = now
	}
	for now.Sub(p.simT) > 2*time.Minute {
		p.simT = p.simT.Add(fastStep)
		p.step(ctx, p.simT, fastStep, false)
	}
	for !p.simT.Add(liveStep).After(now) {
		p.simT = p.simT.Add(liveStep)
		if p.simT.Sub(p.lastScan) >= 30*time.Second {
			p.lastScan = p.simT
			safe("автопилот: новые смены", func() { p.scan(ctx, p.simT) })
		}
		p.step(ctx, p.simT, liveStep, true)
	}
}

func (p *pilot) step(ctx context.Context, t time.Time, dt time.Duration, live bool) {
	ids := make([]string, 0, len(p.walkers))
	for id, w := range p.walkers {
		if w.done {
			delete(p.walkers, id)
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		w := p.walkers[id]
		safe("автопилот "+id, func() { p.stepWalker(ctx, w, t, dt, live) })
	}
}

// scan — смены, отправленные к выполнению уже в демо (не из сценария):
// автопилот начинает их, когда наступило время начала.
func (p *pilot) scan(ctx context.Context, t time.Time) {
	rows, err := p.s.db.Query(ctx, `SELECT id, org_id FROM shifts WHERE status='ready' AND user_id IS NOT NULL AND sent_at < $1`, t.Add(-time.Minute))
	must(err)
	type ref struct{ id, org string }
	var list []ref
	for rows.Next() {
		var r ref
		must(rows.Scan(&r.id, &r.org))
		list = append(list, r)
	}
	rows.Close()
	for _, r := range list {
		if _, ok := p.walkers[r.id]; ok {
			continue
		}
		o := p.s.getOrg(ctx, p.s.db, r.org)
		sh := p.s.getShift(ctx, p.s.db, r.org, r.id)
		if o == nil || sh == nil || sh.Date != dateOf(t, o.Loc()) || secOf(t, o.Loc()) < sh.ShiftStart {
			continue
		}
		p.walkers[sh.ID] = &walker{shiftID: sh.ID, orgID: sh.OrgID, sc: script{startAt: t, pace: 1}}
	}
}

// withShift — изменение смены от имени «телефона» в момент t.
func (p *pilot) withShift(ctx context.Context, w *walker, t time.Time, fn func(tx *Tx, e *env, sh *Shift)) {
	p.s.tx(ctx, w.orgID, func(tx *Tx) {
		o := p.s.getOrg(ctx, tx, w.orgID)
		sh := p.s.getShift(ctx, tx, w.orgID, w.shiftID)
		if o == nil || sh == nil {
			w.done = true
			return
		}
		w.loc = o.Loc()
		fn(tx, p.s.newEnv(ctx, tx, o, t), sh)
	})
}

func (p *pilot) start(ctx context.Context, w *walker, t time.Time) {
	p.withShift(ctx, w, t, func(tx *Tx, e *env, sh *Shift) {
		switch sh.Status {
		case "ready":
			if sh.UserID == nil {
				return
			}
			start, _ := e.endpoints(sh)
			var pos geo.LatLng
			rem := remaining(sh)
			switch {
			case start.Kind == "base":
				pos = start.pos()
			case len(rem) > 0:
				pos = geo.Offset(rem[0].Pos(), -250, -350)
			default:
				pos = geo.Offset(geo.LatLng{Lat: 51.7682, Lng: 55.0970}, 300, 200)
			}
			tx.startShift(e, sh, pos, t)
			w.linePos, w.pos, w.legFrom = pos, pos, pos
		case "active":
			if sh.Pos == nil {
				w.done = true
				return
			}
			w.linePos, w.pos, w.legFrom = *sh.Pos, *sh.Pos, *sh.Pos
		case "draft":
			return // вернули в черновик — подождём
		default:
			w.done = true
			return
		}
		w.started = true
		w.sync(e, sh)
		w.next(t)
	})
}

// sync — оставшиеся точки и конец маршрута по данным сервера.
func (w *walker) sync(e *env, sh *Shift) {
	w.stops = w.stops[:0]
	for _, o := range remaining(sh) {
		w.stops = append(w.stops, stopInfo{id: o.ID, number: o.Number, pos: o.Pos(), from: o.WindowFrom, service: o.ServiceMin})
	}
	w.hasStops = len(liveStops(sh)) > 0
	_, end := e.endpoints(sh)
	w.end = nil
	if end.Kind == "base" {
		w.end = ptr(end.pos())
	}
	switch w.phase {
	case "service":
		if len(w.stops) == 0 || w.stops[0].id != w.serving {
			w.next(e.now) // заказ убрали из смены или закрыли
		}
	case "idle", "toEnd":
		if len(w.stops) > 0 {
			w.phase = "move"
		}
	}
}

func (w *walker) next(t time.Time) {
	switch {
	case len(w.stops) > 0:
		w.phase = "move"
	case w.end != nil && w.hasStops && geo.Haversine(w.linePos, *w.end) > 30:
		w.phase = "toEnd"
	case w.hasStops:
		w.phase = "finished"
		w.actions = append(w.actions, action{t: t, finish: true})
	default:
		w.phase = "idle"
	}
}

func pointAt(line geo.Line, along float64) geo.LatLng {
	if len(line) == 0 {
		return geo.LatLng{}
	}
	prev := geo.LatLng{Lat: line[0][0], Lng: line[0][1]}
	for i := 1; i < len(line); i++ {
		cur := geo.LatLng{Lat: line[i][0], Lng: line[i][1]}
		d := geo.Haversine(prev, cur)
		if along <= d && d > 0 {
			return geo.Lerp(prev, cur, along/d)
		}
		along -= d
		prev = cur
	}
	return prev
}

func (w *walker) withDetour(t time.Time, tgt geo.LatLng) geo.LatLng {
	dt := w.sc.detour
	if dt == nil || !dt.has(t) {
		return w.linePos
	}
	f := math.Sin(math.Pi * float64(t.Sub(dt.from)) / float64(dt.to.Sub(dt.from)))
	dx := (tgt.Lng - w.legFrom.Lng) * 111320 * math.Cos(tgt.Lat*math.Pi/180)
	dy := (tgt.Lat - w.legFrom.Lat) * 111320
	l := math.Hypot(dx, dy)
	if l == 0 {
		l = 1
	}
	return geo.Offset(w.linePos, -dy/l*dt.meters*f, dx/l*dt.meters*f)
}

func (p *pilot) stepWalker(ctx context.Context, w *walker, t time.Time, dt time.Duration, live bool) {
	if !w.started {
		if !t.Before(w.sc.startAt) {
			p.start(ctx, w, t)
		}
		return
	}
	paused := false
	for _, s := range w.sc.pauses {
		paused = paused || s.has(t)
	}
	arrived := false
	if !paused {
		switch w.phase {
		case "move", "toEnd":
			var tgt geo.LatLng
			key := "end"
			if w.phase == "move" {
				tgt, key = w.stops[0].pos, w.stops[0].id
			} else {
				tgt = *w.end
			}
			if w.pathTo != key {
				w.path, _ = p.s.router.Path(w.linePos, tgt)
				w.pathLen, w.along, w.pathTo = geo.LineMeters(w.path), 0, key
			}
			speed := routing.WalkSpeed * w.sc.pace
			stepM := speed * dt.Seconds()
			remain := w.pathLen - w.along
			early := w.phase == "move" && w.stops[0].from != nil && w.loc != nil &&
				float64(secOf(t, w.loc))+remain/speed < float64(*w.stops[0].from-60)
			detouring := w.sc.detour != nil && w.sc.detour.has(t)
			switch {
			case early && (!detouring || remain <= stepM):
				w.pos = w.withDetour(t, tgt) // ждёт, чтобы прийти к началу окна
			case remain <= stepM:
				w.linePos, w.pos, w.pathTo = tgt, tgt, ""
				arrived = true
				if w.phase == "toEnd" {
					w.buf = append(w.buf, TrackPoint{T: t, Lat: tgt.Lat, Lng: tgt.Lng})
					w.phase = "finished"
					w.actions = append(w.actions, action{t: t, finish: true})
				} else {
					w.phase = "service"
					w.serving = w.stops[0].id
					w.serviceUntil = t.Add(time.Duration(w.stops[0].service) * time.Minute)
				}
			default:
				w.along += stepM
				w.linePos = pointAt(w.path, w.along)
				w.pos = w.withDetour(t, tgt)
			}
		case "service":
			if !t.Before(w.serviceUntil) && len(w.stops) > 0 {
				st := w.stops[0]
				w.stops = w.stops[1:]
				w.legFrom = st.pos
				w.serving = ""
				w.actions = append(w.actions, action{t: t, stop: st})
				w.next(t)
			}
		}
	}
	if w.phase != "finished" || !arrived {
		if n := len(w.buf); n == 0 || w.buf[n-1].T.Before(t) {
			w.buf = append(w.buf, TrackPoint{T: t, Lat: w.pos.Lat, Lng: w.pos.Lng})
		}
	}
	if w.sc.offline.has(t) {
		// Без сети: копим точки и отметки; сервер сам закроет смену, если пора.
		if !live && t.Unix()%120 == 0 {
			p.withShift(ctx, w, t, func(tx *Tx, e *env, sh *Shift) {
				if sh.Status != "active" || tx.autoClose(e, sh) {
					w.done = true
				}
			})
		}
		return
	}
	if live || arrived || len(w.actions) > 0 || len(w.buf) >= 8 {
		p.flush(ctx, w, t)
	}
}

// flush — отправить накопленные точки и отметки, как приложение при связи.
func (p *pilot) flush(ctx context.Context, w *walker, t time.Time) {
	p.withShift(ctx, w, t, func(tx *Tx, e *env, sh *Shift) {
		if sh.Status != "active" {
			w.done = true
			return
		}
		pts := w.buf
		send := func(until time.Time) {
			i := 0
			for i < len(pts) && !pts[i].T.After(until) {
				i++
			}
			if i > 0 {
				tx.ingest(e, sh, pts[:i])
				pts = pts[i:]
			}
		}
		for _, a := range w.actions {
			send(a.t)
			if a.finish {
				tx.finishShift(e, sh, a.t, false)
				w.done = true
				break
			}
			for _, o := range sh.Orders {
				if o.ID != a.stop.id || !o.open() {
					continue
				}
				if f, ok := w.sc.fail[o.Number]; ok {
					var photo *string
					if f.photo {
						photo = ptr(photoStub(o.Address))
					}
					tx.completeOrder(e, sh, o, false, ptr(f.reason), strp(f.comment), photo, a.t)
				} else {
					tx.completeOrder(e, sh, o, true, nil, nil, nil, a.t)
				}
			}
		}
		if !w.done {
			send(t)
			if tx.autoClose(e, sh) {
				w.done = true
			} else {
				w.sync(e, sh)
			}
		}
		w.buf, w.actions = nil, nil
	})
}
