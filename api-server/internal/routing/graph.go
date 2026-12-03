// Package routing — свой граф дорог из OpenStreetMap и поиск путей по нему.
//
// Граф один на всех: пешеходные дорожки и улицы, по которым можно пройти пешком
// (без магистралей с запретом для пешеходов). Скорость одна — 5 км/ч. Рёбра
// двунаправленные (одностороннее движение пешеходов не касается).
//
// Хранение — CSR (compressed sparse row): для узла i его рёбра лежат в
// EdgeTo[FirstEdge[i]:FirstEdge[i+1]]. Координаты — целые (градусы × 10^7).
package routing

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	"geoxer/api-server/internal/geo"
)

// WalkSpeed — пешеходная скорость, м/с (5 км/ч).
const WalkSpeed = 5000.0 / 3600.0

const magic = "GEOXERG1"

// Graph — неизменяемый граф дорог.
type Graph struct {
	Lat, Lng  []int32  // координаты узлов, градусы × 1e7
	FirstEdge []uint32 // len = N+1
	EdgeTo    []uint32
	EdgeLen   []float32 // длина ребра, м
}

// N — число узлов.
func (g *Graph) N() int { return len(g.Lat) }

// Point — координаты узла.
func (g *Graph) Point(i uint32) geo.LatLng {
	return geo.LatLng{Lat: float64(g.Lat[i]) / 1e7, Lng: float64(g.Lng[i]) / 1e7}
}

// Save записывает граф в бинарный файл.
func (g *Graph) Save(path string) error {
	f, err := os.Create(path + ".tmp")
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(f, 1<<20)
	le := binary.LittleEndian
	if _, err := w.WriteString(magic); err != nil {
		return err
	}
	hdr := []uint64{uint64(len(g.Lat)), uint64(len(g.EdgeTo))}
	for _, v := range []any{hdr, g.Lat, g.Lng, g.FirstEdge, g.EdgeTo, g.EdgeLen} {
		if err := binary.Write(w, le, v); err != nil {
			f.Close()
			return err
		}
	}
	if err := w.Flush(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// Load читает граф, записанный Save.
func Load(path string) (*Graph, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	m := make([]byte, len(magic))
	if _, err := io.ReadFull(r, m); err != nil {
		return nil, err
	}
	if string(m) != magic {
		return nil, errors.New("не файл графа Geoxer")
	}
	le := binary.LittleEndian
	hdr := make([]uint64, 2)
	if err := binary.Read(r, le, hdr); err != nil {
		return nil, err
	}
	n, e := int(hdr[0]), int(hdr[1])
	if n <= 0 || e < 0 || n > 1<<30 || e > 1<<31 {
		return nil, fmt.Errorf("повреждённый граф: %d узлов, %d рёбер", n, e)
	}
	g := &Graph{
		Lat: make([]int32, n), Lng: make([]int32, n), FirstEdge: make([]uint32, n+1),
		EdgeTo: make([]uint32, e), EdgeLen: make([]float32, e),
	}
	for _, v := range []any{g.Lat, g.Lng, g.FirstEdge, g.EdgeTo, g.EdgeLen} {
		if err := binary.Read(r, le, v); err != nil {
			return nil, err
		}
	}
	return g, nil
}
