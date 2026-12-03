// Package maps — раздача карты сервером Geoxer: стиль, векторные тайлы PMTiles
// и шрифты подписей по пути /map/ (без nginx и внешних тайловых серверов).
//
// Карту берут веб-панель (её nginx проксирует /map сюда) и мобильное
// приложение (напрямую или через адрес панели). Тайлы читаются Range-запросами.
package maps

import (
	_ "embed"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Стиль по умолчанию (свой, светлый). Файл style.json в папке карты, если
// он есть, заменяет встроенный — стиль можно поправить без пересборки.
//
//go:embed style.json
var defaultStyle []byte

var started = time.Now()

// Handler отдаёт /map/* из папки dir (region.pmtiles, fonts/…).
func Handler(dir string) http.Handler {
	files := http.Dir(dir)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := path.Clean("/" + strings.TrimPrefix(r.URL.Path, "/map/"))
		h := w.Header()
		if name == "/style.json" {
			// Без тайлов стиль не нужен: клиенты возьмут растровую карту OSM.
			if !Available(dir) {
				http.NotFound(w, r)
				return
			}
			h.Set("Cache-Control", "no-cache")
			if b, err := os.ReadFile(filepath.Join(dir, "style.json")); err == nil {
				h.Set("Content-Type", "application/json")
				w.Write(b)
				return
			}
			h.Set("Content-Type", "application/json")
			http.ServeContent(w, r, "style.json", started, strings.NewReader(string(defaultStyle)))
			return
		}
		f, err := files.Open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || st.IsDir() {
			http.NotFound(w, r)
			return
		}
		h.Set("Cache-Control", "public, max-age=86400")
		h.Set("ETag", fmt.Sprintf(`"%x-%x"`, st.Size(), st.ModTime().UnixNano()))
		if strings.HasSuffix(name, ".pmtiles") {
			h.Set("Content-Type", "application/octet-stream")
		} else if strings.HasSuffix(name, ".pbf") {
			h.Set("Content-Type", "application/x-protobuf")
		}
		// ServeContent понимает Range и If-Range — так PMTiles читает тайлы.
		http.ServeContent(w, r, st.Name(), st.ModTime(), f)
	})
}

// Available — есть ли в папке тайлы карты.
func Available(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, "region.pmtiles"))
	return err == nil && !st.IsDir()
}
