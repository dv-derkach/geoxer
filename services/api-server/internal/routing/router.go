package routing

import (
	"math"
	"runtime"
	"sync"

	"geoxer/services/api-server/internal/geo"
)

// Detour — во сколько раз путь по дорогам длиннее прямой, если графа нет
// (режим разработки без выгрузки OSM) или точка далеко от дорог.
const Detour = 1.3

// Router — расстояния и линии маршрутов. С графом — по дорогам (Дейкстра),
// без графа — по прямой с поправкой Detour.
type Router struct {
	eng   *Engine
	mu    sync.Mutex
	leg   map[pairKey]float64
	paths map[pairKey]geo.Line
}

type pairKey [4]int32

func key(a, b geo.LatLng) pairKey {
	return pairKey{int32(math.Round(a.Lat * 1e6)), int32(math.Round(a.Lng * 1e6)), int32(math.Round(b.Lat * 1e6)), int32(math.Round(b.Lng * 1e6))}
}

// NewRouter: eng может быть nil — тогда расстояния по прямой.
func NewRouter(eng *Engine) *Router {
	return &Router{eng: eng, leg: map[pairKey]float64{}, paths: map[pairKey]geo.Line{}}
}

// HasGraph — загружен ли граф дорог.
func (r *Router) HasGraph() bool { return r.eng != nil }

// Engine — граф (или nil).
func (r *Router) Engine() *Engine { return r.eng }

func straight(a, b geo.LatLng) float64 { return geo.Haversine(a, b) * Detour }

// Seconds — время пешком на расстояние m метров.
func Seconds(m float64) float64 { return m / WalkSpeed }

func (r *Router) remember(a, b geo.LatLng, m float64) {
	r.mu.Lock()
	if len(r.leg) > 300000 {
		r.leg = map[pairKey]float64{}
	}
	r.leg[key(a, b)] = m
	r.leg[key(b, a)] = m
	r.mu.Unlock()
}

// Meters — длина пути a→b по дорогам, м (с кэшем).
func (r *Router) Meters(a, b geo.LatLng) float64 {
	if a == b {
		return 0
	}
	if r.eng == nil {
		return straight(a, b)
	}
	r.mu.Lock()
	m, ok := r.leg[key(a, b)]
	r.mu.Unlock()
	if ok {
		return m
	}
	sa, sb := r.eng.Snap(a), r.eng.Snap(b)
	if !sa.OK || !sb.OK {
		m = straight(a, b)
	} else {
		d, w := r.eng.oneToMany(sa, []Snap{sb})
		r.eng.pool.Put(w)
		m = d[0]
		if math.IsInf(m, 1) {
			m = straight(a, b)
		}
	}
	r.remember(a, b, m)
	return m
}

// Matrix — матрица расстояний «все со всеми», м. Строка i — один поиск Дейкстры
// из точки i до всех остальных; строки считаются параллельно.
func (r *Router) Matrix(pts []geo.LatLng) [][]float64 {
	n := len(pts)
	out := make([][]float64, n)
	for i := range out {
		out[i] = make([]float64, n)
	}
	if r.eng == nil {
		for i := range pts {
			for j := range pts {
				out[i][j] = straight(pts[i], pts[j])
			}
		}
		return out
	}
	snaps := make([]Snap, n)
	for i, p := range pts {
		snaps[i] = r.eng.Snap(p)
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i := 0; i < n; i++ {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer func() { <-sem; wg.Done() }()
			if !snaps[i].OK {
				for j := range pts {
					out[i][j] = straight(pts[i], pts[j])
				}
				return
			}
			d, w := r.eng.oneToMany(snaps[i], snaps)
			r.eng.pool.Put(w)
			for j := range pts {
				switch {
				case i == j || pts[i] == pts[j]:
					out[i][j] = 0
				case math.IsInf(d[j], 1):
					out[i][j] = straight(pts[i], pts[j])
				default:
					out[i][j] = d[j]
				}
			}
		}(i)
	}
	wg.Wait()
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			if i != j {
				r.remember(pts[i], pts[j], out[i][j])
			}
		}
	}
	return out
}

// Path — линия пути a→b по дорогам и её длина, м. Линия упрощена (допуск 2 м).
func (r *Router) Path(a, b geo.LatLng) (geo.Line, float64) {
	straightLine := geo.Line{{geo.Round6(a.Lat), geo.Round6(a.Lng)}, {geo.Round6(b.Lat), geo.Round6(b.Lng)}}
	if a == b {
		return geo.Line{{geo.Round6(a.Lat), geo.Round6(a.Lng)}}, 0
	}
	if r.eng == nil {
		return straightLine, straight(a, b)
	}
	sa, sb := r.eng.Snap(a), r.eng.Snap(b)
	if !sa.OK || !sb.OK {
		return straightLine, straight(a, b)
	}
	k := key(a, b)
	r.mu.Lock()
	line, ok := r.paths[k]
	m, okm := r.leg[k]
	r.mu.Unlock()
	if ok && okm {
		return line, m
	}
	d, w := r.eng.oneToMany(sa, []Snap{sb})
	defer r.eng.pool.Put(w)
	if math.IsInf(d[0], 1) {
		return straightLine, straight(a, b)
	}
	r.remember(a, b, d[0])
	line = geo.Simplify(r.eng.path(w, sa, sb), 2)
	r.mu.Lock()
	if len(r.paths) > 20000 {
		r.paths = map[pairKey]geo.Line{}
	}
	r.paths[k] = line
	r.mu.Unlock()
	return line, d[0]
}

// Polyline — линия по дорогам через точки pts по порядку.
func (r *Router) Polyline(pts []geo.LatLng) geo.Line {
	var out geo.Line
	for i := 1; i < len(pts); i++ {
		l, _ := r.Path(pts[i-1], pts[i])
		if len(out) > 0 && len(l) > 0 {
			l = l[1:]
		}
		out = append(out, l...)
	}
	if len(pts) == 1 {
		out = geo.Line{{geo.Round6(pts[0].Lat), geo.Round6(pts[0].Lng)}}
	}
	return out
}
