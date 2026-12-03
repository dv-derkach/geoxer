package routing

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"sort"

	"github.com/paulmach/osm"
	"github.com/paulmach/osm/osmpbf"

	"geoxer/api-server/internal/geo"
)

// Какие дороги идут в граф. Пешком можно почти везде, кроме магистралей
// (motorway, trunk), если на них явно не разрешено foot=yes.
var walkable = map[string]bool{
	"footway": true, "path": true, "pedestrian": true, "steps": true, "living_street": true,
	"residential": true, "service": true, "unclassified": true, "road": true, "track": true,
	"tertiary": true, "tertiary_link": true, "secondary": true, "secondary_link": true,
	"primary": true, "primary_link": true, "cycleway": true, "bridleway": true, "corridor": true,
}

var footYes = map[string]bool{"yes": true, "designated": true, "permissive": true, "official": true}

// accept решает, войдёт ли линия OSM в пешеходный граф.
func accept(t osm.Tags) bool {
	hw := t.Find("highway")
	if hw == "" {
		return false
	}
	foot := t.Find("foot")
	if foot == "no" || foot == "private" {
		return false
	}
	if !walkable[hw] {
		// магистраль или неизвестный тип — только при явном разрешении для пешеходов
		return footYes[foot] && hw != "construction" && hw != "proposed"
	}
	if a := t.Find("access"); (a == "no" || a == "private") && !footYes[foot] {
		return false
	}
	return true
}

// BuildStats — сводка сборки графа для журнала.
type BuildStats struct {
	Ways, Nodes, Edges, DroppedNodes int
}

// BuildFromPBF читает выгрузку OSM .pbf и строит пешеходный граф.
// Остаётся только самая большая связная компонента: изолированные кусочки дорог
// (дворы, отрезанные выгрузкой обрывки) иначе притягивали бы точки, до которых не дойти.
func BuildFromPBF(ctx context.Context, path string) (*Graph, BuildStats, error) {
	var st BuildStats
	idx := map[osm.NodeID]uint32{}
	var wayNodes []uint32 // узлы всех линий подряд
	var wayEnds []int     // границы линий в wayNodes

	// Проход 1: линии.
	err := scan(ctx, path, func(s *osmpbf.Scanner) { s.SkipNodes = true; s.SkipRelations = true }, func(o osm.Object) {
		w, ok := o.(*osm.Way)
		if !ok || len(w.Nodes) < 2 || !accept(w.Tags) {
			return
		}
		st.Ways++
		for _, n := range w.Nodes {
			i, ok := idx[n.ID]
			if !ok {
				i = uint32(len(idx))
				idx[n.ID] = i
			}
			wayNodes = append(wayNodes, i)
		}
		wayEnds = append(wayEnds, len(wayNodes))
	})
	if err != nil {
		return nil, st, err
	}
	log.Printf("граф: %d линий, %d узлов", st.Ways, len(idx))

	// Проход 2: координаты нужных узлов.
	n := len(idx)
	lat := make([]int32, n)
	lng := make([]int32, n)
	has := make([]bool, n)
	err = scan(ctx, path, func(s *osmpbf.Scanner) { s.SkipWays = true; s.SkipRelations = true }, func(o osm.Object) {
		nd, ok := o.(*osm.Node)
		if !ok {
			return
		}
		if i, ok := idx[nd.ID]; ok {
			lat[i] = int32(nd.Lat*1e7 + sign(nd.Lat)*0.5)
			lng[i] = int32(nd.Lon*1e7 + sign(nd.Lon)*0.5)
			has[i] = true
		}
	})
	if err != nil {
		return nil, st, err
	}
	idx = nil
	runtime.GC()

	// Рёбра и связные компоненты (система непересекающихся множеств).
	type edge struct{ a, b uint32 }
	var edges []edge
	parent := make([]uint32, n)
	for i := range parent {
		parent[i] = uint32(i)
	}
	var find func(x uint32) uint32
	find = func(x uint32) uint32 {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	start := 0
	for _, end := range wayEnds {
		for k := start + 1; k < end; k++ {
			a, b := wayNodes[k-1], wayNodes[k]
			if a == b || !has[a] || !has[b] {
				continue
			}
			edges = append(edges, edge{a, b})
			ra, rb := find(a), find(b)
			if ra != rb {
				parent[ra] = rb
			}
		}
		start = end
	}
	wayNodes, wayEnds = nil, nil
	size := map[uint32]int{}
	for i := 0; i < n; i++ {
		if has[i] {
			size[find(uint32(i))]++
		}
	}
	var root uint32
	best := -1
	for r, c := range size {
		if c > best {
			root, best = r, c
		}
	}
	if best <= 0 {
		return nil, st, fmt.Errorf("в выгрузке нет дорог для пешеходов")
	}

	// Перенумерация узлов главной компоненты.
	newID := make([]int32, n)
	var g Graph
	for i := 0; i < n; i++ {
		newID[i] = -1
		if has[i] && find(uint32(i)) == root {
			newID[i] = int32(len(g.Lat))
			g.Lat = append(g.Lat, lat[i])
			g.Lng = append(g.Lng, lng[i])
		}
	}
	st.Nodes = len(g.Lat)
	st.DroppedNodes = len(size) - 1
	degree := make([]uint32, st.Nodes+1)
	kept := edges[:0]
	for _, e := range edges {
		a, b := newID[e.a], newID[e.b]
		if a < 0 || b < 0 {
			continue
		}
		kept = append(kept, edge{uint32(a), uint32(b)})
		degree[a]++
		degree[b]++
	}
	g.FirstEdge = make([]uint32, st.Nodes+1)
	for i := 0; i < st.Nodes; i++ {
		g.FirstEdge[i+1] = g.FirstEdge[i] + degree[i]
	}
	g.EdgeTo = make([]uint32, g.FirstEdge[st.Nodes])
	g.EdgeLen = make([]float32, len(g.EdgeTo))
	fill := make([]uint32, st.Nodes)
	copy(fill, g.FirstEdge[:st.Nodes])
	add := func(a, b uint32, m float32) {
		g.EdgeTo[fill[a]] = b
		g.EdgeLen[fill[a]] = m
		fill[a]++
	}
	for _, e := range kept {
		m := float32(geo.Haversine(g.Point(e.a), g.Point(e.b)))
		add(e.a, e.b, m)
		add(e.b, e.a, m)
	}
	st.Edges = len(kept)
	// Рёбра узла по возрастанию соседа — стабильный порядок для воспроизводимости.
	for i := 0; i < st.Nodes; i++ {
		lo, hi := g.FirstEdge[i], g.FirstEdge[i+1]
		sort.Sort(edgeSorter{g.EdgeTo[lo:hi], g.EdgeLen[lo:hi]})
	}
	return &g, st, nil
}

type edgeSorter struct {
	to []uint32
	l  []float32
}

func (s edgeSorter) Len() int           { return len(s.to) }
func (s edgeSorter) Less(i, j int) bool { return s.to[i] < s.to[j] }
func (s edgeSorter) Swap(i, j int) {
	s.to[i], s.to[j] = s.to[j], s.to[i]
	s.l[i], s.l[j] = s.l[j], s.l[i]
}

func sign(x float64) float64 {
	if x < 0 {
		return -1
	}
	return 1
}

func scan(ctx context.Context, path string, setup func(*osmpbf.Scanner), fn func(osm.Object)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	s := osmpbf.New(ctx, f, runtime.GOMAXPROCS(0))
	defer s.Close()
	setup(s)
	for s.Scan() {
		fn(s.Object())
	}
	if err := s.Err(); err != nil && err != io.EOF {
		return err
	}
	return nil
}
