package server

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"geoxer/services/api-server/internal/geo"
)

// querier — пул или транзакция.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type User struct {
	ID                string
	Email             string
	Name              string
	PasswordHash      string
	Photo             *string
	PasswordChangedAt time.Time
}

// Work — рабочие настройки сотрудника и параметры смены: время с–до (секунды
// от полуночи), начало и конец маршрута (nil — «Произвольное»).
type Work struct {
	ShiftStart  int     `json:"shiftStart"`
	ShiftEnd    int     `json:"shiftEnd"`
	StartBaseID *string `json:"startBaseId"`
	EndBaseID   *string `json:"endBaseId"`
}

type Tracking struct {
	TrackRetentionDays int `json:"trackRetentionDays"`
	AutoCloseHours     int `json:"autoCloseHours"`
	DefaultServiceMin  int `json:"defaultServiceMin"`
}

type AlertSettings struct {
	DeviationM int `json:"deviationM"`
	LateMin    int `json:"lateMin"`
	OfflineMin int `json:"offlineMin"`
}

type Notifications struct {
	Deviation  bool `json:"deviation"`
	Late       bool `json:"late"`
	Failed     bool `json:"failed"`
	Autoclosed bool `json:"autoclosed"`
}

type Org struct {
	ID            string
	Name          string
	Color         int
	Logo          *string
	City          string
	Timezone      string
	OwnerID       *string
	CreatedAt     time.Time
	Defaults      Work
	Tracking      Tracking
	Alerts        AlertSettings
	Notifications Notifications
	loc           *time.Location
}

func (o *Org) Loc() *time.Location {
	if o.loc == nil {
		l, err := time.LoadLocation(o.Timezone)
		if err != nil {
			l = time.UTC
		}
		o.loc = l
	}
	return o.loc
}

func (o *Org) Offset(t time.Time) int {
	_, off := t.In(o.Loc()).Zone()
	return off / 60
}

type Member struct {
	OrgID    string
	UserID   string
	Role     string
	Status   string
	Work     Work
	JoinedAt time.Time
}

type Base struct {
	ID      string
	OrgID   string
	Number  int
	Name    string
	Address string
	Lat     float64
	Lng     float64
}

func (b *Base) Pos() geo.LatLng { return geo.LatLng{Lat: b.Lat, Lng: b.Lng} }

type Order struct {
	ID             string
	OrgID          string
	Date           string
	Number         int
	Address        string
	AddressExtra   *string
	Point          bool
	Lat, Lng       float64
	WindowFrom     *int
	WindowTo       *int
	Exact          bool
	ServiceMin     int
	Comment        *string
	Status         string
	ShiftID        *string
	SeqPos         *int
	InRoute        bool
	Seq            *int
	PlannedArrival *int
	ETA            *int
	LateSec        int
	LateAlerted    bool
	ArrivedAt      *time.Time
	CompletedAt    *time.Time
	FailReason     *string
	FailComment    *string
	FailPhoto      *string
	DoneComment    *string
	DonePhoto      *string
	CancelReason   *string
	CancelledAt    *time.Time
	CancelledBy    *string
	CreatedAt      time.Time
	CreatedBy      *string
}

func (o *Order) Pos() geo.LatLng { return geo.LatLng{Lat: o.Lat, Lng: o.Lng} }

func (o *Order) open() bool { return o.Status == "assigned" || o.Status == "enroute" }

func (o *Order) closed() bool {
	return o.Status == "done" || o.Status == "failed" || o.Status == "cancelled"
}

type Shift struct {
	ID           string
	OrgID        string
	Number       int
	Name         *string
	Date         string
	Status       string
	UserID       *string
	ShiftStart   int
	ShiftEnd     int
	StartBaseID  *string
	EndBaseID    *string
	CalculatedAt *time.Time
	Stale        bool
	StaleReason  *string
	CreatedAt    time.Time
	CreatedBy    *string
	SentAt       *time.Time
	CancelledAt  *time.Time
	StartedAt    *time.Time
	EndedAt      *time.Time
	AutoClosed   bool
	StartPos     *geo.LatLng
	Pos          *geo.LatLng
	LastSeenAt   *time.Time
	LegFrom      *geo.LatLng
	RemainingM   *float64
	EndETA       *int

	Orders []*Order // в порядке смены (seq_pos)
}

func (s *Shift) work() Work {
	return Work{ShiftStart: s.ShiftStart, ShiftEnd: s.ShiftEnd, StartBaseID: s.StartBaseID, EndBaseID: s.EndBaseID}
}

// ---------- Загрузка и запись ----------

func (s *Server) getUser(c context.Context, q querier, id string) (*User, error) {
	u := &User{}
	err := q.QueryRow(c, `SELECT id, email, name, password_hash, photo, password_changed_at FROM users WHERE id = $1`, id).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Photo, &u.PasswordChangedAt)
	return u, err
}

