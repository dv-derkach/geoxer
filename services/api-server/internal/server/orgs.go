package server

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"geoxer/services/api-server/internal/geo"
)

var reImage = regexp.MustCompile(`^data:image/(png|jpe?g|webp);base64,`)
var reLogo = regexp.MustCompile(`^data:image/(png|jpe?g);base64,`)

// orgAccess — организация из пути и права текущего пользователя.
type orgAccess struct {
	o     *Org
	m     *Member
	today string
}

func (s *Server) orgCtx(c *reqCtx, q querier, need string) orgAccess {
	o := s.getOrg(c, q, c.param("orgId"))
	if o == nil {
		fail(404, "org_not_found", "Организация не найдена")
	}
	m := s.membership(c, q, o.ID, c.user.ID)
	if m == nil {
		fail(403, "not_member", "Вы не состоите в этой организации")
	}
	if !can.panel(m.Role) {
		fail(403, "panel_forbidden", "Роль «Сотрудник» работает только в мобильном приложении")
	}
	ok := true
	switch need {
	case "dispatch":
		ok = can.dispatch(m.Role)
	case "manageMembers":
		ok = can.manageMembers(m.Role)
	case "settings":
		ok = can.settings(m.Role)
	case "deleteOrg":
		ok = can.deleteOrg(m.Role)
	}
	if !ok {
		fail(403, "forbidden", "Недостаточно прав")
	}
	return orgAccess{o: o, m: m, today: dateOf(c.now, o.Loc())}
}

func (s *Server) orgFull(c *reqCtx, o *Org, m *Member) M {
	out := orgDto(o, m.Role, "active")
	var owner any
	if o.OwnerID != nil {
		if u, err := s.getUser(c, s.db, *o.OwnerID); err == nil {
			owner = M{"id": u.ID, "name": u.Name}
		}
	}
	out["timezone"] = o.Timezone
	out["city"] = o.City
	out["center"] = cityCenter(o)
	out["utcOffsetMin"] = o.Offset(c.now)
	out["owner"] = owner
	out["defaults"] = workDto(o.Defaults)
	out["tracking"] = o.Tracking
	out["alerts"] = o.Alerts
	out["notifications"] = o.Notifications
	out["permissions"] = M{"dispatch": can.dispatch(m.Role), "manageMembers": can.manageMembers(m.Role), "settings": can.settings(m.Role),
		"deleteOrg": can.deleteOrg(m.Role), "assignableRoles": assignableRoles(m.Role)}
	return out
}

func (s *Server) hOrgGet(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "")
	return s.orgFull(c, a.o, a.m)
}

// workIn — проверка и разбор рабочих настроек (Work) поверх base.
func (s *Server) workIn(c context.Context, q querier, orgID string, w obj, base Work) Work {
	out := base
	if w == nil {
		return out
	}
	for _, k := range []string{"shiftStart", "shiftEnd"} {
		if w.Has(k) {
			v, err := parseHM(w.Str(k))
			if err != nil || v == nil {
				fail(422, "validation", "Время в формате ЧЧ:ММ", field(k))
			}
			if k == "shiftStart" {
				out.ShiftStart = *v
			} else {
				out.ShiftEnd = *v
			}
		}
	}
	if out.ShiftEnd <= out.ShiftStart {
		fail(422, "validation", "Конец смены должен быть позже начала", field("shiftEnd"))
	}
	for _, k := range []string{"startBaseId", "endBaseId"} {
		if !w.Has(k) {
			continue
		}
		id := w.StrP(k)
		if id != nil && s.getBase(c, q, orgID, *id) == nil {
			fail(422, "validation", "База не найдена", field(k))
		}
		if k == "startBaseId" {
			out.StartBaseID = id
		} else {
			out.EndBaseID = id
		}
	}
	return out
}

// tryFail — выполнить проверку и вернуть её ошибку, не прерывая обработчик.
func tryFail(fn func()) (e *apiError) {
	defer func() {
		if r := recover(); r != nil {
			ae, ok := r.(apiError)
			if !ok {
				panic(r)
			}
			e = &ae
		}
	}()
	fn()
	return nil
}

