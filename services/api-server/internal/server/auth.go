package server

import (
	"context"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"geoxer/services/api-server/internal/geo"
	"geoxer/services/api-server/internal/mail"
)

// ---------- Пароли и сессии ----------

func hashPassword(p string) string {
	h, err := bcrypt.GenerateFromPassword([]byte(p), 10)
	must(err)
	return string(h)
}

func checkPassword(u *User, p string) bool {
	return bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(p)) == nil
}

func validPassword(p string) bool { return runes(p) >= 8 }

type loginState struct {
	fails       int
	lockedUntil time.Time
}

// newSession создаёт сессию; для веба ставит cookie, для приложения возвращает токен.
func (c *reqCtx) newSession(q querier, u *User, remember bool, client string) string {
	tok := newToken()
	ttl := c.s.cfg.SessionTTL
	if !remember {
		ttl = 24 * time.Hour
	}
	_, err := q.Exec(c, `INSERT INTO sessions (token_hash, user_id, client, created_at, expires_at) VALUES ($1,$2,$3,$4,$5)`,
		hashToken(tok), u.ID, client, time.Now(), time.Now().Add(ttl))
	must(err)
	if client == "web" {
		maxAge := 0
		if remember {
			maxAge = int(ttl.Seconds())
		}
		c.setCookie(tok, maxAge)
	}
	return tok
}

func (s *Server) myOrgs(c context.Context, q querier, userID string) []M {
	rows, err := q.Query(c, `SELECT m.role, m.status, `+prefixed("o", orgCols)+` FROM memberships m JOIN orgs o ON o.id = m.org_id
		WHERE m.user_id = $1 ORDER BY m.joined_at, o.name`, userID)
	must(err)
	defer rows.Close()
	out := []M{}
	for rows.Next() {
		var role, status string
		o := &Org{}
		must(rows.Scan(&role, &status, &o.ID, &o.Name, &o.Color, &o.Logo, &o.City, &o.Timezone, &o.OwnerID, &o.CreatedAt, &o.Defaults, &o.Tracking, &o.Alerts, &o.Notifications))
		out = append(out, orgDto(o, role, status))
	}
	must(rows.Err())
	return out
}

func prefixed(p, cols string) string {
	parts := strings.Split(cols, ",")
	for i, c := range parts {
		parts[i] = p + "." + strings.TrimSpace(c)
	}
	return strings.Join(parts, ", ")
}

func activeMemberships(orgs []M) []M {
	out := []M{}
	for _, o := range orgs {
		if o["status"] == "active" {
			out = append(out, M{"name": o["name"], "role": o["role"]})
		}
	}
	return out
}

// ---------- Сервер и вход ----------

func (s *Server) hServer(c *reqCtx) any {
	return M{"name": s.cfg.ServerName, "version": Version, "host": s.cfg.Host(), "time": isoT(c.now), "cities": geo.Cities,
		"registration": s.cfg.AllowRegistration, "demo": s.cfg.Demo, "devMailbox": s.cfg.Demo && !s.cfg.SMTP.Configured()}
}

func (s *Server) hLogin(c *reqCtx) any {
	email := normEmail(c.body.Str("email"))
	s.attemptsMu.Lock()
	st := s.attempts[email]
	if st == nil {
		st = &loginState{}
		s.attempts[email] = st
	}
	locked := time.Until(st.lockedUntil)
	s.attemptsMu.Unlock()
	if locked > 0 {
		fail(423, "locked", "Слишком много попыток", M{"retryAfterSec": int(locked.Seconds()) + 1})
	}
	u := s.userByEmail(c, s.db, email)
	if u == nil || !checkPassword(u, c.body.Str("password")) {
		s.attemptsMu.Lock()
		st.fails++
		fails := st.fails
		if fails >= 5 {
			st.lockedUntil = time.Now().Add(5 * time.Minute)
			st.fails = 0
		}
		s.attemptsMu.Unlock()
		if fails >= 5 {
			fail(423, "locked", "Слишком много попыток", M{"retryAfterSec": 300})
		}
		fail(401, "invalid_credentials", "Неверный email или пароль", M{"attemptsLeft": 5 - fails})
	}
	s.attemptsMu.Lock()
	delete(s.attempts, email)
	s.attemptsMu.Unlock()
	client := "web"
	if c.body.Str("client") == "app" {
		client = "app"
	}
	remember := !c.body.Has("remember") || c.body.Bool("remember")
	tok := c.newSession(s.db, u, remember, client)
	out := M{"user": meDto(u), "orgs": s.myOrgs(c, s.db, u.ID)}
	if client == "app" {
		out["token"] = tok
	}
	return out
}

