// Package graph строит пешеходный граф из OpenStreetMap для сервера Geoxer.
package graph

import (
	"bufio"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
)

// magic — сигнатура формата, который читает api-server.
const magic = "GEOXERG1"

// Graph хранит координаты в градусах × 1e7, длины рёбер в метрах.
// Рёбра узла i занимают диапазон FirstEdge[i]:FirstEdge[i+1] (CSR).
type Graph struct {
	Lat, Lng  []int32
	FirstEdge []uint32
	EdgeTo    []uint32
	EdgeLen   []float32
}

func (g *Graph) distance(a, b uint32) float32 {
	const earthR = 6371000.0
	rad := func(deg float64) float64 { return deg * math.Pi / 180 }
	latA, latB := float64(g.Lat[a])/1e7, float64(g.Lat[b])/1e7
	lngA, lngB := float64(g.Lng[a])/1e7, float64(g.Lng[b])/1e7
	sinLat := math.Sin(rad(latB-latA) / 2)
	sinLng := math.Sin(rad(lngB-lngA) / 2)
	h := sinLat*sinLat + math.Cos(rad(latA))*math.Cos(rad(latB))*sinLng*sinLng
	return float32(2 * earthR * math.Asin(math.Sqrt(h)))
}

// Save записывает граф во временный файл и заменяет целевой файл после успешной записи.
func (g *Graph) Save(path string) error {
	dir, err := os.MkdirTemp(filepath.Dir(path), ".graph-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	tmp := filepath.Join(dir, "graph.bin")
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer f.Close()

	w := bufio.NewWriterSize(f, 1<<20)
	if _, err := w.WriteString(magic); err != nil {
		return err
	}
	hdr := [2]uint64{uint64(len(g.Lat)), uint64(len(g.EdgeTo))}
	for _, v := range []any{hdr, g.Lat, g.Lng, g.FirstEdge, g.EdgeTo, g.EdgeLen} {
		if err := binary.Write(w, binary.LittleEndian, v); err != nil {
			return err
		}
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
