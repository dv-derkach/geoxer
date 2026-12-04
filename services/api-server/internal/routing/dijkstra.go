package routing

import (
	"math"
	"sync"

	"geoxer/services/api-server/internal/geo"
)

// Рабочая память одного поиска Дейкстры. Массивы на весь граф выделяются один
// раз и переиспользуются: «сброс» — увеличение метки поколения.
type workspace struct {
	dist  []float32
	prev  []int32
	stamp []uint32
	done  []uint32
	gen   uint32
	heap  minHeap
}

func newWorkspace(n int) *workspace {
	return &workspace{dist: make([]float32, n), prev: make([]int32, n), stamp: make([]uint32, n), done: make([]uint32, n)}
}

func (w *workspace) reset() {
	w.gen++
	if w.gen == 0 { // переполнение счётчика: честно чистим
		for i := range w.stamp {
			w.stamp[i], w.done[i] = 0, 0
		}
		w.gen = 1
	}
	w.heap = w.heap[:0]
}

func (w *workspace) get(i uint32) float32 {
	if w.stamp[i] != w.gen {
		return float32(math.Inf(1))
	}
	return w.dist[i]
}

func (w *workspace) relax(i uint32, d float32, from int32) {
	if w.stamp[i] != w.gen || d < w.dist[i] {
		w.stamp[i] = w.gen
		w.dist[i] = d
		w.prev[i] = from
		w.heap.push(heapItem{i, d})
	}
}

type heapItem struct {
	node uint32
	d    float32
}

// minHeap — двоичная куча по расстоянию (без decrease-key: устаревшие записи пропускаются).
type minHeap []heapItem

func (h *minHeap) push(x heapItem) {
	*h = append(*h, x)
	a := *h
	i := len(a) - 1
	for i > 0 {
		p := (i - 1) / 2
		if a[p].d <= a[i].d {
			break
		}
		a[p], a[i] = a[i], a[p]
		i = p
	}
}

func (h *minHeap) pop() heapItem {
	a := *h
	top := a[0]
	last := len(a) - 1
	a[0] = a[last]
	a = a[:last]
	i := 0
	for {
		l := 2*i + 1
		if l >= len(a) {
			break
		}
		m := l
		if r := l + 1; r < len(a) && a[r].d < a[l].d {
			m = r
		}
		if a[i].d <= a[m].d {
			break
		}
		a[i], a[m] = a[m], a[i]
		i = m
	}
	*h = a
	return top
}

// Engine — граф с индексом и пулом рабочих областей для параллельных поисков.
type Engine struct {
	G    *Graph
	ix   *index
	pool sync.Pool
}

// NewEngine строит индекс привязки для загруженного графа.
func NewEngine(g *Graph) *Engine {
	e := &Engine{G: g, ix: buildIndex(g)}
	e.pool.New = func() any { return newWorkspace(g.N()) }
	return e
}

// Snap привязывает точку к ближайшему ребру графа.
func (e *Engine) Snap(p geo.LatLng) Snap { return e.ix.snap(e.G, p) }

// Bounds — охват графа (для подсказок геокодера).
func (e *Engine) Center() geo.LatLng {
	return geo.LatLng{Lat: e.ix.minLat + float64(e.ix.h)*cellLat/2, Lng: e.ix.minLng + float64(e.ix.w)*cellLng/2}
}

// oneToMany — Дейкстра от привязанной точки src до всех targets.
// Поиск останавливается, когда оба конца ребра каждой цели окончательно посчитаны.
// Возвращает расстояния по дорогам (с подходами к дороге и от неё) и рабочую
// область (для восстановления пути, её нужно вернуть в пул).
func (e *Engine) oneToMany(src Snap, targets []Snap) ([]float64, *workspace) {
	g := e.G
	w := e.pool.Get().(*workspace)
	w.reset()
	w.relax(src.U, float32(src.F*src.Len), -1)
	w.relax(src.V, float32((1-src.F)*src.Len), -1)

	left := 0
	need := map[uint32]int{} // узел → сколько целей его ждут
	for _, t := range targets {
		if t.OK {
			need[t.U]++
			need[t.V]++
			left += 2
		}
	}
	for len(w.heap) > 0 && left > 0 {
		it := w.heap.pop()
		u := it.node
		if w.done[u] == w.gen || it.d > w.dist[u] {
			continue
		}
		w.done[u] = w.gen
		if c, ok := need[u]; ok {
			left -= c
			delete(need, u)
		}
		for k := g.FirstEdge[u]; k < g.FirstEdge[u+1]; k++ {
			v := g.EdgeTo[k]
			if w.done[v] != w.gen {
				w.relax(v, it.d+g.EdgeLen[k], int32(u))
			}
		}
	}
	out := make([]float64, len(targets))
	for i, t := range targets {
		if !t.OK {
			out[i] = math.Inf(1)
			continue
		}
		d := math.Min(float64(w.get(t.U))+t.F*t.Len, float64(w.get(t.V))+(1-t.F)*t.Len)
		if sameEdge(src, t) {
			d = math.Min(d, math.Abs(src.F-t.F)*src.Len)
		}
		out[i] = d + src.Off + t.Off
	}
	return out, w
}

func sameEdge(a, b Snap) bool { return a.U == b.U && a.V == b.V }

// path восстанавливает линию пути до цели t по дереву поиска w.
func (e *Engine) path(w *workspace, src, t Snap) geo.Line {
	line := geo.Line{{src.Point.Lat, src.Point.Lng}, {src.Proj.Lat, src.Proj.Lng}}
	viaU := float64(w.get(t.U)) + t.F*t.Len
	viaV := float64(w.get(t.V)) + (1-t.F)*t.Len
	if sameEdge(src, t) && math.Abs(src.F-t.F)*src.Len <= math.Min(viaU, viaV) {
		return append(line, [2]float64{t.Proj.Lat, t.Proj.Lng}, [2]float64{t.Point.Lat, t.Point.Lng})
	}
	end := t.U
	if viaV < viaU {
		end = t.V
	}
	var nodes []uint32
	for n := int32(end); n >= 0; n = w.prev[n] {
		nodes = append(nodes, uint32(n))
		if w.prev[n] < 0 {
			break
		}
	}
	for i := len(nodes) - 1; i >= 0; i-- {
		p := e.G.Point(nodes[i])
		line = append(line, [2]float64{p.Lat, p.Lng})
	}
	return append(line, [2]float64{t.Proj.Lat, t.Proj.Lng}, [2]float64{t.Point.Lat, t.Point.Lng})
}