func (s *Server) hOrgPatch(c *reqCtx) any {
	var out M
	a := s.orgCtx(c, s.db, "settings")
	s.tx(c, a.o.ID, func(t *Tx) {
		o := s.getOrg(c, t, a.o.ID)
		b := c.body
		var errs []M
		next := *o
		if b.Has("name") {
			n := strings.TrimSpace(b.Str("name"))
			switch {
			case runes(n) < 2:
				errs = append(errs, M{"field": "name", "message": "Укажите название"})
			case !strings.EqualFold(n, o.Name) && s.nameTaken(c, t, n, o.ID):
				errs = append(errs, M{"field": "name", "message": "Название уже занято на этом сервере"})
			}
			next.Name = n
		}
		if b.Has("city") {
			if ci := geo.FindCity(b.Str("city")); ci == nil {
				errs = append(errs, M{"field": "city", "message": "Выберите город из списка"})
			} else {
				next.City, next.Timezone = ci.City, ci.Timezone
			}
		}
		if b.Has("logo") {
			l := b.StrP("logo")
			switch {
			case l != nil && !reLogo.MatchString(*l):
				errs = append(errs, M{"field": "logo", "message": "PNG или JPG"})
			case l != nil && float64(len(*l)) > 2*1024*1024*1.37:
				errs = append(errs, M{"field": "logo", "message": "Файл больше 2 МБ"})
			}
			next.Logo = l
		}
		if b.Has("defaults") {
			if e := tryFail(func() { next.Defaults = s.workIn(c, t, o.ID, b.Obj("defaults"), o.Defaults) }); e != nil {
				f, _ := e.details["field"].(string)
				errs = append(errs, M{"field": "defaults." + f, "message": e.message})
			}
		}
		type rng struct {
			lo, hi int
			msg    string
			dst    *int
		}
		ranges := map[string]rng{
			"tracking.trackRetentionDays": {1, 3650, "Не меньше 1 дня", &next.Tracking.TrackRetentionDays},
			"tracking.autoCloseHours":     {1, 24, "От 1 до 24 часов", &next.Tracking.AutoCloseHours},
			"tracking.defaultServiceMin":  {0, 240, "От 0 до 240 минут", &next.Tracking.DefaultServiceMin},
			"alerts.deviationM":           {50, 5000, "От 50 до 5000 м", &next.Alerts.DeviationM},
			"alerts.lateMin":              {1, 240, "От 1 до 240 минут", &next.Alerts.LateMin},
			"alerts.offlineMin":           {1, 240, "От 1 до 240 минут", &next.Alerts.OfflineMin},
		}
		for _, grp := range []string{"tracking", "alerts"} {
			g := b.Obj(grp)
			keys := make([]string, 0, len(g))
			for k := range g {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				r, ok := ranges[grp+"."+k]
				if !ok {
					continue
				}
				n, isNum := g.Num(k)
				if !isNum || n != math.Trunc(n) || int(n) < r.lo || int(n) > r.hi {
					errs = append(errs, M{"field": grp + "." + k, "message": r.msg})
					continue
				}
				*r.dst = int(n)
			}
		}
		if n := b.Obj("notifications"); n != nil {
			for k := range n {
				switch k {
				case "deviation":
					next.Notifications.Deviation = n.Bool(k)
				case "late":
					next.Notifications.Late = n.Bool(k)
				case "failed":
					next.Notifications.Failed = n.Bool(k)
				case "autoclosed":
					next.Notifications.Autoclosed = n.Bool(k)
				}
			}
		}
		if len(errs) > 0 {
			fail(422, "validation", "Проверьте поля", M{"errors": errs})
		}
		next.loc = nil
		s.saveOrg(c, t, &next)
		t.emit(o.ID, "changed", M{"scope": "org"})
		out = s.orgFull(c, &next, a.m)
	})
	return out
}

func (s *Server) hOrgImpact(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "deleteOrg")
	var orders, bases, members int
	must(s.db.QueryRow(c, `SELECT (SELECT count(*) FROM orders WHERE org_id=$1), (SELECT count(*) FROM bases WHERE org_id=$1),
		(SELECT count(*) FROM memberships WHERE org_id=$1 AND status='active')`, a.o.ID).Scan(&orders, &bases, &members))
	return M{"orders": orders, "bases": bases, "members": members, "trackRetentionDays": a.o.Tracking.TrackRetentionDays}
}

