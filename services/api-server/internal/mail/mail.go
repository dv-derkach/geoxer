// Package mail — письма Geoxer через внешний SMTP-сервер (из конфига).
// Своего почтового сервера и перехватчика писем нет. Только в демо-режиме без
// SMTP письма печатаются в журнал и видны на странице /dev/mail панели.
package mail

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"html"
	"log"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"sync"
	"time"

	"geoxer/services/api-server/internal/config"
)

// Message — письмо.
type Message struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	To        string         `json:"to"`
	Subject   string         `json:"subject"`
	Link      string         `json:"link"` // путь ссылки (/join/…), для журнала демо-режима
	CreatedAt string         `json:"createdAt"`
	Data      map[string]any `json:"data,omitempty"`
	Text      string         `json:"-"`
	HTML      string         `json:"-"`
}

// Sender отправляет письма.
type Sender struct {
	cfg  config.SMTP
	base string // адрес сервера для ссылок

	mu  sync.Mutex
	box []Message // демо-режим без SMTP
}

func New(cfg config.SMTP, publicURL string) *Sender {
	return &Sender{cfg: cfg, base: strings.TrimRight(publicURL, "/")}
}

// URL — полная ссылка для письма.
func (s *Sender) URL(path string) string { return s.base + path }

// Mailbox — письма, которые демо-режим не отправил, а сохранил.
func (s *Sender) Mailbox() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Message(nil), s.box...)
}

// Store — письмо только в журнал демо-режима, без отправки (демо-данные).
func (s *Sender) Store(m Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.box = append([]Message{m}, s.box...)
}

// Send ставит письмо в отправку (в фоне, чтобы запрос не ждал SMTP).
func (s *Sender) Send(m Message) {
	if m.CreatedAt == "" {
		m.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if !s.cfg.Configured() {
		s.mu.Lock()
		s.box = append([]Message{m}, s.box...)
		if len(s.box) > 100 {
			s.box = s.box[:100]
		}
		s.mu.Unlock()
		log.Printf("✉  письмо для %s: %s\n   %s", m.To, m.Subject, s.URL(m.Link))
		return
	}
	go func() {
		for attempt := 1; attempt <= 3; attempt++ {
			err := s.deliver(m)
			if err == nil {
				log.Printf("✉  отправлено %s: %s", m.To, m.Subject)
				return
			}
			log.Printf("✉  ошибка отправки %s (попытка %d): %v", m.To, attempt, err)
			time.Sleep(time.Duration(attempt*5) * time.Second)
		}
	}()
}

func (s *Sender) deliver(m Message) error {
	from, err := mail.ParseAddress(s.cfg.From)
	if err != nil {
		return fmt.Errorf("SMTP_FROM: %w", err)
	}
	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	var c *smtp.Client
	tlsCfg := &tls.Config{ServerName: s.cfg.Host}
	if s.cfg.TLS == "tls" {
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 15 * time.Second}, "tcp", addr, tlsCfg)
		if err != nil {
			return err
		}
		if c, err = smtp.NewClient(conn, s.cfg.Host); err != nil {
			return err
		}
	} else {
		conn, err := net.DialTimeout("tcp", addr, 15*time.Second)
		if err != nil {
			return err
		}
		if c, err = smtp.NewClient(conn, s.cfg.Host); err != nil {
			return err
		}
		if s.cfg.TLS == "starttls" {
			if err := c.StartTLS(tlsCfg); err != nil {
				c.Close()
				return err
			}
		}
	}
	defer c.Close()
	if s.cfg.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.cfg.User, s.cfg.Password, s.cfg.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(m.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(s.build(from, m)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func (s *Sender) build(from *mail.Address, m Message) []byte {
	var b bytes.Buffer
	boundary := fmt.Sprintf("geoxer-%d", time.Now().UnixNano())
	hdr := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	hdr("From", (&mail.Address{Name: from.Name, Address: from.Address}).String())
	hdr("To", m.To)
	hdr("Subject", mime.BEncoding.Encode("utf-8", m.Subject))
	hdr("Date", time.Now().Format(time.RFC1123Z))
	hdr("Message-ID", fmt.Sprintf("<%d.%s@%s>", time.Now().UnixNano(), m.Kind, hostOf(from.Address)))
	hdr("MIME-Version", "1.0")
	hdr("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	b.WriteString("\r\n")
	part := func(ct, body string) {
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", boundary, ct)
		qp := quotedprintable.NewWriter(&b)
		qp.Write([]byte(body))
		qp.Close()
		b.WriteString("\r\n")
	}
	part("text/plain", m.Text)
	part("text/html", m.HTML)
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes()
}

func hostOf(addr string) string {
	if i := strings.LastIndex(addr, "@"); i >= 0 {
		return addr[i+1:]
	}
	return "geoxer"
}

// ---------- Тексты писем ----------

// Letter собирает письмо: заголовок, абзацы, кнопка со ссылкой и подпись.
func (s *Sender) Letter(kind, to, subject, title string, paragraphs []string, button, path, footer string) Message {
	link := s.URL(path)
	var t strings.Builder
	t.WriteString(title + "\n\n")
	for _, p := range paragraphs {
		t.WriteString(p + "\n\n")
	}
	t.WriteString(button + ": " + link + "\n\n" + footer + "\n")

	var h strings.Builder
	h.WriteString(`<!doctype html><html><body style="margin:0;background:#F1F5F9;font-family:Inter,Arial,sans-serif;color:#0F172A">`)
	h.WriteString(`<table width="100%" cellpadding="0" cellspacing="0"><tr><td align="center" style="padding:32px 16px">`)
	h.WriteString(`<table width="520" cellpadding="0" cellspacing="0" style="background:#fff;border-radius:12px;padding:32px">`)
	h.WriteString(`<tr><td style="font-size:20px;font-weight:700;color:#1D4ED8;padding-bottom:24px">Geoxer</td></tr>`)
	h.WriteString(`<tr><td style="font-size:22px;font-weight:700;padding-bottom:16px">` + html.EscapeString(title) + `</td></tr>`)
	for _, p := range paragraphs {
		h.WriteString(`<tr><td style="font-size:15px;line-height:1.55;padding-bottom:12px">` + html.EscapeString(p) + `</td></tr>`)
	}
	h.WriteString(`<tr><td style="padding:16px 0 24px"><a href="` + html.EscapeString(link) + `" style="display:inline-block;background:#1D4ED8;color:#fff;text-decoration:none;font-weight:600;padding:12px 22px;border-radius:8px">` + html.EscapeString(button) + `</a></td></tr>`)
	h.WriteString(`<tr><td style="font-size:13px;color:#64748B;line-height:1.5">` + html.EscapeString(footer) + `<br>` + html.EscapeString(link) + `</td></tr>`)
	h.WriteString(`</table></td></tr></table></body></html>`)
	return Message{Kind: kind, To: to, Subject: subject, Link: path, Text: t.String(), HTML: h.String()}
}
