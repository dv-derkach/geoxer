package server

import (
	"context"
	"log"
	"time"
)

// Фоновые задачи: пересчёт времени прибытия идущих смен и прогноз опозданий,
// автозакрытие смен, удаление старых путей.

// Hook — вызывается на каждом тике (демо-автопилот двигает сотрудников).
type Hook func(ctx context.Context, now time.Time)

// AddTickHook — дополнительная работа на тике фоновых задач (раз в секунду).
func (s *Server) AddTickHook(h Hook) { s.hooks = append(s.hooks, h) }

func (s *Server) runJobs(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var lastEta, lastRetention time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		now := s.clock.Now()
		for _, h := range s.hooks {
			safe("автопилот", func() { h(ctx, now) })
		}
		// Часы виртуальные в демо: интервалы считаем по ним.
		if now.Sub(lastEta) >= 15*time.Second || now.Before(lastEta) {
			lastEta = now
			safe("время прибытия", func() { s.refreshActive(ctx) })
		}
		if time.Since(lastRetention) >= time.Hour {
			lastRetention = time.Now()
			safe("хранение путей", func() { s.retention(ctx) })
		}
	}
}

func safe(what string, fn func()) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("фоновая задача «%s»: %v", what, rec)
		}
	}()
	fn()
}

// refreshActive — для каждой идущей смены: автозакрытие или пересчёт ETA и опозданий.
func (s *Server) refreshActive(ctx context.Context) {
	rows, err := s.db.Query(ctx, `SELECT id, org_id FROM shifts WHERE status='active'`)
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
		safe("смена "+r.id, func() {
			s.tx(ctx, r.org, func(t *Tx) {
				o := s.getOrg(ctx, t, r.org)
				sh := s.getShift(ctx, t, r.org, r.id)
				if o == nil || sh == nil || sh.Status != "active" {
					return
				}
				e := s.newEnv(ctx, t, o, s.clock.Now())
				if t.autoClose(e, sh) {
					return
				}
				e.computeEta(sh, false)
				t.lateAlerts(e, sh, t.userName(ctx, sh.UserID))
				s.saveShift(ctx, t, sh)
			})
		})
	}
}

// retention — путь хранится trackRetentionDays дней после конца смены.
func (s *Server) retention(ctx context.Context) {
	tag, err := s.db.Exec(ctx, `DELETE FROM track_points tp USING shifts sh, orgs o
		WHERE tp.shift_id = sh.id AND o.id = sh.org_id AND sh.status = 'done'
		  AND sh.ended_at < $1::timestamptz - make_interval(days => (o.tracking->>'trackRetentionDays')::int)`, s.clock.Now())
	must(err)
	if n := tag.RowsAffected(); n > 0 {
		log.Printf("удалено точек пути по сроку хранения: %d", n)
	}
}

// autoClose — смена идёт дольше shiftEnd + autoCloseHours: закрыть автоматически.
func (t *Tx) autoClose(e *env, sh *Shift) bool {
	endT := toTime(sh.Date, sh.ShiftEnd, e.org.Loc())
	if !e.now.After(endT.Add(time.Duration(e.org.Tracking.AutoCloseHours) * time.Hour)) {
		return false
	}
	at := e.now
	if sh.LastSeenAt != nil && sh.LastSeenAt.After(endT) {
		at = *sh.LastSeenAt
	}
	t.finishShift(e, sh, at, true)
	return true
}