func (s *Server) userByEmail(c context.Context, q querier, email string) *User {
	u := &User{}
	err := q.QueryRow(c, `SELECT id, email, name, password_hash, photo, password_changed_at FROM users WHERE email = $1`, email).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Photo, &u.PasswordChangedAt)
	if notFound(err) {
		return nil
	}
	must(err)
	return u
}

// userNames — имена пользователей по id (для списков).
func (s *Server) users(c context.Context, q querier, ids []string) map[string]*User {
	out := map[string]*User{}
	if len(ids) == 0 {
		return out
	}
	rows, err := q.Query(c, `SELECT id, email, name, password_hash, photo, password_changed_at FROM users WHERE id = ANY($1)`, ids)
	must(err)
	defer rows.Close()
	for rows.Next() {
		u := &User{}
		must(rows.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Photo, &u.PasswordChangedAt))
		out[u.ID] = u
	}
	must(rows.Err())
	return out
}

const orgCols = `id, name, color, logo, city, timezone, owner_id, created_at, defaults, tracking, alerts, notifications`

func scanOrg(r pgx.Row) (*Org, error) {
	o := &Org{}
	err := r.Scan(&o.ID, &o.Name, &o.Color, &o.Logo, &o.City, &o.Timezone, &o.OwnerID, &o.CreatedAt, &o.Defaults, &o.Tracking, &o.Alerts, &o.Notifications)
	return o, err
}

func (s *Server) getOrg(c context.Context, q querier, id string) *Org {
	o, err := scanOrg(q.QueryRow(c, `SELECT `+orgCols+` FROM orgs WHERE id = $1`, id))
	if notFound(err) {
		return nil
	}
	must(err)
	return o
}

func (s *Server) saveOrg(c context.Context, q querier, o *Org) {
	_, err := q.Exec(c, `UPDATE orgs SET name=$2, color=$3, logo=$4, city=$5, timezone=$6, owner_id=$7, defaults=$8, tracking=$9, alerts=$10, notifications=$11 WHERE id=$1`,
		o.ID, o.Name, o.Color, o.Logo, o.City, o.Timezone, o.OwnerID, o.Defaults, o.Tracking, o.Alerts, o.Notifications)
	must(err)
}

func (s *Server) membership(c context.Context, q querier, orgID, userID string) *Member {
	m := &Member{}
	err := q.QueryRow(c, `SELECT org_id, user_id, role, status, work, joined_at FROM memberships WHERE org_id=$1 AND user_id=$2 AND status='active'`, orgID, userID).
		Scan(&m.OrgID, &m.UserID, &m.Role, &m.Status, &m.Work, &m.JoinedAt)
	if notFound(err) {
		return nil
	}
	must(err)
	return m
}

func (s *Server) members(c context.Context, q querier, orgID string, onlyActive bool) []*Member {
	rows, err := q.Query(c, `SELECT org_id, user_id, role, status, work, joined_at FROM memberships WHERE org_id=$1 AND ($2 = false OR status='active') ORDER BY joined_at, user_id`, orgID, onlyActive)
	must(err)
	defer rows.Close()
	var out []*Member
	for rows.Next() {
		m := &Member{}
		must(rows.Scan(&m.OrgID, &m.UserID, &m.Role, &m.Status, &m.Work, &m.JoinedAt))
		out = append(out, m)
	}
	must(rows.Err())
	return out
}

func (s *Server) bases(c context.Context, q querier, orgID string) []*Base {
	rows, err := q.Query(c, `SELECT id, org_id, number, name, address, lat, lng FROM bases WHERE org_id=$1 ORDER BY number`, orgID)
	must(err)
	defer rows.Close()
	var out []*Base
	for rows.Next() {
		b := &Base{}
		must(rows.Scan(&b.ID, &b.OrgID, &b.Number, &b.Name, &b.Address, &b.Lat, &b.Lng))
		out = append(out, b)
	}
	must(rows.Err())
	return out
}

func (s *Server) getBase(c context.Context, q querier, orgID, id string) *Base {
	b := &Base{}
	err := q.QueryRow(c, `SELECT id, org_id, number, name, address, lat, lng FROM bases WHERE org_id=$1 AND id=$2`, orgID, id).
		Scan(&b.ID, &b.OrgID, &b.Number, &b.Name, &b.Address, &b.Lat, &b.Lng)
	if notFound(err) {
		return nil
	}
	must(err)
	return b
}

const orderCols = `id, org_id, date, number, address, address_extra, point, lat, lng, window_from, window_to, exact, service_min, comment,
	status, shift_id, seq_pos, in_route, seq, planned_arrival, eta, late_sec, late_alerted, arrived_at, completed_at,
	fail_reason, fail_comment, fail_photo, done_comment, done_photo, cancel_reason, cancelled_at, cancelled_by, created_at, created_by`