func (s *Server) hLogout(c *reqCtx) any {
	_, err := s.db.Exec(c, `DELETE FROM sessions WHERE token_hash = $1`, c.sidHash)
	must(err)
	c.setCookie("", -1)
	return nil
}

func (s *Server) hSession(c *reqCtx) any {
	return M{"user": meDto(c.user), "orgs": s.myOrgs(c, s.db, c.user.ID)}
}

// ---------- Сброс пароля ----------

func (s *Server) issueReset(c context.Context, q querier, u *User, by string) {
	_, err := q.Exec(c, `UPDATE password_resets SET superseded = true WHERE user_id = $1 AND used_at IS NULL`, u.ID)
	must(err)
	tok := newToken()
	now := time.Now()
	_, err = q.Exec(c, `INSERT INTO password_resets (token_hash, user_id, created_at, expires_at) VALUES ($1,$2,$3,$4)`, hashToken(tok), u.ID, now, now.Add(time.Hour))
	must(err)
	paras := []string{"Здравствуйте, " + u.Name + "!", "Чтобы задать новый пароль для входа в Geoxer на сервере " + s.cfg.Host() + ", нажмите на кнопку. Ссылка действует 1 час и работает один раз."}
	if by != "" {
		paras[1] = by + " отправил(а) вам ссылку для сброса пароля Geoxer на сервере " + s.cfg.Host() + ". Ссылка действует 1 час и работает один раз."
	}
	s.mail.Send(s.mail.Letter("reset", u.Email, "Сброс пароля в Geoxer", "Сброс пароля", paras, "Задать новый пароль", "/reset/"+tok,
		"Если вы не просили сбросить пароль, просто проигнорируйте письмо: пароль останется прежним."))
}

func (s *Server) hResetRequest(c *reqCtx) any {
	email := normEmail(c.body.Str("email"))
	if !reEmail.MatchString(email) {
		fail(422, "validation", "Проверьте email", field("email"))
	}
	if u := s.userByEmail(c, s.db, email); u != nil {
		s.issueReset(c, s.db, u, "")
	}
	c.status = 202
	return M{"email": email, "resendAfterSec": 45}
}

func (s *Server) resetByToken(c context.Context, q querier, tok string) (string, string) {
	var uid string
	var exp time.Time
	var used *time.Time
	var superseded bool
	h := hashToken(tok)
	err := q.QueryRow(c, `SELECT user_id, expires_at, used_at, superseded FROM password_resets WHERE token_hash = $1`, h).Scan(&uid, &exp, &used, &superseded)
	if notFound(err) || superseded {
		fail(404, "link_invalid", "Ссылка не работает")
	}
	must(err)
	if used != nil {
		fail(410, "link_used", "Ссылка уже использована")
	}
	if time.Now().After(exp) {
		fail(410, "link_expired", "Ссылка устарела")
	}
	return uid, h
}

func (s *Server) hResetCheck(c *reqCtx) any {
	uid, _ := s.resetByToken(c, s.db, c.param("token"))
	u, err := s.getUser(c, s.db, uid)
	must(err)
	return M{"email": u.Email, "server": s.cfg.Host()}
}

func (s *Server) hResetConfirm(c *reqCtx) any {
	pw := c.body.Str("password")
	s.tx(c, "", func(t *Tx) {
		uid, h := s.resetByToken(c, t, c.param("token"))
		if !validPassword(pw) {
			fail(422, "password_weak", "Не короче 8 символов", field("password"))
		}
		_, err := t.Exec(c, `UPDATE users SET password_hash=$2, password_changed_at=$3 WHERE id=$1`, uid, hashPassword(pw), c.now)
		must(err)
		_, err = t.Exec(c, `UPDATE password_resets SET used_at = now() WHERE token_hash = $1`, h)
		must(err)
		// После смены пароля все сессии пользователя завершаются.
		_, err = t.Exec(c, `DELETE FROM sessions WHERE user_id = $1`, uid)
		must(err)
	})
	c.status = 204
	return nil
}

// ---------- Регистрация организации ----------

func (s *Server) nameTaken(c context.Context, q querier, name, exceptID string) bool {
	var taken bool
	must(q.QueryRow(c, `SELECT EXISTS (SELECT 1 FROM orgs WHERE lower(name) = lower($1) AND id <> $2)`, strings.TrimSpace(name), exceptID).Scan(&taken))
	return taken
}

func (s *Server) hCheckName(c *reqCtx) any {
	name := strings.TrimSpace(c.query("name"))
	return M{"name": name, "available": runes(name) >= 2 && !s.nameTaken(c, s.db, name, "")}
}

