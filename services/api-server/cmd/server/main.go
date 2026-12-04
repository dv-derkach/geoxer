// Сервер Geoxer: API веб-панели (openapi.yaml), API мобильного приложения,
// живые данные (SSE), расчёт маршрутов по своему графу дорог.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // часовые пояса организаций без системной базы tzdata

	"geoxer/services/api-server/internal/clock"
	"geoxer/services/api-server/internal/config"
	"geoxer/services/api-server/internal/db"
	"geoxer/services/api-server/internal/geocode"
	"geoxer/services/api-server/internal/mail"
	"geoxer/services/api-server/internal/maps"
	"geoxer/services/api-server/internal/routing"
	"geoxer/services/api-server/internal/server"
)

func main() {
	verbose := flag.Bool("v", false, "печатать каждый запрос")
	flag.Parse()
	log.SetFlags(log.Ldate | log.Ltime)

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("настройки: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("база данных: %v", err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("миграции: %v", err)
	}

	// Граф дорог: без него расстояния считаются по прямой × 1,3.
	var eng *routing.Engine
	if _, err := os.Stat(cfg.GraphPath); err == nil {
		t0 := time.Now()
		g, err := routing.Load(cfg.GraphPath)
		if err != nil {
			log.Fatalf("граф дорог %s: %v", cfg.GraphPath, err)
		}
		eng = routing.NewEngine(g)
		log.Printf("граф дорог: %d узлов, загружен за %.1f с", g.N(), time.Since(t0).Seconds())
	} else {
		log.Printf("ВНИМАНИЕ: нет графа дорог %s — маршруты по прямой (из корня репозитория запустите ./deploy/prepare-region-data.sh)", cfg.GraphPath)
	}
	router := routing.NewRouter(eng)
	if maps.Available(cfg.MapDir) {
		log.Printf("карта: %s (/map/)", cfg.MapDir)
	} else {
		log.Printf("ВНИМАНИЕ: нет тайлов карты %s/region.pmtiles — панель и приложение покажут растровую карту OSM (соберите: ./deploy/prepare-region-data.sh)", cfg.MapDir)
	}

	photon := geocode.New(cfg.PhotonURL)
	switch {
	case cfg.GeoBiasLat != 0 || cfg.GeoBiasLng != 0:
		photon.SetBias(cfg.GeoBiasLat, cfg.GeoBiasLng)
	case eng != nil:
		c := eng.Center()
		photon.SetBias(c.Lat, c.Lng)
	}

	var clk clock.Clock = clock.Real{}
	if cfg.Demo {
		loc, _ := time.LoadLocation("Asia/Yekaterinburg")
		var h, m int
		if _, err := fmtSscan(cfg.DemoStart, &h, &m); err != nil {
			log.Fatalf("GEOXER_DEMO_START: %v", err)
		}
		clk = clock.NewVirtual(loc, h*3600+m*60, cfg.DemoSpeed)
	}

	srv := server.New(cfg, pool, clk, router, mail.New(cfg.SMTP, cfg.PublicURL), photon)
	srv.SetVerbose(*verbose)
	if cfg.Demo {
		log.Printf("демо-режим: данные пересоздаются, часы с %s, ускорение ×%g", cfg.DemoStart, cfg.DemoSpeed)
		if err := srv.DemoSetup(ctx); err != nil {
			log.Fatalf("%v", err)
		}
	}
	if !cfg.SMTP.Configured() {
		log.Printf("почта не настроена: письма видны в журнале и на /api/dev/mailbox")
	}
	if err := srv.Run(ctx); err != nil {
		log.Fatalf("%v", err)
	}
}

func fmtSscan(s string, h, m *int) (int, error) { return fmt.Sscanf(s, "%d:%d", h, m) }