func (s *Server) hOrgDelete(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "deleteOrg")
	if strings.TrimSpace(c.body.Str("confirmName")) != a.o.Name {
		fail(422, "validation", "Название не совпадает", field("confirmName"))
	}
	if !checkPassword(c.user, c.body.Str("password")) {
		fail(422, "wrong_password", "Неверный пароль", field("password"))
	}
	s.tx(c, a.o.ID, func(t *Tx) {
		_, err := t.Exec(c, `DELETE FROM orgs WHERE id = $1`, a.o.ID)
		must(err)
		t.emit(a.o.ID, "changed", M{"scope": "org", "deleted": true})
	})
	c.status = 204
	return nil
}

// ---------- Базы ----------

func (s *Server) baseUsage(c context.Context, q querier, b *Base) []M {
	out := []M{}
	for _, m := range s.members(c, q, b.OrgID, true) {
		if m.Role != "employee" {
			continue
		}
		st := m.Work.StartBaseID != nil && *m.Work.StartBaseID == b.ID
		en := m.Work.EndBaseID != nil && *m.Work.EndBaseID == b.ID
		if st || en {
			u, _ := s.getUser(c, q, m.UserID)
			out = append(out, M{"id": m.UserID, "name": u.Name, "start": st, "end": en})
		}
	}
	return out
}

func (s *Server) baseDto(c context.Context, q querier, b *Base) M {
	return M{"id": b.ID, "number": b.Number, "name": b.Name, "address": b.Address, "lat": b.Lat, "lng": b.Lng, "usedBy": s.baseUsage(c, q, b)}
}

func (s *Server) basesDto(c context.Context, q querier, orgID string) []M {
	out := []M{}
	for _, b := range s.bases(c, q, orgID) {
		out = append(out, s.baseDto(c, q, b))
	}
	return out
}

func (s *Server) hBases(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "")
	return M{"items": s.basesDto(c, s.db, a.o.ID)}
}

func baseIn(b obj, cur *Base) Base {
	out := Base{}
	if cur != nil {
		out = *cur
	}
	if b.Has("name") || cur == nil {
		out.Name = strings.TrimSpace(b.Str("name"))
	}
	if b.Has("address") || cur == nil {
		out.Address = strings.TrimSpace(b.Str("address"))
	}
	if runes(out.Name) < 2 {
		fail(422, "validation", "Укажите название", field("name"))
	}
	lat, okLat := b.Num("lat")
	lng, okLng := b.Num("lng")
	if b.Has("lat") || b.Has("lng") || cur == nil {
		if !okLat || !okLng {
			fail(422, "validation", "Выберите адрес или поставьте точку на карте", field("address"))
		}
		out.Lat, out.Lng = lat, lng
	}
	if out.Address == "" {
		out.Address = fmt.Sprintf("%.4f, %.4f", out.Lat, out.Lng)
	}
	return out
}

func (s *Server) hBaseCreate(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "settings")
	var out M
	s.tx(c, a.o.ID, func(t *Tx) {
		v := baseIn(c.body, nil)
		var num int
		must(t.QueryRow(c, `SELECT coalesce(max(number), 0) + 1 FROM bases WHERE org_id = $1`, a.o.ID).Scan(&num))
		v.ID, v.OrgID, v.Number = newID("base"), a.o.ID, num
		_, err := t.Exec(c, `INSERT INTO bases (id, org_id, number, name, address, lat, lng) VALUES ($1,$2,$3,$4,$5,$6,$7)`, v.ID, v.OrgID, v.Number, v.Name, v.Address, v.Lat, v.Lng)
		must(err)
		t.emit(a.o.ID, "changed", M{"scope": "bases"})
		out = s.baseDto(c, t, &v)
	})
	c.status = 201
	return out
}

