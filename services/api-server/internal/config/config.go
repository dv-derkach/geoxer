// Package config — настройки сервера из переменных окружения.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config — все настройки сервера Geoxer.
type Config struct {
	Addr        string // адрес HTTP, например :8080
	DatabaseURL string // postgres://…
	PublicURL   string // адрес сервера для ссылок в письмах, например https://geo.sevpochta.ru
	ServerName  string // название на экране входа

	AllowRegistration bool // можно ли регистрировать новые организации

	GraphPath  string // граф дорог (osm-build-graph); пусто или нет файла — расстояния по прямой
	MapDir     string // папка карты: region.pmtiles, fonts/, необязательный style.json (раздаётся на /map/)
	PhotonURL  string // геокодер Photon, например http://photon:2322
	GeoBiasLat float64
	GeoBiasLng float64

	SMTP SMTP

	Demo         bool    // демо-режим: «Северная почта», виртуальные часы и автопилот смен
	DemoStart    string  // HH:MM — с какого времени дня начинаются виртуальные часы
	DemoSpeed    float64 // ускорение виртуального времени
	CookieSecure bool    // cookie только по HTTPS
	SessionTTL   time.Duration
}

// SMTP — внешний почтовый сервер. Обязателен: приглашения, регистрация, сброс пароля.
type SMTP struct {
	Host     string
	Port     int
	User     string
	Password string
	From     string // адрес отправителя, можно с именем: Geoxer <noreply@example.com>
	TLS      string // starttls (по умолчанию), tls (порт 465), none
}

// Configured — заданы ли параметры SMTP.
func (s SMTP) Configured() bool { return s.Host != "" && s.From != "" }

func env(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func envBool(k string, def bool) bool {
	v := strings.ToLower(env(k, ""))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

// Load читает настройки из окружения (GEOXER_*, SMTP_*, DATABASE_URL).
func Load() (Config, error) {
	c := Config{
		Addr:              env("GEOXER_ADDR", ":8080"),
		DatabaseURL:       env("DATABASE_URL", "postgres://geoxer:geoxer@localhost:5432/geoxer?sslmode=disable"),
		PublicURL:         strings.TrimRight(env("GEOXER_PUBLIC_URL", "http://localhost:5173"), "/"),
		ServerName:        env("GEOXER_SERVER_NAME", "Geoxer"),
		AllowRegistration: envBool("GEOXER_ALLOW_REGISTRATION", true),
		GraphPath:         env("GEOXER_GRAPH", "../../data/graph.bin"),
		MapDir:            env("GEOXER_MAP_DIR", "../../data/map"),
		PhotonURL:         strings.TrimRight(env("GEOXER_PHOTON_URL", "http://localhost:2322"), "/"),
		Demo:              envBool("GEOXER_DEMO", false),
		DemoStart:         env("GEOXER_DEMO_START", "11:20"),
		CookieSecure:      envBool("GEOXER_COOKIE_SECURE", false),
		SessionTTL:        30 * 24 * time.Hour,
		SMTP: SMTP{
			Host:     env("SMTP_HOST", ""),
			User:     env("SMTP_USER", ""),
			Password: env("SMTP_PASSWORD", ""),
			From:     env("SMTP_FROM", ""),
			TLS:      strings.ToLower(env("SMTP_TLS", "")),
		},
	}
	var err error
	if c.SMTP.Port, err = strconv.Atoi(env("SMTP_PORT", "587")); err != nil {
		return c, fmt.Errorf("SMTP_PORT: %w", err)
	}
	if c.SMTP.TLS == "" {
		c.SMTP.TLS = "starttls"
		if c.SMTP.Port == 465 {
			c.SMTP.TLS = "tls"
		}
	}
	if c.DemoSpeed, err = strconv.ParseFloat(env("GEOXER_DEMO_SPEED", "2"), 64); err != nil || c.DemoSpeed <= 0 {
		return c, errors.New("GEOXER_DEMO_SPEED: положительное число")
	}
	if v := env("GEOXER_GEO_BIAS", ""); v != "" {
		parts := strings.Split(v, ",")
		if len(parts) == 2 {
			c.GeoBiasLat, _ = strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
			c.GeoBiasLng, _ = strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		}
	}
	// Почта обязательна. Без SMTP сервер работает только в демо-режиме:
	// там письма печатаются в журнал.
	if !c.SMTP.Configured() && !c.Demo {
		return c, errors.New("не заданы параметры почты: SMTP_HOST, SMTP_PORT, SMTP_USER, SMTP_PASSWORD, SMTP_FROM (без них нельзя пригласить сотрудника, зарегистрировать организацию и сбросить пароль)")
	}
	return c, nil
}

// Host — адрес сервера без схемы (для экрана входа и писем).
func (c Config) Host() string {
	h := c.PublicURL
	h = strings.TrimPrefix(strings.TrimPrefix(h, "https://"), "http://")
	return h
}