func scanOrder(r pgx.Row) (*Order, error) {
	o := &Order{}
	err := r.Scan(&o.ID, &o.OrgID, &o.Date, &o.Number, &o.Address, &o.AddressExtra, &o.Point, &o.Lat, &o.Lng, &o.WindowFrom, &o.WindowTo,
		&o.Exact, &o.ServiceMin, &o.Comment, &o.Status, &o.ShiftID, &o.SeqPos, &o.InRoute, &o.Seq, &o.PlannedArrival, &o.ETA,
		&o.LateSec, &o.LateAlerted, &o.ArrivedAt, &o.CompletedAt, &o.FailReason, &o.FailComment, &o.FailPhoto, &o.DoneComment, &o.DonePhoto,
		&o.CancelReason, &o.CancelledAt, &o.CancelledBy, &o.CreatedAt, &o.CreatedBy)
	return o, err
}

func (s *Server) queryOrders(c context.Context, q querier, where string, args ...any) []*Order {
	rows, err := q.Query(c, `SELECT `+orderCols+` FROM orders WHERE `+where, args...)
	must(err)
	defer rows.Close()
	var out []*Order
	for rows.Next() {
		o, err := scanOrder(rows)
		must(err)
		out = append(out, o)
	}
	must(rows.Err())
	return out
}

func (s *Server) getOrder(c context.Context, q querier, orgID, id string) *Order {
	o, err := scanOrder(q.QueryRow(c, `SELECT `+orderCols+` FROM orders WHERE org_id=$1 AND id=$2`, orgID, id))
	if notFound(err) {
		return nil
	}
	must(err)
	return o
}

