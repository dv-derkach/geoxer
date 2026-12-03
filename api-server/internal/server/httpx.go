package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// apiError — ошибка контракта: { "error": { code, message, details } }.
// Обработчики прерываются через panic(apiError) (см. fail), обёртка h превращает
// её в ответ. Так проверки в обработчиках занимают одну строку.
type apiError struct {
	status  int
	code    string
	message string
	details map[string]any
}

func (e apiError) Error() string { return e.code + ": " + e.message }

func fail(status int, code, message string, details ...map[string]any) {
	e := apiError{status: status, code: code, message: message}
	if len(details) > 0 {
		e.details = details[0]
	}
	panic(e)
}

func field(f string) map[string]any { return map[string]any{"field": f} }

// must — внутренняя ошибка (база и т. п.) → 500.
func must(err error) {
	if err != nil {
		panic(err)
	}
}

func notFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// ---------- Тело запроса ----------

// obj — JSON-объект тела запроса. Различает «поля нет» и «поле = null»,
// как `undefined` и `null` в контракте.
type obj map[string]json.RawMessage

func (o obj) Has(k string) bool { _, ok := o[k]; return ok }

func (o obj) Null(k string) bool { v, ok := o[k]; return ok && string(v) == "null" }

func (o obj) Str(k string) string {
	v, ok := o[k]
	if !ok {
		return ""
	}
	var s string
	if json.Unmarshal(v, &s) == nil {
		return s
	}
	var n json.Number
	if json.Unmarshal(v, &n) == nil {
		return n.String()
	}
	return ""
}

// StrP: нет поля или null → nil.
func (o obj) StrP(k string) *string {
	if !o.Has(k) || o.Null(k) {
		return nil
	}
	s := o.Str(k)
	return &s
}

func (o obj) Bool(k string) bool {
	var b bool
	json.Unmarshal(o[k], &b)
	return b
}

// Num: число и признак, что это действительно число.
func (o obj) Num(k string) (float64, bool) {
	var f float64
	if v, ok := o[k]; ok && json.Unmarshal(v, &f) == nil && string(v) != "null" && !strings.HasPrefix(string(v), "\"") {
		return f, true
	}
	return 0, false
}

func (o obj) Obj(k string) obj {
	var m obj
	if v, ok := o[k]; ok {
		json.Unmarshal(v, &m)
	}
	return m
}

func (o obj) Strings(k string) []string {
	var out []string
	json.Unmarshal(o[k], &out)
	return out
}

// ---------- Контекст запроса ----------

type reqCtx struct {
	context.Context
	s       *Server
	w       http.ResponseWriter
	r       *http.Request
	user    *User
	sidHash string
	body    obj
	status  int
	now     time.Time
}

func (c *reqCtx) param(k string) string { return c.r.PathValue(k) }
func (c *reqCtx) query(k string) string { return c.r.URL.Query().Get(k) }

func (c *reqCtx) setCookie(value string, maxAge int) {
	ck := &http.Cookie{Name: "geoxer_sid", Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: c.s.cfg.CookieSecure}
	if maxAge > 0 {
		ck.MaxAge = maxAge
	} else if maxAge < 0 {
		ck.MaxAge = -1
	}
	http.SetCookie(c.w, ck)
}

type handler func(c *reqCtx) any

const maxBody = 12 << 20

// h — обёртка обработчика: сессия, тело, ошибки, JSON-ответ.
func (s *Server) h(auth bool, fn handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := &reqCtx{Context: r.Context(), s: s, w: w, r: r, status: 200, now: s.clock.Now()}
		t0 := time.Now()
		defer func() {
			if rec := recover(); rec != nil {
				var ae apiError
				switch e := rec.(type) {
				case apiError:
					ae = e
				default:
					if err, ok := rec.(error); ok && errors.Is(err, context.Canceled) {
						return
					}
					log.Printf("ОШИБКА %s %s: %v\n%s", r.Method, r.URL.Path, rec, debug.Stack())
					ae = apiError{status: 500, code: "internal", message: "Ошибка сервера"}
				}
				body := map[string]any{"code": ae.code, "message": ae.message}
				if ae.details != nil {
					body["details"] = ae.details
				}
				writeJSON(w, ae.status, map[string]any{"error": body})
			}
			if s.verbose {
				log.Printf("%s %s (%d мс)", r.Method, r.URL.Path, time.Since(t0).Milliseconds())
			}
		}()
		c.user, c.sidHash = s.sessionUser(c, r)
		if auth && c.user == nil {
			fail(401, "unauthenticated", "Войдите заново")
		}
		if r.Method != http.MethodGet && r.Body != nil {
			data, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
			if err != nil {
				fail(400, "bad_request", "Не удалось прочитать запрос")
			}
			if len(data) > maxBody {
				fail(413, "too_large", "Слишком большой запрос")
			}
			if len(strings.TrimSpace(string(data))) > 0 {
				if err := json.Unmarshal(data, &c.body); err != nil {
					fail(400, "bad_json", "Некорректный JSON")
				}
			}
		}
		if c.body == nil {
			c.body = obj{}
		}
		out := fn(c)
		if out == nil || c.status == 204 {
			if c.status == 200 {
				c.status = 204
			}
			w.WriteHeader(c.status)
			return
		}
		writeJSON(w, c.status, out)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		log.Printf("json: %v", err)
		status, data = 500, []byte(`{"error":{"code":"internal","message":"Ошибка сервера"}}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(data)
}

// sessionUser — пользователь по cookie geoxer_sid или заголовку Authorization: Bearer
// (мобильное приложение).
func (s *Server) sessionUser(c context.Context, r *http.Request) (*User, string) {
	tok := ""
	if ck, err := r.Cookie("geoxer_sid"); err == nil {
		tok = ck.Value
	}
	if a := r.Header.Get("Authorization"); strings.HasPrefix(a, "Bearer ") {
		tok = strings.TrimPrefix(a, "Bearer ")
	}
	if tok == "" {
		return nil, ""
	}
	hash := hashToken(tok)
	var uid string
	err := s.db.QueryRow(c, `SELECT user_id FROM sessions WHERE token_hash = $1 AND expires_at > now()`, hash).Scan(&uid)
	if err != nil {
		return nil, ""
	}
	u, err := s.getUser(c, s.db, uid)
	if err != nil {
		return nil, ""
	}
	return u, hash
}

func (c *reqCtx) String() string { return fmt.Sprintf("%s %s", c.r.Method, c.r.URL.Path) }