func (s *Server) hBasePatch(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "settings")
	var out M
	s.tx(c, a.o.ID, func(t *Tx) {
		b := s.getBase(c, t, a.o.ID, c.param("baseId"))
		if b == nil {
			fail(404, "not_found", "База не найдена")
		}
		v := baseIn(c.body, b)
		moved := v.Lat != b.Lat || v.Lng != b.Lng
		_, err := t.Exec(c, `UPDATE bases SET name=$2, address=$3, lat=$4, lng=$5 WHERE id=$1`, b.ID, v.Name, v.Address, v.Lat, v.Lng)
		must(err)
		if moved {
			t.touchShiftsWithBase(c, a.o, a.today, b.ID, fmt.Sprintf("База %d перенесена", b.Number), nil)
		}
		t.emit(a.o.ID, "changed", M{"scope": "bases"})
		out = s.baseDto(c, t, &v)
	})
	return out
}

func (s *Server) hBaseDelete(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "settings")
	s.tx(c, a.o.ID, func(t *Tx) {
		b := s.getBase(c, t, a.o.ID, c.param("baseId"))
		if b == nil {
			fail(404, "not_found", "База не найдена")
		}
		used := s.baseUsage(c, t, b)
		if len(used) > 0 && !c.body.Has("replacement") {
			fail(409, "base_in_use", "База указана у сотрудников", M{"usedBy": used})
		}
		repl := c.body.StrP("replacement")
		var to *string
		if repl != nil && *repl != "free" {
			if *repl == b.ID || s.getBase(c, t, a.o.ID, *repl) == nil {
				fail(422, "validation", "База для замены не найдена")
			}
			to = repl
		}
		swap := func(p *string) *string {
			if p != nil && *p == b.ID {
				return to
			}
			return p
		}
		for _, m := range s.members(c, t, a.o.ID, false) {
			w := m.Work
			w.StartBaseID, w.EndBaseID = swap(w.StartBaseID), swap(w.EndBaseID)
			if w != m.Work {
				_, err := t.Exec(c, `UPDATE memberships SET work=$3 WHERE org_id=$1 AND user_id=$2`, m.OrgID, m.UserID, w)
				must(err)
			}
		}
		o := s.getOrg(c, t, a.o.ID)
		o.Defaults.StartBaseID, o.Defaults.EndBaseID = swap(o.Defaults.StartBaseID), swap(o.Defaults.EndBaseID)
		s.saveOrg(c, t, o)
		touched := s.queryShifts(c, t, `org_id=$1 AND date >= $2 AND status IN ('draft','ready','active') AND (start_base_id=$3 OR end_base_id=$3)`, a.o.ID, a.today, b.ID)
		for _, sh := range touched {
			if sh.StartBaseID != nil && *sh.StartBaseID == b.ID && sh.Status != "active" {
				sh.StartBaseID = to
			}
			if sh.EndBaseID != nil && *sh.EndBaseID == b.ID {
				sh.EndBaseID = to
			}
		}
		_, err := t.Exec(c, `DELETE FROM bases WHERE id = $1`, b.ID)
		must(err)
		t.touchShiftsWithBase(c, o, a.today, "", fmt.Sprintf("База %d удалена", b.Number), touched)
		t.emit(a.o.ID, "changed", M{"scope": "bases"})
	})
	c.status = 204
	return nil
}

// touchShiftsWithBase — у смен изменилась база: маршрут не пересчитываем сами,
// только помечаем устаревшим.
func (t *Tx) touchShiftsWithBase(c context.Context, o *Org, today, baseID, reason string, list []*Shift) {
	if list == nil {
		list = t.s.queryShifts(c, t, `org_id=$1 AND date >= $2 AND status IN ('draft','ready','active') AND (start_base_id=$3 OR end_base_id=$3)`, o.ID, today, baseID)
	}
	e := t.s.newEnv(c, t, o, t.s.clock.Now())
	for _, sh := range list {
		markStale(sh, reason)
		e.computeEta(sh, false)
		t.s.saveShift(c, t, sh)
	}
	if len(list) > 0 {
		t.emit(o.ID, "changed", M{"scope": "routes"})
	}
}

// ---------- Участники ----------

