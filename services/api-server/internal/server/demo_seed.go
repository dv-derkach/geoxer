package server

import (
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"strings"
	"time"

	"geoxer/services/api-server/internal/db"
	"geoxer/services/api-server/internal/geo"
	"geoxer/services/api-server/internal/mail"
)

// Демо-режим (GEOXER_DEMO=1): при запуске база очищается и заполняется
// «Северной почтой» (Оренбург) и ещё тремя организациями с настоящими
// адресами Оренбурга. Вчерашний день и
// сегодняшнее утро прокручиваются автопилотом (demo_pilot.go): он ведёт
// сотрудников по дорогам и шлёт точки через тот же движок, что и приложение.

const DemoPassword = "demo1234"
const demoOperator = "Анна Смирнова"

type seeder struct {
	s      *Server
	c      context.Context
	t      *Tx
	loc    *time.Location
	users  map[string]*User
	anna   *User
	pilot  *pilot
	joined int
}

func (d *seeder) at(date, hm string) time.Time {
	v, _ := parseHM(hm)
	return toTime(date, *v, d.loc)
}

func (d *seeder) user(email, name string) *User {
	u := &User{ID: newID("usr"), Email: email, Name: name, PasswordHash: demoHash, PasswordChangedAt: time.Date(2026, 10, 12, 9, 0, 0, 0, time.UTC)}
	_, err := d.t.Exec(d.c, `INSERT INTO users (id, email, name, password_hash, password_changed_at, created_at) VALUES ($1,$2,$3,$4,$5,$5)`,
		u.ID, u.Email, u.Name, u.PasswordHash, u.PasswordChangedAt)
	must(err)
	d.users[email] = u
	return u
}

var demoHash string

func (d *seeder) org(name string, color int, owner *User) *Org {
	_, tr, al, no := defaultOrgSettings()
	o := &Org{ID: newID("org"), Name: name, Color: color, City: "Оренбург", Timezone: "Asia/Yekaterinburg", OwnerID: &owner.ID,
		CreatedAt: time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC), Defaults: hmWork("08:00", "17:00", nil, nil), Tracking: tr, Alerts: al, Notifications: no}
	_, err := d.t.Exec(d.c, `INSERT INTO orgs (id, name, color, logo, city, timezone, owner_id, created_at, defaults, tracking, alerts, notifications)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, o.ID, o.Name, o.Color, o.Logo, o.City, o.Timezone, o.OwnerID, o.CreatedAt, o.Defaults, o.Tracking, o.Alerts, o.Notifications)
	must(err)
	return o
}

func hmWork(from, to string, start, end *Base) Work {
	a, _ := parseHM(from)
	b, _ := parseHM(to)
	w := Work{ShiftStart: *a, ShiftEnd: *b}
	if start != nil {
		w.StartBaseID = &start.ID
	}
	if end != nil {
		w.EndBaseID = &end.ID
	}
	return w
}

func (d *seeder) member(o *Org, u *User, role string, w *Work, status string) {
	work := o.Defaults
	if w != nil {
		work = *w
	}
	_, err := d.t.Exec(d.c, `INSERT INTO memberships (org_id, user_id, role, status, work, joined_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		o.ID, u.ID, role, status, work, time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC).Add(time.Duration(d.joined)*time.Minute))
	d.joined++
	must(err)
}

func (d *seeder) base(o *Org, n int, name, addr string) *Base {
	a := demoAddr[addr]
	b := &Base{ID: newID("base"), OrgID: o.ID, Number: n, Name: name, Address: a.Label, Lat: a.Lat, Lng: a.Lng}
	_, err := d.t.Exec(d.c, `INSERT INTO bases (id, org_id, number, name, address, lat, lng) VALUES ($1,$2,$3,$4,$5,$6,$7)`, b.ID, b.OrgID, b.Number, b.Name, b.Address, b.Lat, b.Lng)
	must(err)
	return b
}

