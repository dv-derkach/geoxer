package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"sync"
	"time"
)

// Живая карта: снимок идущих смен и поток событий (SSE).

type event struct {
	orgID string
	typ   string
	data  any
}

type sseClient struct {
	userID string
	ch     chan []byte
	done   chan struct{}
	once   sync.Once
}

func (c *sseClient) close() { c.once.Do(func() { close(c.done) }) }

// hub — подписчики потоков по организациям.
type hub struct {
	mu      sync.Mutex
	streams map[string]map[*sseClient]bool
}

func newHub() *hub { return &hub{streams: map[string]map[*sseClient]bool{}} }

func frame(typ string, data any) []byte {
	b, err := json.Marshal(data)
	if err != nil {
		log.Printf("sse json: %v", err)
		return nil
	}
	return []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", typ, b))
}

func (h *hub) add(orgID string, c *sseClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.streams[orgID] == nil {
		h.streams[orgID] = map[*sseClient]bool{}
	}
	h.streams[orgID][c] = true
}

func (h *hub) remove(orgID string, c *sseClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.streams[orgID], c)
	if len(h.streams[orgID]) == 0 {
		delete(h.streams, orgID)
	}
}

func (h *hub) clients(orgID string) []*sseClient {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*sseClient, 0, len(h.streams[orgID]))
	for c := range h.streams[orgID] {
		out = append(out, c)
	}
	return out
}

func (h *hub) orgs() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, 0, len(h.streams))
	for id := range h.streams {
		out = append(out, id)
	}
	return out
}

func (h *hub) send(orgID string, msg []byte) {
	if msg == nil {
		return
	}
	for _, c := range h.clients(orgID) {
		select {
		case c.ch <- msg:
		default: // медленный клиент: пропускаем кадр, он получит следующий снимок
		}
	}
}

func (h *hub) publish(e event) { h.send(e.orgID, frame(e.typ, e.data)) }

func (h *hub) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, set := range h.streams {
		for c := range set {
			c.close()
		}
	}
}

// liveSnapshot — снимок живой карты: только идущие смены, смены дня, свежие уведомления.
func (s *Server) liveSnapshot(c context.Context, q querier, o *Org) M {
	now := s.clock.Now()
	loc := o.Loc()
	today := dateOf(now, loc)
	active := s.queryShifts(c, q, `org_id=$1 AND status='active' ORDER BY number`, o.ID)
	v := s.newView(c, q, o, now)
	v.preloadUsers(active)
	devs := s.openDeviations(c, q, shiftIDs(active))
	items := []M{}
	for _, sh := range active {
		items = append(items, v.liveItem(sh, devs[sh.ID]))
	}
	shiftsToday, ready := 0, 0
	var nextStart *int
	rows, err := q.Query(c, `SELECT status, shift_start FROM shifts WHERE org_id=$1 AND date=$2`, o.ID, today)
	must(err)
	for rows.Next() {
		var st string
		var start int
		must(rows.Scan(&st, &start))
		if st != "cancelled" {
			shiftsToday++
		}
		if st == "ready" {
			ready++
			if nextStart == nil || start < *nextStart {
				nextStart = ptr(start)
			}
		}
	}
	rows.Close()
	must(rows.Err())
	return M{"serverTime": isoT(now), "date": today, "localTime": fmtHM(secOf(now, loc)), "serverOffsetMin": o.Offset(now),
		"shiftsToday": shiftsToday, "readyToday": ready, "nextStart": fmtHMp(nextStart), "items": items, "alerts": s.recentAlerts(c, q, o.ID, now)}
}

func (s *Server) recentAlerts(c context.Context, q querier, orgID string, now time.Time) []Alert {
	rows, err := q.Query(c, `SELECT id, kind, user_id, shift_id, order_id, at, title, text, ack FROM alerts
		WHERE org_id=$1 AND at > $2 ORDER BY at DESC LIMIT 30`, orgID, now.Add(-6*time.Hour))
	must(err)
	defer rows.Close()
	out := []Alert{}
	for rows.Next() {
		a := Alert{OrgID: orgID}
		must(rows.Scan(&a.ID, &a.Kind, &a.UserID, &a.ShiftID, &a.OrderID, &a.at, &a.Title, &a.Text, &a.Ack))
		a.At = isoT(a.at)
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.After(out[j].at) })
	return out
}