func (s *Server) insertOrder(c context.Context, q querier, o *Order) {
	_, err := q.Exec(c, `INSERT INTO orders (id, org_id, date, number, address, address_extra, point, lat, lng, window_from, window_to, exact,
		service_min, comment, status, created_at, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		o.ID, o.OrgID, o.Date, o.Number, o.Address, o.AddressExtra, o.Point, o.Lat, o.Lng, o.WindowFrom, o.WindowTo, o.Exact,
		o.ServiceMin, o.Comment, o.Status, o.CreatedAt, o.CreatedBy)
	must(err)
}

func (s *Server) saveOrder(c context.Context, q querier, o *Order) {
	_, err := q.Exec(c, `UPDATE orders SET date=$2, address=$3, address_extra=$4, point=$5, lat=$6, lng=$7, window_from=$8, window_to=$9, exact=$10,
		service_min=$11, comment=$12, status=$13, shift_id=$14, seq_pos=$15, in_route=$16, seq=$17, planned_arrival=$18, eta=$19, late_sec=$20,
		late_alerted=$21, arrived_at=$22, completed_at=$23, fail_reason=$24, fail_comment=$25, fail_photo=$26, done_comment=$27, done_photo=$28,
		cancel_reason=$29, cancelled_at=$30, cancelled_by=$31 WHERE id=$1`,
		o.ID, o.Date, o.Address, o.AddressExtra, o.Point, o.Lat, o.Lng, o.WindowFrom, o.WindowTo, o.Exact,
		o.ServiceMin, o.Comment, o.Status, o.ShiftID, o.SeqPos, o.InRoute, o.Seq, o.PlannedArrival, o.ETA, o.LateSec,
		o.LateAlerted, o.ArrivedAt, o.CompletedAt, o.FailReason, o.FailComment, o.FailPhoto, o.DoneComment, o.DonePhoto,
		o.CancelReason, o.CancelledAt, o.CancelledBy)
	must(err)
}

// nextOrderNumber — номер заказа в пределах дня организации.
func (s *Server) nextOrderNumber(c context.Context, q querier, orgID, date string) int {
	var n int
	must(q.QueryRow(c, `INSERT INTO order_counters (org_id, date, n) VALUES ($1, $2, 1)
		ON CONFLICT (org_id, date) DO UPDATE SET n = order_counters.n + 1 RETURNING n`, orgID, date).Scan(&n))
	return n
}

func (s *Server) addHistory(c context.Context, q querier, orderID string, at time.Time, title, subtitle, kind string) {
	_, err := q.Exec(c, `INSERT INTO order_history (order_id, at, title, subtitle, kind) VALUES ($1,$2,$3,$4,$5)`, orderID, at, title, subtitle, kind)
	must(err)
}

const shiftCols = `id, org_id, number, name, date, status, user_id, shift_start, shift_end, start_base_id, end_base_id, calculated_at, stale,
	stale_reason, created_at, created_by, sent_at, cancelled_at, started_at, ended_at, auto_closed, start_lat, start_lng, pos_lat, pos_lng,
	last_seen_at, leg_from_lat, leg_from_lng, remaining_m, end_eta`

func scanShift(r pgx.Row) (*Shift, error) {
	sh := &Shift{}
	var sLat, sLng, pLat, pLng, lLat, lLng *float64
	err := r.Scan(&sh.ID, &sh.OrgID, &sh.Number, &sh.Name, &sh.Date, &sh.Status, &sh.UserID, &sh.ShiftStart, &sh.ShiftEnd, &sh.StartBaseID,
		&sh.EndBaseID, &sh.CalculatedAt, &sh.Stale, &sh.StaleReason, &sh.CreatedAt, &sh.CreatedBy, &sh.SentAt, &sh.CancelledAt, &sh.StartedAt,
		&sh.EndedAt, &sh.AutoClosed, &sLat, &sLng, &pLat, &pLng, &sh.LastSeenAt, &lLat, &lLng, &sh.RemainingM, &sh.EndETA)
	sh.StartPos = mkPos(sLat, sLng)
	sh.Pos = mkPos(pLat, pLng)
	sh.LegFrom = mkPos(lLat, lLng)
	return sh, err
}

func mkPos(lat, lng *float64) *geo.LatLng {
	if lat == nil || lng == nil {
		return nil
	}
	return &geo.LatLng{Lat: *lat, Lng: *lng}
}

func latOf(p *geo.LatLng) *float64 {
	if p == nil {
		return nil
	}
	return &p.Lat
}

func lngOf(p *geo.LatLng) *float64 {
	if p == nil {
		return nil
	}
	return &p.Lng
}

// queryShifts — смены с их заказами.
func (s *Server) queryShifts(c context.Context, q querier, where string, args ...any) []*Shift {
	rows, err := q.Query(c, `SELECT `+shiftCols+` FROM shifts WHERE `+where, args...)
	must(err)
	var out []*Shift
	byID := map[string]*Shift{}
	var ids []string
	for rows.Next() {
		sh, err := scanShift(rows)
		must(err)
		out = append(out, sh)
		byID[sh.ID] = sh
		ids = append(ids, sh.ID)
	}
	rows.Close()
	must(rows.Err())
	if len(ids) > 0 {
		for _, o := range s.queryOrders(c, q, `shift_id = ANY($1) ORDER BY seq_pos, number`, ids) {
			sh := byID[*o.ShiftID]
			sh.Orders = append(sh.Orders, o)
		}
	}
	return out
}

func (s *Server) getShift(c context.Context, q querier, orgID, id string) *Shift {
	list := s.queryShifts(c, q, `org_id=$1 AND id=$2`, orgID, id)
	if len(list) == 0 {
		return nil
	}
	return list[0]
}

func (s *Server) insertShift(c context.Context, q querier, sh *Shift) {
	_, err := q.Exec(c, `INSERT INTO shifts (id, org_id, number, name, date, status, user_id, shift_start, shift_end, start_base_id, end_base_id,
		created_at, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		sh.ID, sh.OrgID, sh.Number, sh.Name, sh.Date, sh.Status, sh.UserID, sh.ShiftStart, sh.ShiftEnd, sh.StartBaseID, sh.EndBaseID, sh.CreatedAt, sh.CreatedBy)
	must(err)
}

// saveShift записывает смену и все её заказы.
func (s *Server) saveShift(c context.Context, q querier, sh *Shift) {
	_, err := q.Exec(c, `UPDATE shifts SET name=$2, date=$3, status=$4, user_id=$5, shift_start=$6, shift_end=$7, start_base_id=$8, end_base_id=$9,
		calculated_at=$10, stale=$11, stale_reason=$12, sent_at=$13, cancelled_at=$14, started_at=$15, ended_at=$16, auto_closed=$17,
		start_lat=$18, start_lng=$19, pos_lat=$20, pos_lng=$21, last_seen_at=$22, leg_from_lat=$23, leg_from_lng=$24, remaining_m=$25, end_eta=$26
		WHERE id=$1`,
		sh.ID, sh.Name, sh.Date, sh.Status, sh.UserID, sh.ShiftStart, sh.ShiftEnd, sh.StartBaseID, sh.EndBaseID,
		sh.CalculatedAt, sh.Stale, sh.StaleReason, sh.SentAt, sh.CancelledAt, sh.StartedAt, sh.EndedAt, sh.AutoClosed,
		latOf(sh.StartPos), lngOf(sh.StartPos), latOf(sh.Pos), lngOf(sh.Pos), sh.LastSeenAt, latOf(sh.LegFrom), lngOf(sh.LegFrom), sh.RemainingM, sh.EndETA)
	must(err)
	for _, o := range sh.Orders {
		s.saveOrder(c, q, o)
	}
}
