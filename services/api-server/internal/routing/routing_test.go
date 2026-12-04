package routing

import (
	"os"
	"testing"
	"time"

	"geoxer/services/api-server/internal/geo"
)

// Тест на настоящем графе, если он собран (data/graph.bin).
func TestOrenburgGraph(t *testing.T) {
	g, err := Load("../../../../data/graph.bin")
	if os.IsNotExist(err) {
		t.Skip("нет data/graph.bin")
	}
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	r := NewRouter(NewEngine(g))
	t.Logf("индекс: %s", time.Since(t0))
	pts := []geo.LatLng{
		{Lat: 51.7682, Lng: 55.0970},
		{Lat: 51.7727, Lng: 55.1024},
		{Lat: 51.7580, Lng: 55.1180},
		{Lat: 51.7851, Lng: 55.1412},
		{Lat: 51.8102, Lng: 55.1120},
		{Lat: 51.7495, Lng: 55.0861},
	}
	t0 = time.Now()
	m := r.Matrix(pts)
	t.Logf("матрица %dx%d: %s", len(pts), len(pts), time.Since(t0))
	for i := range pts {
		for j := range pts {
			s := geo.Haversine(pts[i], pts[j])
			if i != j && (m[i][j] < s*0.99 || m[i][j] > s*3) {
				t.Errorf("%d→%d: по дорогам %.0f м, по прямой %.0f м", i, j, m[i][j], s)
			}
		}
	}
	line, meters := r.Path(pts[0], pts[3])
	t.Logf("путь 0→3: %.0f м (по прямой %.0f), точек линии %d, длина линии %.0f", meters, geo.Haversine(pts[0], pts[3]), len(line), geo.LineMeters(line))
	if d := geo.LineMeters(line) - meters; d > 30 || d < -30 {
		t.Errorf("длина линии %.0f не совпадает с расстоянием %.0f", geo.LineMeters(line), meters)
	}
}