func (s *Server) hLive(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "")
	snap := s.liveSnapshot(c, s.db, a.o)
	snap["bases"] = s.basesDto(c, s.db, a.o.ID)
	return snap
}

func (s *Server) hAlertAck(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "")
	tag, err := s.db.Exec(c, `UPDATE alerts SET ack = true WHERE id=$1 AND org_id=$2`, c.param("alertId"), a.o.ID)
	must(err)
	if tag.RowsAffected() == 0 {
		fail(404, "not_found", "Уведомление не найдено")
	}
	c.status = 204
	return nil
}

// hStream — поток событий организации (text/event-stream).
func (s *Server) hStream(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	var o *Org
	var client *sseClient
	// Проверки — через обычную обёртку, чтобы ошибки были в формате контракта.
	ok := false
	s.h(true, func(c *reqCtx) any {
		a := s.orgCtx(c, s.db, "")
		o = a.o
		client = &sseClient{userID: c.user.ID, ch: make(chan []byte, 64), done: make(chan struct{})}
		ok = true
		c.status = 0
		return nil
	}).ServeHTTP(&probeWriter{ResponseWriter: w, pass: func() bool { return !ok }}, r)
	if !ok {
		return
	}
	fl, _ := w.(http.Flusher)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	write := func(b []byte) bool {
		if _, err := w.Write(b); err != nil {
			return false
		}
		if fl != nil {
			fl.Flush()
		}
		return true
	}
	if !write([]byte("retry: 3000\n\n")) {
		return
	}
	var first []byte
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("sse snapshot: %v", rec)
			}
		}()
		first = frame("live", s.liveSnapshot(r.Context(), s.db, o))
	}()
	if first != nil && !write(first) {
		return
	}
	s.hub.add(orgID, client)
	defer s.hub.remove(orgID, client)
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-client.done:
			return
		case msg := <-client.ch:
			if !write(msg) {
				return
			}
		case <-ping.C:
			if !write([]byte(": ping\n\n")) {
				return
			}
		}
	}
}

// probeWriter пропускает ответ обёртки только при ошибке проверки доступа.
type probeWriter struct {
	http.ResponseWriter
	pass func() bool
}

func (p *probeWriter) WriteHeader(code int) {
	if p.pass() {
		p.ResponseWriter.WriteHeader(code)
	}
}

func (p *probeWriter) Write(b []byte) (int, error) {
	if p.pass() {
		return p.ResponseWriter.Write(b)
	}
	return len(b), nil
}

func (p *probeWriter) Header() http.Header { return p.ResponseWriter.Header() }

// runLiveTicker — раз в секунду снимок живой карты всем подписчикам;
// заодно отключает тех, кто больше не состоит в организации.
func (s *Server) runLiveTicker(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for _, orgID := range s.hub.orgs() {
			func() {
				defer func() {
					if rec := recover(); rec != nil {
						log.Printf("live tick %s: %v", orgID, rec)
					}
				}()
				o := s.getOrg(ctx, s.db, orgID)
				if o == nil {
					msg := frame("changed", M{"scope": "org", "deleted": true})
					for _, c := range s.hub.clients(orgID) {
						select {
						case c.ch <- msg:
						default:
						}
						go func(c *sseClient) { time.Sleep(200 * time.Millisecond); c.close() }(c)
					}
					return
				}
				for _, c := range s.hub.clients(orgID) {
					if m := s.membership(ctx, s.db, orgID, c.userID); m == nil || !can.panel(m.Role) {
						c.close()
					}
				}
				s.hub.send(orgID, frame("live", s.liveSnapshot(ctx, s.db, o)))
			}()
		}
	}
}