// shiftState — колонка «Смена»: идущая смена, иначе ближайшая назначенная, иначе «Нет смен».
func (v *view) shiftState(userID string, mine []*Shift) M {
	loc := v.org.Loc()
	today := dateOf(v.now, loc)
	for _, sh := range mine {
		if sh.Status == "active" {
			st := "active"
			if liveStatus(v.org, sh, v.now) == "offline" {
				st = "offline"
			}
			return M{"state": st, "shift": v.shiftBrief(sh), "date": sh.Date, "from": fmtHM(sh.ShiftStart), "to": fmtHM(sh.ShiftEnd), "since": iso(sh.StartedAt)}
		}
	}
	nowSec := secOf(v.now, loc)
	var next *Shift
	for _, sh := range mine {
		if !openShift[sh.Status] || !(sh.Date > today || (sh.Date == today && sh.ShiftEnd > nowSec)) {
			continue
		}
		if next == nil || sh.Date < next.Date || (sh.Date == next.Date && sh.ShiftStart < next.ShiftStart) {
			next = sh
		}
	}
	if next != nil {
		return M{"state": "upcoming", "shift": v.shiftBrief(next), "date": next.Date, "from": fmtHM(next.ShiftStart), "to": fmtHM(next.ShiftEnd), "since": nil}
	}
	for _, sh := range mine {
		if sh.Date == addDays(today, -1) && sh.AutoClosed {
			return M{"state": "none", "autoclosedYesterday": true, "shift": v.shiftBrief(sh), "since": iso(sh.EndedAt)}
		}
	}
	return M{"state": "none", "shift": nil, "since": nil}
}

func (s *Server) memberDto(v *view, m *Member, me *Member, u *User, shifts []*Shift) M {
	var shift any
	if m.Role == "employee" {
		var mine []*Shift
		for _, sh := range shifts {
			if sh.UserID != nil && *sh.UserID == m.UserID {
				mine = append(mine, sh)
			}
		}
		shift = v.shiftState(m.UserID, mine)
	}
	return M{"userId": u.ID, "name": u.Name, "email": u.Email, "initials": initials(u.Name), "photo": u.Photo, "role": m.Role,
		"isMe": u.ID == me.UserID, "isOwner": v.org.OwnerID != nil && *v.org.OwnerID == u.ID, "work": workDto(m.Work), "shift": shift,
		"manageable": u.ID != me.UserID && rank(m.Role) < rank(me.Role)}
}

func inviteDto(inv *invitation, now time.Time) M {
	st := inv.Status
	if now.After(inv.ExpiresAt) {
		st = "expired"
	}
	return M{"id": inv.ID, "email": inv.Email, "role": inv.Role, "work": workDto(inv.Work), "createdAt": isoT(inv.CreatedAt), "expiresAt": isoT(inv.ExpiresAt), "status": st}
}

// memberShifts — смены сотрудников, нужные для колонки «Смена».
func (s *Server) memberShifts(c context.Context, q querier, o *Org, today string) []*Shift {
	return s.queryShifts(c, q, `org_id=$1 AND user_id IS NOT NULL AND (status='active' OR (status IN ('draft','ready') AND date >= $2) OR (date = $3 AND auto_closed))`,
		o.ID, today, addDays(today, -1))
}

func (s *Server) hMembers(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "")
	v := s.newView(c, s.db, a.o, c.now)
	ms := s.members(c, s.db, a.o.ID, true)
	ids := make([]string, len(ms))
	for i, m := range ms {
		ids[i] = m.UserID
	}
	users := s.users(c, s.db, ids)
	for k, u := range users {
		v.users[k] = u
	}
	shifts := s.memberShifts(c, s.db, a.o, a.today)
	items := []M{}
	for _, m := range ms {
		items = append(items, s.memberDto(v, m, a.m, users[m.UserID], shifts))
	}
	rows, err := s.db.Query(c, `SELECT `+invCols+` FROM invitations WHERE org_id=$1 AND status='pending' ORDER BY created_at`, a.o.ID)
	must(err)
	defer rows.Close()
	invs := []M{}
	for rows.Next() {
		inv, err := scanInv(rows)
		must(err)
		invs = append(invs, inviteDto(inv, c.now))
	}
	return M{"items": items, "invitations": invs}
}

