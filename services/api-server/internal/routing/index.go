package routing

import (
	"math"

	"geoxer/services/api-server/internal/geo"
)

// Пространственный индекс рёбер — равномерная сетка. Точка заказа или базы
// привязывается к ближайшему ребру графа (проекция на отрезок).
const (
	cellLat = 0.002 // ~220 м
	cellLng = 0.003 // ~200 м на широте Оренбурга
	// MaxSnapM — дальше этого от дорог точка считается вне графа.
	MaxSnapM = 2500.0
)

type index struct {
	eu, ev    []uint32  // неориентированные рёбра (u < v)
	el        []float32 // длины
	minLat    float64
	minLng    float64
	w, h      int
	cellStart []uint32 // CSR по ячейкам
	cellEdges []uint32
}

func buildIndex(g *Graph) *index {
	ix := &index{}
	for u := 0; u < g.N(); u++ {
		for k := g.FirstEdge[u]; k < g.FirstEdge[u+1]; k++ {
			v := g.EdgeTo[k]
			if uint32(u) < v {
				ix.eu = append(ix.eu, uint32(u))
				ix.ev = append(ix.ev, v)
				ix.el = append(ix.el, g.EdgeLen[k])
			}
		}
	}
	minLat, minLng, maxLat, maxLng := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := 0; i < g.N(); i++ {
		p := g.Point(uint32(i))
		minLat, maxLat = math.Min(minLat, p.Lat), math.Max(maxLat, p.Lat)
		minLng, maxLng = math.Min(minLng, p.Lng), math.Max(maxLng, p.Lng)
	}
	ix.minLat, ix.minLng = minLat, minLng
	ix.w = int((maxLng-minLng)/cellLng) + 1
	ix.h = int((maxLat-minLat)/cellLat) + 1

	cellsOf := func(e int, fn func(c int)) {
		a, b := g.Point(ix.eu[e]), g.Point(ix.ev[e])
		x0, y0 := ix.cell(a)
		x1, y1 := ix.cell(b)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		if (x1-x0+1)*(y1-y0+1) <= 16 {
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					fn(y*ix.w + x)
				}
			}
			return
		}
		// Длинное ребро: идём вдоль него с шагом в полклетки.
		steps := int(math.Max(math.Abs(b.Lat-a.Lat)/cellLat, math.Abs(b.Lng-a.Lng)/cellLng)*2) + 1
		last := -1
		for s := 0; s <= steps; s++ {
			x, y := ix.cell(geo.Lerp(a, b, float64(s)/float64(steps)))
			if c := y*ix.w + x; c != last {
				fn(c)
				last = c
			}
		}
	}
	count := make([]uint32, ix.w*ix.h+1)
	for e := range ix.eu {
		cellsOf(e, func(c int) { count[c+1]++ })
	}
	for i := 1; i < len(count); i++ {
		count[i] += count[i-1]
	}
	ix.cellStart = count
	ix.cellEdges = make([]uint32, count[len(count)-1])
	fill := make([]uint32, ix.w*ix.h)
	copy(fill, count[:ix.w*ix.h])
	for e := range ix.eu {
		cellsOf(e, func(c int) {
			// у короткого ребра ячейки не повторяются, у длинного — отсеяны подряд идущие
			ix.cellEdges[fill[c]] = uint32(e)
			fill[c]++
		})
	}
	return ix
}

func (ix *index) cell(p geo.LatLng) (int, int) {
	x := int((p.Lng - ix.minLng) / cellLng)
	y := int((p.Lat - ix.minLat) / cellLat)
	if x < 0 {
		x = 0
	} else if x >= ix.w {
		x = ix.w - 1
	}
	if y < 0 {
		y = 0
	} else if y >= ix.h {
		y = ix.h - 1
	}
	return x, y
}

// Snap — привязка точки к графу.
type Snap struct {
	Point geo.LatLng // исходная точка
	Proj  geo.LatLng // проекция на ребро
	U, V  uint32     // концы ребра
	F     float64    // доля пути от U к V
	Len   float64    // длина ребра, м
	Off   float64    // от точки до проекции, м
	OK    bool
}

func (ix *index) snap(g *Graph, p geo.LatLng) Snap {
	best := Snap{Point: p, Off: math.Inf(1)}
	cx, cy := ix.cell(p)
	ringM := math.Min(cellLat*111320, cellLng*111320*math.Cos(p.Lat*math.Pi/180))
	seen := map[uint32]bool{}
	maxR := int(MaxSnapM/ringM) + 1
	for r := 0; r <= maxR; r++ {
		for y := cy - r; y <= cy+r; y++ {
			if y < 0 || y >= ix.h {
				continue
			}
			for x := cx - r; x <= cx+r; x++ {
				if x < 0 || x >= ix.w || (r > 0 && y != cy-r && y != cy+r && x != cx-r && x != cx+r) {
					continue
				}
				c := y*ix.w + x
				for _, e := range ix.cellEdges[ix.cellStart[c]:ix.cellStart[c+1]] {
					if seen[e] {
						continue
					}
					seen[e] = true
					a, b := g.Point(ix.eu[e]), g.Point(ix.ev[e])
					d, t := geo.ProjectToSegment(p, a, b)
					if d < best.Off {
						best = Snap{Point: p, Proj: geo.Lerp(a, b, t), U: ix.eu[e], V: ix.ev[e], F: t, Len: float64(ix.el[e]), Off: d, OK: true}
					}
				}
			}
		}
		// Всё, что ближе r клеток, уже просмотрено.
		if best.OK && best.Off <= float64(r)*ringM {
			break
		}
	}
	if best.OK && best.Off > MaxSnapM {
		best.OK = false
	}
	return best
}