type spec struct{ addr, extra, win string }

type orderOpts struct {
	created time.Time
	comment string
	point   *geo.LatLng
}

func (d *seeder) order(o *Org, date string, sp spec, op orderOpts) *Order {
	ord := &Order{ID: newID("ord"), OrgID: o.ID, Date: date, Number: d.s.nextOrderNumber(d.c, d.t, o.ID, date), ServiceMin: 5, Status: "created",
		CreatedAt: op.created, CreatedBy: &d.anna.ID, AddressExtra: strp(sp.extra), Comment: strp(op.comment)}
	if op.point != nil {
		ord.Address, ord.Point, ord.Lat, ord.Lng = "Точка на карте", true, geo.Round6(op.point.Lat), geo.Round6(op.point.Lng)
	} else {
		a, ok := demoAddr[sp.addr]
		if !ok {
			panic("нет адреса демо-данных: " + sp.addr)
		}
		ord.Address, ord.Lat, ord.Lng = a.Label, a.Lat, a.Lng
	}
	switch {
	case strings.HasPrefix(sp.win, "="):
		v, _ := parseHM(sp.win[1:])
		ord.WindowFrom, ord.WindowTo, ord.Exact = v, ptr(*v), true
	case sp.win != "":
		p := strings.Split(sp.win, "-")
		ord.WindowFrom, _ = parseHM(p[0])
		ord.WindowTo, _ = parseHM(p[1])
	}
	d.s.insertOrder(d.c, d.t, ord)
	d.s.addHistory(d.c, d.t, ord.ID, op.created, "Создан", demoOperator+", оператор", "created")
	return ord
}

type shiftOver struct {
	name, from, to string
	start, end     **Base // nil — из профиля; указатель на nil — «Произвольное»
}

func (d *seeder) shift(o *Org, who *User, date string, created time.Time, ov shiftOver) *Shift {
	w := o.Defaults
	if who != nil {
		if m := d.s.membership(d.c, d.t, o.ID, who.ID); m != nil {
			w = m.Work
		}
	}
	if ov.from != "" {
		v, _ := parseHM(ov.from)
		w.ShiftStart = *v
	}
	if ov.to != "" {
		v, _ := parseHM(ov.to)
		w.ShiftEnd = *v
	}
	if ov.start != nil {
		w.StartBaseID = nil
		if *ov.start != nil {
			w.StartBaseID = &(*ov.start).ID
		}
	}
	if ov.end != nil {
		w.EndBaseID = nil
		if *ov.end != nil {
			w.EndBaseID = &(*ov.end).ID
		}
	}
	sh := &Shift{ID: newID("sh"), OrgID: o.ID, Name: strp(ov.name), Date: date, Status: "draft", ShiftStart: w.ShiftStart, ShiftEnd: w.ShiftEnd,
		StartBaseID: w.StartBaseID, EndBaseID: w.EndBaseID, CreatedAt: created, CreatedBy: &d.anna.ID}
	if who != nil {
		sh.UserID = &who.ID
	}
	must(d.t.QueryRow(d.c, `UPDATE orgs SET shift_counter = shift_counter + 1 WHERE id = $1 RETURNING shift_counter`, o.ID).Scan(&sh.Number))
	d.s.insertShift(d.c, d.t, sh)
	return sh
}

func (d *seeder) env(o *Org, now time.Time) *env { return d.s.newEnv(d.c, d.t, o, now) }

// plan — заказы в смену, расчёт маршрута, отправка к выполнению.
func (d *seeder) plan(o *Org, sh *Shift, orders []*Order, attachAt, calcAt, sendAt time.Time) {
	for _, ord := range orders {
		d.t.attachOrder(d.env(o, attachAt), ord, sh, d.anna)
	}
	d.env(o, calcAt).replan(sh, true)
	sh.Status = "ready"
	sh.SentAt = ptr(sendAt)
	d.s.saveShift(d.c, d.t, sh)
}