func (s *Server) hRegister(c *reqCtx) any {
	if !s.cfg.AllowRegistration {
		fail(403, "registration_closed", "Регистрация организаций на этом сервере закрыта")
	}
	orgName := strings.TrimSpace(c.body.Str("orgName"))
	email := normEmail(c.body.Str("email"))
	if runes(orgName) < 2 {
		fail(422, "validation", "Укажите название", field("orgName"))
	}
	if !reEmail.MatchString(email) {
		fail(422, "validation", "Проверьте email", field("email"))
	}
	if s.nameTaken(c, s.db, orgName, "") {
		fail(409, "name_taken", "Название уже занято на этом сервере", field("orgName"))
	}
	existing := s.userByEmail(c, s.db, email)
	tok := newToken()
	now := time.Now()
	_, err := s.db.Exec(c, `INSERT INTO registrations (token_hash, org_name, email, created_at, expires_at) VALUES ($1,$2,$3,$4,$5)`,
		hashToken(tok), orgName, email, now, now.Add(24*time.Hour))
	must(err)
	var m mail.Message
	if existing != nil {
		m = s.mail.Letter("register_existing", email, "Подтвердите создание организации «"+orgName+"»", "Создание организации «"+orgName+"»",
			[]string{"Здравствуйте, " + existing.Name + "!", "Вы начали регистрацию организации «" + orgName + "» на сервере Geoxer " + s.cfg.Host() + ". Учётная запись с этим email уже есть, поэтому новый пароль не нужен: подтвердите создание, и вы станете владельцем организации."},
			"Создать организацию", "/register/confirm/"+tok, "Ссылка действует 24 часа. Если это были не вы, просто проигнорируйте письмо.")
	} else {
		m = s.mail.Letter("register", email, "Подтвердите регистрацию и создание организации «"+orgName+"»", "Регистрация в Geoxer",
			[]string{"Здравствуйте!", "Вы начали регистрацию организации «" + orgName + "» на сервере Geoxer " + s.cfg.Host() + ". Перейдите по ссылке, чтобы задать имя и пароль и создать организацию. Вы станете её владельцем."},
			"Завершить регистрацию", "/register/confirm/"+tok, "Ссылка действует 24 часа. Если это были не вы, просто проигнорируйте письмо.")
	}
	m.Data = M{"orgName": orgName}
	s.mail.Send(m)
	c.status = 202
	return M{"email": email, "resendAfterSec": 45}
}

type registration struct {
	hash, orgName, email string
}

func (s *Server) regByToken(c context.Context, q querier, tok string) registration {
	r := registration{hash: hashToken(tok)}
	var exp time.Time
	var used *time.Time
	err := q.QueryRow(c, `SELECT org_name, email, expires_at, used_at FROM registrations WHERE token_hash=$1`, r.hash).Scan(&r.orgName, &r.email, &exp, &used)
	if notFound(err) {
		fail(404, "link_invalid", "Ссылка не работает")
	}
	must(err)
	if used != nil {
		fail(410, "link_used", "Ссылка уже использована")
	}
	if time.Now().After(exp) {
		fail(410, "link_expired", "Ссылка устарела")
	}
	return r
}

func (s *Server) hRegistrationGet(c *reqCtx) any {
	r := s.regByToken(c, s.db, c.param("token"))
	u := s.userByEmail(c, s.db, r.email)
	ms := []M{}
	if u != nil {
		ms = activeMemberships(s.myOrgs(c, s.db, u.ID))
	}
	return M{"orgName": r.orgName, "email": r.email, "accountExists": u != nil, "memberships": ms}
}

func defaultOrgSettings() (Work, Tracking, AlertSettings, Notifications) {
	return Work{ShiftStart: 9 * 3600, ShiftEnd: 18 * 3600},
		Tracking{TrackRetentionDays: 90, AutoCloseHours: 3, DefaultServiceMin: 5},
		AlertSettings{DeviationM: 300, LateMin: 15, OfflineMin: 10},
		Notifications{Deviation: true, Late: true, Failed: true, Autoclosed: false}
}

