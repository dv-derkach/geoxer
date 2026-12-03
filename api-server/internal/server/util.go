package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ---------- Идентификаторы и токены ----------

func newID(prefix string) string {
	b := make([]byte, 6)
	rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

// newToken — случайный токен для ссылок из писем и сессий. В базе хранится только хеш.
func newToken() string {
	b := make([]byte, 24)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// ---------- Время ----------
// Даты дня — YYYY-MM-DD в часовом поясе организации, время суток — секунды от полуночи.

func dateOf(t time.Time, loc *time.Location) string { return t.In(loc).Format("2006-01-02") }

func secOf(t time.Time, loc *time.Location) int {
	l := t.In(loc)
	return l.Hour()*3600 + l.Minute()*60 + l.Second()
}

func toTime(date string, sec int, loc *time.Location) time.Time {
	d, err := time.ParseInLocation("2006-01-02", date, loc)
	if err != nil {
		return time.Time{}
	}
	return d.Add(time.Duration(sec) * time.Second).UTC()
}

func addDays(date string, n int) string {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return d.AddDate(0, 0, n).Format("2006-01-02")
}

var reHM = regexp.MustCompile(`^(\d{1,2}):(\d{2})$`)
var reDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func validDate(s string) bool {
	if !reDate.MatchString(s) {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// parseHM: "" → nil, ошибка формата → err.
func parseHM(s string) (*int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	m := reHM.FindStringSubmatch(s)
	if m == nil {
		return nil, fmt.Errorf("bad time")
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	if h > 23 || mi > 59 {
		return nil, fmt.Errorf("bad time")
	}
	v := h*3600 + mi*60
	return &v, nil
}

func fmtHM(sec int) string {
	s := ((sec + 30) / 60) * 60
	h := (s / 3600) % 24
	m := (s % 3600) / 60
	return fmt.Sprintf("%02d:%02d", h, m)
}

func fmtHMp(sec *int) *string {
	if sec == nil {
		return nil
	}
	s := fmtHM(*sec)
	return &s
}

func iso(t *time.Time) *string {
	if t == nil || t.IsZero() {
		return nil
	}
	s := t.UTC().Format("2006-01-02T15:04:05.000Z")
	return &s
}

func isoT(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

func ptr[T any](v T) *T { return &v }

func ms(t time.Time) int64 { return t.UnixMilli() }

// ---------- Тексты ----------

var reEmail = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func normEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func initials(name string) string {
	parts := strings.FieldsFunc(strings.TrimSpace(name), func(r rune) bool { return unicode.IsSpace(r) || r == '-' })
	out := ""
	for i := 0; i < len(parts) && i < 2; i++ {
		r, _ := utf8.DecodeRuneInString(parts[i])
		out += string(unicode.ToUpper(r))
	}
	return out
}

func pad2(n int) string { return fmt.Sprintf("%02d", n) }

func runes(s string) int { return utf8.RuneCountInString(s) }

func strp(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func ruDate(date string) string {
	p := strings.Split(date, "-")
	if len(p) != 3 {
		return date
	}
	return p[2] + "." + p[1] + "." + p[0]
}

// ---------- Роли ----------

var roleOrder = []string{"employee", "analyst", "operator", "admin", "owner"}

func rank(role string) int {
	for i, r := range roleOrder {
		if r == role {
			return i + 1
		}
	}
	return 0
}

func validRole(r string) bool { return rank(r) > 0 }

var can = struct {
	panel, dispatch, manageMembers, settings, deleteOrg func(string) bool
}{
	panel:         func(r string) bool { return rank(r) >= rank("analyst") },
	dispatch:      func(r string) bool { return rank(r) >= rank("operator") },
	manageMembers: func(r string) bool { return rank(r) >= rank("operator") },
	settings:      func(r string) bool { return rank(r) >= rank("admin") },
	deleteOrg:     func(r string) bool { return r == "owner" },
}

func assignableRoles(role string) []string {
	out := []string{}
	for _, r := range roleOrder {
		if r != "owner" && rank(r) < rank(role) {
			out = append(out, r)
		}
	}
	return out
}

var roleLabel = map[string]string{"owner": "владелец", "admin": "администратор", "operator": "оператор", "analyst": "аналитик", "employee": "сотрудник"}

var palette = [][2]string{
	{"#DBEAFE", "#1E40AF"},
	{"#FCE7F3", "#9D174D"},
	{"#FFEDD5", "#9A3412"},
	{"#DCFCE7", "#166534"},
	{"#EDE9FE", "#5B21B6"},
	{"#E2E8F0", "#475569"},
}
