// Package server — HTTP API Geoxer по контракту openapi.yaml (в корне репозитория geoxer),
// API мобильного приложения, живые данные (SSE) и фоновые задачи.
package server

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"geoxer/services/api-server/internal/clock"
	"geoxer/services/api-server/internal/config"
	"geoxer/services/api-server/internal/geocode"
	"geoxer/services/api-server/internal/mail"
	"geoxer/services/api-server/internal/routing"
)

// Version — версия сервера (в /api/server).
const Version = "1.0.0"

type Server struct {
	cfg     config.Config
	db      *pgxpool.Pool
	clock   clock.Clock
	router  *routing.Router
	mail    *mail.Sender
	geo     *geocode.Photon
	hub     *hub
	verbose bool
	hooks   []Hook

	locksMu sync.Mutex
	locks   map[string]*sync.Mutex

	attemptsMu sync.Mutex
	attempts   map[string]*loginState
}

func New(cfg config.Config, pool *pgxpool.Pool, clk clock.Clock, router *routing.Router, sender *mail.Sender, photon *geocode.Photon) *Server {
	return &Server{
		cfg: cfg, db: pool, clock: clk, router: router, mail: sender, geo: photon,
		hub: newHub(), locks: map[string]*sync.Mutex{}, attempts: map[string]*loginState{},
	}
}

// SetVerbose — печатать каждый запрос в журнал.
func (s *Server) SetVerbose(v bool) { s.verbose = v }

// Clock — часы сервера (демо-режим подменяет их на виртуальные).
func (s *Server) Clock() clock.Clock { return s.clock }

// Router — маршрутизатор по графу дорог.
func (s *Server) Router() *routing.Router { return s.router }

// DB — пул соединений.
func (s *Server) DB() *pgxpool.Pool { return s.db }

func (s *Server) orgLock(orgID string) *sync.Mutex {
	s.locksMu.Lock()
	defer s.locksMu.Unlock()
	m, ok := s.locks[orgID]
	if !ok {
		m = &sync.Mutex{}
		s.locks[orgID] = m
	}
	return m
}

// Tx — транзакция изменения данных организации. Изменения одной организации
// идут по очереди (мьютекс), события для SSE рассылаются после фиксации.
type Tx struct {
	pgx.Tx
	s      *Server
	events []event
}

func (t *Tx) emit(orgID, typ string, data any) {
	t.events = append(t.events, event{orgID: orgID, typ: typ, data: data})
}

// tx выполняет fn в транзакции под замком организации orgID ("" — без замка).
func (s *Server) tx(c context.Context, orgID string, fn func(t *Tx)) {
	if orgID != "" {
		m := s.orgLock(orgID)
		m.Lock()
		defer m.Unlock()
	}
	ptx, err := s.db.Begin(c)
	must(err)
	t := &Tx{Tx: ptx, s: s}
	done := false
	defer func() {
		if !done {
			ptx.Rollback(context.Background())
		}
	}()
	fn(t)
	must(ptx.Commit(c))
	done = true
	for _, e := range t.events {
		s.hub.publish(e)
	}
}

// Handler — все маршруты API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	return cors(mux)
}

// cors разрешает запросы к /api и /map с других адресов. Мобильное приложение
// (Capacitor) открывается с capacitor://localhost или https://localhost и
// ходит на адрес сервера компании; оно передаёт сессию заголовком
// Authorization: Bearer, а не cookie. Cookie веб-панели в такие запросы не
// попадают (без Access-Control-Allow-Credentials браузер их не отправляет),
// поэтому разрешать любой адрес безопасно. Для карты нужны Range-запросы
// к PMTiles и видимые скрипту Content-Range/ETag.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", "*")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, Range, If-Match, If-None-Match, If-Range")
			h.Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, ETag")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			h.Set("Access-Control-Max-Age", "86400")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Run запускает HTTP-сервер и фоновые задачи до отмены ctx.
func (s *Server) Run(ctx context.Context) error {
	srv := &http.Server{Addr: s.cfg.Addr, Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go s.runJobs(ctx)
	go s.runLiveTicker(ctx)
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Printf("Geoxer API: http://localhost%s/api", s.cfg.Addr)
	select {
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.hub.closeAll()
		return srv.Shutdown(sctx)
	case err := <-errc:
		return err
	}
}