func checkAssignable(myRole, role string) {
	if !validRole(role) || role == "owner" {
		fail(422, "validation", "Неизвестная роль", field("role"))
	}
	ok := false
	for _, r := range assignableRoles(myRole) {
		if r == role {
			ok = true
		}
	}
	if !ok {
		fail(403, "forbidden", "Можно назначать только роли ниже вашей", field("role"))
	}
}

func (s *Server) inviteMail(inv *invitation, tok string, o *Org, inviter *User, existing bool) {
	role := roleLabel[inv.Role]
	paras := []string{"Здравствуйте!", inviter.Name + " приглашает вас в организацию «" + o.Name + "» в Geoxer на сервере " + s.cfg.Host() + ". Ваша роль — " + role + "."}
	button := "Принять приглашение"
	if existing {
		paras = append(paras, "У вас уже есть учётная запись на этом сервере: достаточно нажать «Присоединиться».")
		button = "Присоединиться"
	} else if inv.Role == "employee" {
		paras = append(paras, "Перейдите по ссылке, задайте имя и пароль и продолжите в мобильном приложении Geoxer.")
	} else {
		paras = append(paras, "Перейдите по ссылке, чтобы задать имя и пароль и войти в веб-панель.")
	}
	kind := "invite"
	if existing {
		kind = "invite_existing"
	}
	m := s.mail.Letter(kind, inv.Email, "Приглашение в организацию «"+o.Name+"»", "Приглашение в «"+o.Name+"»", paras, button, "/join/"+tok,
		"Ссылка действует 7 дней и работает один раз.")
	m.Data = M{"orgName": o.Name, "inviter": inviter.Name, "role": inv.Role}
	s.mail.Send(m)
}

func (s *Server) hInvite(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "manageMembers")
	var out M
	s.tx(c, a.o.ID, func(t *Tx) {
		email := normEmail(c.body.Str("email"))
		if !reEmail.MatchString(email) {
			fail(422, "validation", "Проверьте email", field("email"))
		}
		role := c.body.Str("role")
		if role == "" {
			role = "employee"
		}
		checkAssignable(a.m.Role, role)
		u := s.userByEmail(c, t, email)
		if u != nil && s.membership(c, t, a.o.ID, u.ID) != nil {
			fail(409, "already_member", u.Name+" с этим email уже состоит в «"+a.o.Name+"»", M{"field": "email", "name": u.Name})
		}
		_, err := t.Exec(c, `UPDATE invitations SET status='revoked' WHERE org_id=$1 AND email=$2 AND status='pending'`, a.o.ID, email)
		must(err)
		tok := newToken()
		inv := &invitation{ID: newID("inv"), Hash: hashToken(tok), OrgID: a.o.ID, Email: email, Role: role, Status: "pending",
			Work: s.workIn(c, t, a.o.ID, c.body.Obj("work"), a.o.Defaults), InvitedBy: &c.user.ID, CreatedAt: c.now, ExpiresAt: c.now.Add(7 * 24 * time.Hour)}
		_, err = t.Exec(c, `INSERT INTO invitations (`+invCols+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			inv.ID, inv.Hash, inv.OrgID, inv.Email, inv.Role, inv.Status, inv.Work, inv.InvitedBy, inv.CreatedAt, inv.ExpiresAt)
		must(err)
		s.inviteMail(inv, tok, a.o, c.user, u != nil)
		t.emit(a.o.ID, "changed", M{"scope": "members"})
		out = inviteDto(inv, c.now)
	})
	c.status = 201
	return out
}

func (s *Server) pendingInvite(c *reqCtx, q querier, orgID string) *invitation {
	inv, err := scanInv(q.QueryRow(c, `SELECT `+invCols+` FROM invitations WHERE id=$1 AND org_id=$2 AND status='pending'`, c.param("invId"), orgID))
	if notFound(err) {
		fail(404, "not_found", "Приглашение не найдено")
	}
	must(err)
	return inv
}