// createOrg — новая организация с владельцем.
func (s *Server) createOrg(c context.Context, q querier, name string, owner *User, city string, now time.Time) *Org {
	ci := geo.FindCity(city)
	if ci == nil {
		ci = geo.FindCity(geo.DefaultCity)
	}
	var count int
	must(q.QueryRow(c, `SELECT count(*) FROM orgs`).Scan(&count))
	d, tr, al, no := defaultOrgSettings()
	o := &Org{ID: newID("org"), Name: name, Color: count % len(palette), City: ci.City, Timezone: ci.Timezone, OwnerID: &owner.ID,
		CreatedAt: now, Defaults: d, Tracking: tr, Alerts: al, Notifications: no}
	_, err := q.Exec(c, `INSERT INTO orgs (id, name, color, logo, city, timezone, owner_id, created_at, defaults, tracking, alerts, notifications)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, o.ID, o.Name, o.Color, o.Logo, o.City, o.Timezone, o.OwnerID, o.CreatedAt, o.Defaults, o.Tracking, o.Alerts, o.Notifications)
	must(err)
	_, err = q.Exec(c, `INSERT INTO memberships (org_id, user_id, role, status, work, joined_at) VALUES ($1,$2,'owner','active',$3,$4)`, o.ID, owner.ID, o.Defaults, now)
	must(err)
	return o
}

func (s *Server) createUser(c context.Context, q querier, email, name, password string, now time.Time) *User {
	u := &User{ID: newID("usr"), Email: email, Name: name, PasswordHash: hashPassword(password), PasswordChangedAt: now}
	_, err := q.Exec(c, `INSERT INTO users (id, email, name, password_hash, password_changed_at, created_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		u.ID, u.Email, u.Name, u.PasswordHash, u.PasswordChangedAt, now)
	must(err)
	return u
}

func (s *Server) hRegistrationConfirm(c *reqCtx) any {
	var out M
	s.tx(c, "", func(t *Tx) {
		r := s.regByToken(c, t, c.param("token"))
		if s.nameTaken(c, t, r.orgName, "") {
			fail(409, "name_taken", "Название уже занято на этом сервере")
		}
		u := s.userByEmail(c, t, r.email)
		if u == nil {
			name := strings.TrimSpace(c.body.Str("name"))
			if runes(name) < 2 {
				fail(422, "validation", "Укажите имя", field("name"))
			}
			if !validPassword(c.body.Str("password")) {
				fail(422, "password_weak", "Не короче 8 символов", field("password"))
			}
			u = s.createUser(c, t, r.email, name, c.body.Str("password"), c.now)
		}
		o := s.createOrg(c, t, r.orgName, u, geo.DefaultCity, c.now)
		_, err := t.Exec(c, `UPDATE registrations SET used_at = now() WHERE token_hash = $1`, r.hash)
		must(err)
		c.newSession(t, u, true, "web")
		out = M{"org": orgDto(o, "owner", "active"), "user": meDto(u)}
	})
	c.status = 201
	return out
}

// ---------- Приглашения (публичная часть) ----------

type invitation struct {
	ID, Hash, OrgID, Email, Role, Status string
	Work                                 Work
	InvitedBy                            *string
	CreatedAt, ExpiresAt                 time.Time
}

const invCols = `id, token_hash, org_id, email, role, status, work, invited_by, created_at, expires_at`

func scanInv(r interface{ Scan(...any) error }) (*invitation, error) {
	i := &invitation{}
	err := r.Scan(&i.ID, &i.Hash, &i.OrgID, &i.Email, &i.Role, &i.Status, &i.Work, &i.InvitedBy, &i.CreatedAt, &i.ExpiresAt)
	return i, err
}

func (s *Server) inviteByToken(c *reqCtx, q querier, tok string) (*invitation, *Org) {
	inv, err := scanInv(q.QueryRow(c, `SELECT `+invCols+` FROM invitations WHERE token_hash = $1`, hashToken(tok)))
	if notFound(err) {
		fail(404, "invite_invalid", "Приглашение не найдено")
	}
	must(err)
	if inv.Status != "pending" {
		fail(410, "invite_revoked", "Приглашение больше не действует")
	}
	if c.now.After(inv.ExpiresAt) {
		fail(410, "invite_expired", "Приглашение устарело")
	}
	o := s.getOrg(c, q, inv.OrgID)
	if o == nil {
		fail(410, "invite_revoked", "Организация удалена")
	}
	return inv, o
}

func (s *Server) hInvitationGet(c *reqCtx) any {
	inv, o := s.inviteByToken(c, s.db, c.param("token"))
	u := s.userByEmail(c, s.db, inv.Email)
	var inviter any
	if inv.InvitedBy != nil {
		if iu, err := s.getUser(c, s.db, *inv.InvitedBy); err == nil {
			inviter = iu.Name
		}
	}
	ms := []M{}
	if u != nil {
		ms = activeMemberships(s.myOrgs(c, s.db, u.ID))
	}
	return M{"org": orgDto(o, inv.Role, "active"), "inviter": inviter, "role": inv.Role, "email": inv.Email, "accountExists": u != nil,
		"server": s.cfg.Host(), "serverUrl": s.cfg.PublicURL, "memberships": ms}
}

func (s *Server) hInvitationAccept(c *reqCtx) any {
	var out M
	var orgID string
	s.tx(c, "", func(t *Tx) {
		inv, o := s.inviteByToken(c, t, c.param("token"))
		orgID = o.ID
		u := s.userByEmail(c, t, inv.Email)
		if u == nil {
			name := strings.TrimSpace(c.body.Str("name"))
			if runes(name) < 2 {
				fail(422, "validation", "Укажите имя", field("name"))
			}
			if !validPassword(c.body.Str("password")) {
				fail(422, "password_weak", "Не короче 8 символов", field("password"))
			}
			u = s.createUser(c, t, inv.Email, name, c.body.Str("password"), c.now)
		}
		_, err := t.Exec(c, `INSERT INTO memberships (org_id, user_id, role, status, work, joined_at) VALUES ($1,$2,$3,'active',$4,$5)
			ON CONFLICT (org_id, user_id) DO UPDATE SET role = EXCLUDED.role, status = 'active', work = EXCLUDED.work`, o.ID, u.ID, inv.Role, inv.Work, c.now)
		must(err)
		_, err = t.Exec(c, `UPDATE invitations SET status = 'accepted' WHERE id = $1`, inv.ID)
		must(err)
		res := M{"org": orgDto(o, inv.Role, "active"), "role": inv.Role, "panelAccess": can.panel(inv.Role), "email": u.Email, "server": s.cfg.Host(), "serverUrl": s.cfg.PublicURL}
		if can.panel(inv.Role) {
			c.newSession(t, u, true, "web")
		} else if c.body.Str("client") == "app" {
			res["token"] = c.newSession(t, u, true, "app")
		}
		out = res
		t.emit(o.ID, "changed", M{"scope": "members"})
	})
	_ = orgID
	return out
}

// ---------- Профиль ----------

func (s *Server) hMe(c *reqCtx) any { return meDto(c.user) }

func (s *Server) hMePatch(c *reqCtx) any {
	u := c.user
	if c.body.Has("name") {
		name := strings.TrimSpace(c.body.Str("name"))
		if runes(name) < 2 {
			fail(422, "validation", "Укажите имя и фамилию", field("name"))
		}
		u.Name = name
	}
	if c.body.Has("photo") {
		p := c.body.StrP("photo")
		if p != nil {
			if !reImage.MatchString(*p) {
				fail(422, "validation", "JPG или PNG", field("photo"))
			}
			if float64(len(*p)) > 5*1024*1024*1.37 {
				fail(422, "file_too_large", "Файл больше 5 МБ", field("photo"))
			}
		}
		u.Photo = p
	}
	_, err := s.db.Exec(c, `UPDATE users SET name=$2, photo=$3 WHERE id=$1`, u.ID, u.Name, u.Photo)
	must(err)
	s.notifyMyOrgs(c, u.ID, "members")
	return meDto(u)
}

// notifyMyOrgs — имя или фото поменялись: панели организаций перечитают участников.
func (s *Server) notifyMyOrgs(c context.Context, userID, scope string) {
	rows, err := s.db.Query(c, `SELECT org_id FROM memberships WHERE user_id = $1 AND status = 'active'`, userID)
	must(err)
	defer rows.Close()
	for rows.Next() {
		var id string
		must(rows.Scan(&id))
		s.hub.publish(event{orgID: id, typ: "changed", data: M{"scope": scope}})
	}
}

func (s *Server) hMePassword(c *reqCtx) any {
	u := c.user
	if !checkPassword(u, c.body.Str("currentPassword")) {
		fail(422, "wrong_password", "Неверный текущий пароль", field("currentPassword"))
	}
	if !validPassword(c.body.Str("newPassword")) {
		fail(422, "password_weak", "Не короче 8 символов", field("newPassword"))
	}
	u.PasswordHash = hashPassword(c.body.Str("newPassword"))
	u.PasswordChangedAt = c.now
	_, err := s.db.Exec(c, `UPDATE users SET password_hash=$2, password_changed_at=$3 WHERE id=$1`, u.ID, u.PasswordHash, u.PasswordChangedAt)
	must(err)
	// Остальные сессии (в том числе в приложении) завершаются.
	_, err = s.db.Exec(c, `DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`, u.ID, c.sidHash)
	must(err)
	return meDto(u)
}