func (d *seeder) inviteMail(inv *invitation, tok string, o *Org, existing bool) {
	kind := "invite"
	if existing {
		kind = "invite_existing"
	}
	d.s.mail.Store(mail.Message{ID: newID("mail"), Kind: kind, To: inv.Email, Subject: "Приглашение в организацию «" + o.Name + "»",
		Link: "/join/" + tok, CreatedAt: isoT(inv.CreatedAt), Data: M{"orgName": o.Name, "inviter": d.anna.Name, "role": inv.Role}})
}

func (d *seeder) invite(o *Org, email string, w Work, created, expires time.Time, existing bool) {
	tok := newToken()
	inv := &invitation{ID: newID("inv"), Hash: hashToken(tok), OrgID: o.ID, Email: email, Role: "employee", Status: "pending", Work: w,
		InvitedBy: &d.anna.ID, CreatedAt: created, ExpiresAt: expires}
	_, err := d.t.Exec(d.c, `INSERT INTO invitations (`+invCols+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		inv.ID, inv.Hash, inv.OrgID, inv.Email, inv.Role, inv.Status, inv.Work, inv.InvitedBy, inv.CreatedAt, inv.ExpiresAt)
	must(err)
	d.inviteMail(inv, tok, o, existing)
}

func photoStub(addr string) string {
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="640" height="480" viewBox="0 0 640 480"><rect width="640" height="480" fill="#CBD5E1"/><rect x="200" y="120" width="240" height="260" fill="#94A3B8"/><rect x="290" y="250" width="60" height="130" fill="#64748B"/><text x="320" y="70" font-family="sans-serif" font-size="28" text-anchor="middle" fill="#334155">%s</text></svg>`, addr)
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

// DemoSetup — очистить базу, заполнить демо-данными и прокрутить вчера и утро.
// Затем автопилот продолжает в реальном (виртуальном) времени через AddTickHook.
func (s *Server) DemoSetup(ctx context.Context) error {
	t0 := time.Now()
	if err := db.Reset(ctx, s.db); err != nil {
		return err
	}
	demoHash = hashPassword(DemoPassword)
	p := newPilot(s)
	var err error
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				err = fmt.Errorf("демо-данные: %v", rec)
			}
		}()
		s.demoSeed(ctx, p)
	}()
	if err != nil {
		return err
	}
	s.AddTickHook(p.tick)
	log.Printf("демо-данные готовы за %.1f с (вход: a.smirnova@sevpochta.ru / %s)", time.Since(t0).Seconds(), DemoPassword)
	return nil
}

func (s *Server) demoSeed(ctx context.Context, p *pilot) {
	loc, _ := time.LoadLocation("Asia/Yekaterinburg")
	now := s.clock.Now()
	today := dateOf(now, loc)
	yesterday := addDays(today, -1)
	var sp *Org
	var b1, b2 *Base
	U := map[string]*User{}

	// ---------- Пользователи, организации, вчерашний день ----------
	s.tx(ctx, "", func(t *Tx) {
		d := &seeder{s: s, c: ctx, t: t, loc: loc, users: map[string]*User{}, pilot: p}
		for _, x := range [][2]string{
			{"a.smirnova@sevpochta.ru", "Анна Смирнова"}, {"s.kuznetsov@sevpochta.ru", "Сергей Кузнецов"}, {"i.lebedeva@sevpochta.ru", "Ирина Лебедева"},
			{"n.orlov@sevpochta.ru", "Николай Орлов"}, {"i.petrov@sevpochta.ru", "Иван Петров"}, {"m.kozlova@sevpochta.ru", "Мария Козлова"},
			{"d.novikov@sevpochta.ru", "Дмитрий Новиков"}, {"o.sidorov@sevpochta.ru", "Олег Сидоров"}, {"e.volkova@sevpochta.ru", "Елена Волкова"},
			{"s.morozov@sevpochta.ru", "Сергей Морозов"}, {"o.lebedeva@sevpochta.ru", "Ольга Лебедева"}, {"p.orlov@sevpochta.ru", "Павел Орлов"},
			{"a.belov@sevpochta.ru", "Алексей Белов"}, {"s.grigoreva@sevpochta.ru", "Светлана Григорьева"}, {"a.belov@mail.ru", "Андрей Белов"},
		} {
			U[strings.Split(x[0], "@")[0]+"@"+strings.Split(x[0], "@")[1]] = d.user(x[0], x[1])
		}
		u := func(login string) *User {
			for k, v := range U {
				if strings.HasPrefix(k, login+"@sevpochta") {
					return v
				}
			}
			panic(login)
		}
		d.anna = u("a.smirnova")
		kuz, irina, nik := u("s.kuznetsov"), u("i.lebedeva"), u("n.orlov")
		ivan, maria, dmitry, oleg := u("i.petrov"), u("m.kozlova"), u("d.novikov"), u("o.sidorov")
		elena, sergey, olga, pavel := u("e.volkova"), u("s.morozov"), u("o.lebedeva"), u("p.orlov")
		alexey, svetlana := u("a.belov"), u("s.grigoreva")
		belovMail := U["a.belov@mail.ru"]

		sp = d.org("Северная почта", 0, kuz)
		b1 = d.base(sp, 1, "Отделение на Пролетарской", "ул. Садовая, 12")
		b2 = d.base(sp, 2, "Склад на Туркестанской", "ул. Заводская, 3")
		sp.Defaults = hmWork("08:00", "17:00", b1, nil)
		d.s.saveOrg(ctx, t, sp)
		d.member(sp, kuz, "owner", nil, "active")
		d.member(sp, irina, "admin", nil, "active")
		d.member(sp, d.anna, "operator", nil, "active")
		d.member(sp, nik, "analyst", nil, "active")
		for _, e := range []struct {
			u        *User
			from, to string
			s, e     *Base
		}{
			{ivan, "08:00", "17:00", b1, nil}, {maria, "09:00", "18:00", b2, b2}, {dmitry, "09:00", "18:00", b1, b1}, {oleg, "08:00", "17:00", nil, nil},
			{elena, "10:00", "19:00", b1, b1}, {sergey, "12:00", "21:00", b2, nil}, {olga, "07:00", "11:00", b1, nil}, {pavel, "08:00", "17:00", b1, nil},
			{alexey, "10:00", "19:00", nil, nil}, {svetlana, "08:00", "14:00", b1, nil},
		} {
			w := hmWork(e.from, e.to, e.s, e.e)
			d.member(sp, e.u, "employee", &w, "active")
		}

		bk := d.org("Быстрый курьер", 1, belovMail)
		bkb := d.base(bk, 1, "Склад на Вокзальной", "ул. Вокзальная, 10")
		bk.Defaults = hmWork("09:00", "18:00", bkb, nil)
		d.s.saveOrg(ctx, t, bk)
		d.member(bk, belovMail, "owner", nil, "active")
		d.member(bk, d.anna, "admin", nil, "active")
		d.member(bk, kuz, "operator", nil, "active")

		gd := d.org("Городская доставка", 2, irina)
		d.member(gd, d.anna, "employee", nil, "active")
		d.member(gd, irina, "owner", nil, "active")

		rs := d.org("Ромашка-Сервис", 5, belovMail)
		d.member(rs, belovMail, "owner", nil, "active")
		d.member(rs, d.anna, "operator", nil, "removed")

		d.invite(sp, "o.mironova@sevpochta.ru", hmWork("09:00", "18:00", b1, nil), now.Add(-time.Hour), now.Add(7*24*time.Hour-time.Hour), false)
		d.invite(sp, "a.belov@mail.ru", hmWork("09:00", "18:00", b2, b2), now.Add(-48*time.Hour), now.Add(5*24*time.Hour), true)

		// ---------- Вчера ----------
		yOrders := func(who *User, specs []spec, startHM string, sc script) {
			sh := d.shift(sp, who, yesterday, d.at(yesterday, "07:20"), shiftOver{})
			var list []*Order
			for _, x := range specs {
				list = append(list, d.order(sp, yesterday, x, orderOpts{created: d.at(yesterday, "07:30")}))
			}
			d.plan(sp, sh, list, d.at(yesterday, "07:40"), d.at(yesterday, "07:40"), d.at(yesterday, "07:42"))
			sc.startAt = d.at(yesterday, startHM)
			p.add(sh, sc)
		}
		yOrders(ivan, []spec{{"ул. Лесная, 9", "", ""}, {"ул. Мира, 31", "", "10:00-10:30"}, {"ул. Гагарина, 4", "", "11:00-11:30"}, {"ул. Пушкина, 18", "", ""},
			{"ул. Кирова, 40", "", "12:30-13:00"}, {"ул. Советская, 11", "", ""}}, "08:04", script{})
		yOrders(maria, []spec{{"ул. Строителей, 22", "", ""}, {"ул. Вокзальная, 40", "", ""}, {"ул. Молодёжная, 12", "", ""}, {"Складская, 14", "", ""}}, "09:02", script{})
		yOrders(elena, []spec{{"ул. Тверская, 30", "", ""}, {"ул. Школьная, 8", "", ""}, {"ул. Парковая, 14", "", "13:00-14:00"}}, "10:03", script{})
		// У Светланы сел телефон: точки перестали приходить, смену закрыл сервер.
		yOrders(svetlana, []spec{{"ул. Чехова, 25", "", ""}, {"пер. Почтовый, 9", "", ""}, {"ул. Садовая, 40", "", ""}}, "08:05", script{
			offline: &span{d.at(yesterday, "08:30"), d.at(yesterday, "23:59")},
			pauses:  []span{{d.at(yesterday, "08:30"), d.at(yesterday, "08:30").Add(15 * time.Hour)}},
		})
	})
	p.run(ctx, toTime(yesterday, 6*3600, loc), toTime(today, 6*3600, loc))

	// ---------- Сегодня ----------
	s.tx(ctx, "", func(t *Tx) {
		d := &seeder{s: s, c: ctx, t: t, loc: loc, users: U, pilot: p, anna: U["a.smirnova@sevpochta.ru"]}
		sp = s.getOrg(ctx, t, sp.ID)
		u := func(login string) *User { return U[login+"@sevpochta.ru"] }
		created := d.at(today, "06:30")
		mk := func(specs []spec, op orderOpts) []*Order {
			if op.created.IsZero() {
				op.created = created
			}
			var out []*Order
			for _, x := range specs {
				out = append(out, d.order(sp, today, x, op))
			}
			return out
		}
		plan := func(who *User, orders []*Order, startHM string, sc script, ov shiftOver) *Shift {
			sh := d.shift(sp, who, today, d.at(today, "06:40"), ov)
			d.plan(sp, sh, orders, d.at(today, "06:45"), d.at(today, "06:50"), d.at(today, "06:55"))
			sc.startAt = d.at(today, startHM)
			p.add(sh, sc)
			return sh
		}
		setComment := func(o *Order, c string) {
			o.Comment = &c
			s.saveOrder(ctx, t, o)
		}

		ivanOrders := mk([]spec{{"ул. Ленина, 45", "кв. 12", ""}, {"пр. Мира, 8", "", "10:30-11:00"}, {"ул. Гагарина, 17", "", "11:30-12:00"},
			{"ул. Пушкина, 3", "офис 210", "12:00-12:15"}, {"ул. Кирова, 22", "", ""}, {"ул. Советская, 5", "", "=13:30"}}, orderOpts{})
		setComment(ivanOrders[3], "Вход со двора, 2 этаж")
		plan(u("i.petrov"), ivanOrders, "08:02", script{pace: 0.62, detour: &detour{span{now.Add(-28 * time.Minute), now.Add(-16 * time.Minute)}, 420}}, shiftOver{})

		mariaOrders := mk([]spec{{"ул. Мичурина, 30", "", ""}, {"Складская, 1", "ворота 3", ""}, {"ул. Заречная, 40", "", ""}, {"ул. Строителей, 7", "", ""},
			{"ул. Вокзальная, 22", "", "14:00-15:00"}, {"ул. Молодёжная, 30", "", ""}, {"ул. Заводская, 30", "", ""}}, orderOpts{})
		setComment(mariaOrders[0], "Посылка 2 кг")
		plan(u("m.kozlova"), mariaOrders, "08:57", script{fail: map[int]failSpec{mariaOrders[0].Number: {"нет дома",
			"Звонил в домофон и по телефону, не открыли. Соседи говорят, уехали до вечера.", true}}}, shiftOver{})

		dmitryOrders := mk([]spec{{"пр. Победы, 120", "", "11:00-11:30"}, {"ул. Строителей, 70", "", "12:00-14:00"}, {"ул. Тверская, 12", "", ""},
			{"ул. Чехова, 60", "", "12:00-12:30"}, {"ул. Молодёжная, 4", "", ""}, {"ул. Вокзальная, 5", "", ""}, {"ул. Парковая, 40", "", "15:00-16:00"},
			{"ул. Школьная, 30", "", ""}}, orderOpts{})
		// Дмитрий стоит в пробке: к «сейчас» отстаёт почти на полчаса.
		plan(u("d.novikov"), dmitryOrders, "09:01", script{pauses: []span{{now.Add(-26 * time.Minute), now.Add(8 * time.Minute)}}}, shiftOver{})

		olegOrders := mk([]spec{{"ул. Ленина, 12", "", ""}, {"пр. Мира, 20", "", ""}, {"ул. Гагарина, 8", "", "11:00-12:00"}, {"ул. Пушкина, 14", "", ""},
			{"ул. Кирова, 9", "", "13:00-14:00"}}, orderOpts{})
		plan(u("o.sidorov"), olegOrders, "08:03", script{offline: &span{now.Add(-12 * time.Minute), now.Add(30 * time.Minute)}}, shiftOver{})

		elenaOrders := mk([]spec{{"ул. Садовая, 60", "", ""}, {"ул. Тверская, 50", "", "11:30-12:30"}, {"ул. Школьная, 14", "", ""}, {"ул. Парковая, 8", "", ""},
			{"пер. Почтовый, 30", "", "15:00-16:00"}, {"ул. Чехова, 6", "", ""}}, orderOpts{})
		plan(u("e.volkova"), elenaOrders, "10:00", script{}, shiftOver{})

		sergeyOrders := mk([]spec{{"ул. Чехова, 90", "", ""}, {"ул. Ленина, 102", "", "13:00-14:00"}, {"пр. Победы, 15", "", ""}, {"ул. Пушкина, 27", "", "15:00-16:00"},
			{"ул. Кирова, 3", "", ""}}, orderOpts{})
		// Сергей сегодня стартует с Базы 1, а не со своей Базы 2: параметр смены.
		plan(u("s.morozov"), sergeyOrders, "12:04", script{}, shiftOver{start: &b1})

		olgaOrders := mk([]spec{{"ул. Садовая, 8", "", ""}, {"пер. Почтовый, 12", "", ""}, {"ул. Тверская, 6", "", ""}, {"ул. Ленина, 88", "", ""}, {"ул. Чехова, 40", "", ""}}, orderOpts{})
		plan(u("o.lebedeva"), olgaOrders, "07:02", script{fail: map[int]failSpec{olgaOrders[3].Number: {"адрес не найден", "Такого корпуса нет, охрана не знает.", false}}}, shiftOver{})

		// Черновик: Павел работает сегодня с 12:00 до 20:00 (в профиле 08:00–17:00).
		// После расчёта в смену добавили заказ, маршрут устарел.
		pavelShift := d.shift(sp, u("p.orlov"), today, d.at(today, "10:55"), shiftOver{from: "12:00", to: "20:00"})
		pavelOrders := mk([]spec{{"ул. Садовая, 25", "", "13:00-14:00"}, {"пер. Почтовый, 2", "кв. 5", ""}, {"ул. Тверская, 20", "", ""}, {"ул. Ленина, 70", "", ""}},
			orderOpts{created: d.at(today, "10:30")})
		for _, o := range pavelOrders {
			t.attachOrder(d.env(sp, d.at(today, "10:58")), o, pavelShift, d.anna)
		}
		d.env(sp, d.at(today, "11:02")).replan(pavelShift, true)
		s.saveShift(ctx, t, pavelShift)

		// Черновик без исполнителя и без заказов.
		var free *Base
		d.shift(sp, nil, today, d.at(today, "11:10"), shiftOver{name: "Вечерняя Заречная", from: "16:00", to: "21:00", start: &b2, end: &free})

		// Без смены
		center := geo.LatLng{Lat: 51.7682, Lng: 55.0970}
		pt := geo.Offset(center, 650, -480)
		un0 := d.order(sp, today, spec{"ул. Чехова, 14", "", "14:00-15:00"}, orderOpts{created: d.at(today, "10:40"), comment: "Домофон 14, позвонить за 10 минут"})
		_ = un0
		d.order(sp, today, spec{}, orderOpts{created: d.at(today, "10:42"), point: &pt})
		un2 := d.order(sp, today, spec{"ул. Лесная, 9", "кв. 40", "=16:00"}, orderOpts{created: d.at(today, "10:44")})
		d.order(sp, today, spec{"пер. Почтовый, 2", "", ""}, orderOpts{created: d.at(today, "10:50")})
		// Заказ добавили в смену Павла уже после расчёта маршрута.
		t.attachOrder(d.env(sp, d.at(today, "11:15")), un2, pavelShift, d.anna)

		// Завтра: заказы есть, смен ещё нет. Послезавтра у Светланы черновик смены.
		tomorrow := addDays(today, 1)
		for _, x := range []spec{{"ул. Мира, 31", "", ""}, {"ул. Гагарина, 4", "", "11:00-12:00"}, {"ул. Кирова, 40", "", ""}, {"ул. Строителей, 22", "", "14:00-16:00"},
			{"ул. Школьная, 8", "", ""}, {"ул. Парковая, 14", "", ""}} {
			d.order(sp, tomorrow, x, orderOpts{created: d.at(today, "09:00")})
		}
		d.shift(sp, u("s.grigoreva"), addDays(today, 2), d.at(today, "09:20"), shiftOver{})

		// Отменённый
		c := d.order(sp, today, spec{"ул. Заречная, 4", "", "13:00-14:00"}, orderOpts{created: created})
		c.Status = "cancelled"
		c.CancelReason = ptr("Клиент перенёс на завтра")
		c.CancelledAt = ptr(d.at(today, "09:30"))
		c.CancelledBy = ptr("оператор")
		s.saveOrder(ctx, t, c)
		s.addHistory(ctx, t, c.ID, d.at(today, "09:30"), "Отменён", demoOperator+" · Клиент перенёс на завтра", "cancel")
	})
	// Прокрутка утра до «сейчас» (часы идут, пока крутим, — догоняем).
	p.run(ctx, toTime(today, 6*3600, loc), s.clock.Now())
	_, err := s.db.Exec(ctx, `UPDATE alerts SET ack = true WHERE at < $1`, s.clock.Now().Add(-40*time.Minute))
	must(err)
}