func (s *Server) hInviteResend(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "manageMembers")
	var out M
	s.tx(c, a.o.ID, func(t *Tx) {
		inv := s.pendingInvite(c, t, a.o.ID)
		tok := newToken()
		inv.Hash = hashToken(tok)
		inv.ExpiresAt = c.now.Add(7 * 24 * time.Hour)
		_, err := t.Exec(c, `UPDATE invitations SET token_hash=$2, expires_at=$3 WHERE id=$1`, inv.ID, inv.Hash, inv.ExpiresAt)
		must(err)
		s.inviteMail(inv, tok, a.o, c.user, s.userByEmail(c, t, inv.Email) != nil)
		out = inviteDto(inv, c.now)
	})
	return out
}

func (s *Server) hInviteRevoke(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "manageMembers")
	s.tx(c, a.o.ID, func(t *Tx) {
		inv := s.pendingInvite(c, t, a.o.ID)
		_, err := t.Exec(c, `UPDATE invitations SET status='revoked' WHERE id=$1`, inv.ID)
		must(err)
		t.emit(a.o.ID, "changed", M{"scope": "members"})
	})
	c.status = 204
	return nil
}

func (s *Server) targetMember(c *reqCtx, q querier, a orgAccess) *Member {
	t := s.membership(c, q, a.o.ID, c.param("userId"))
	if t == nil {
		fail(404, "not_found", "Участник не найден")
	}
	if t.UserID == c.user.ID {
		fail(403, "forbidden", "Свою роль менять нельзя")
	}
	if rank(t.Role) >= rank(a.m.Role) {
		fail(403, "forbidden", "Можно менять только роли ниже вашей")
	}
	return t
}

func (s *Server) hMemberPatch(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "manageMembers")
	var out M
	s.tx(c, a.o.ID, func(t *Tx) {
		m := s.targetMember(c, t, a)
		if c.body.Has("role") {
			checkAssignable(a.m.Role, c.body.Str("role"))
			m.Role = c.body.Str("role")
		}
		// Рабочее время из профиля подставляется в новые смены; созданные смены не меняются.
		if c.body.Has("work") {
			m.Work = s.workIn(c, t, a.o.ID, c.body.Obj("work"), m.Work)
		}
		_, err := t.Exec(c, `UPDATE memberships SET role=$3, work=$4 WHERE org_id=$1 AND user_id=$2`, m.OrgID, m.UserID, m.Role, m.Work)
		must(err)
		t.emit(a.o.ID, "changed", M{"scope": "members"})
		v := s.newView(c, t, a.o, c.now)
		u, _ := s.getUser(c, t, m.UserID)
		out = s.memberDto(v, m, a.m, u, s.memberShifts(c, t, a.o, a.today))
	})
	return out
}

func (s *Server) hMemberDelete(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "manageMembers")
	s.tx(c, a.o.ID, func(t *Tx) {
		m := s.targetMember(c, t, a)
		_, err := t.Exec(c, `UPDATE memberships SET status='removed' WHERE org_id=$1 AND user_id=$2`, m.OrgID, m.UserID)
		must(err)
		// Его будущие смены остаются, но без исполнителя (и снова становятся черновиками).
		_, err = t.Exec(c, `UPDATE shifts SET user_id = NULL, status = CASE WHEN status='ready' THEN 'draft' ELSE status END
			WHERE org_id=$1 AND user_id=$2 AND status IN ('draft','ready')`, a.o.ID, m.UserID)
		must(err)
		_, err = t.Exec(c, `DELETE FROM sessions s WHERE s.user_id = $1 AND s.client = 'app' AND NOT EXISTS (
			SELECT 1 FROM memberships x WHERE x.user_id = $1 AND x.status = 'active')`, m.UserID)
		must(err)
		t.emit(a.o.ID, "changed", M{"scope": "members"})
		t.emit(a.o.ID, "changed", M{"scope": "routes"})
	})
	c.status = 204
	return nil
}

func (s *Server) hMemberReset(c *reqCtx) any {
	a := s.orgCtx(c, s.db, "manageMembers")
	m := s.targetMember(c, s.db, a)
	u, err := s.getUser(c, s.db, m.UserID)
	must(err)
	s.issueReset(c, s.db, u, c.user.Name)
	c.status = 202
	return M{"email": u.Email, "expiresInMin": 60}
}
