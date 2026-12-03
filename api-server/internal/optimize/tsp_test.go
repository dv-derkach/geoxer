package optimize

import (
	"math"
	"math/rand"
	"testing"
)

func randomProblem(r *rand.Rand, n int, hasEnd bool) *Problem {
	type pt struct{ x, y float64 }
	pts := make([]pt, n+2)
	for i := range pts {
		pts[i] = pt{r.Float64() * 3000, r.Float64() * 3000}
	}
	dur := make([][]float64, n+2)
	for i := range dur {
		dur[i] = make([]float64, n+2)
		for j := range dur[i] {
			dur[i][j] = math.Hypot(pts[i].x-pts[j].x, pts[i].y-pts[j].y) * 1.3 / 1.39
		}
	}
	p := &Problem{StartT: 9 * 3600, HasEnd: hasEnd, Dur: dur}
	for i := 0; i < n; i++ {
		s := Stop{Service: 300}
		if r.Intn(3) == 0 {
			f := 9*3600 + r.Intn(6)*1800
			t := f + 1800
			s.From, s.To = &f, &t
		}
		p.Stops = append(p.Stops, s)
	}
	end := 13 * 3600
	p.ShiftEnd = &end
	return p
}

func brute(p *Problem) float64 {
	n := p.n()
	perm := make([]int, n)
	for i := range perm {
		perm[i] = i
	}
	best := math.Inf(1)
	var rec func(k int)
	rec = func(k int) {
		if k == n {
			if c := p.costOnly(perm); c < best {
				best = c
			}
			return
		}
		for i := k; i < n; i++ {
			perm[k], perm[i] = perm[i], perm[k]
			rec(k + 1)
			perm[k], perm[i] = perm[i], perm[k]
		}
	}
	rec(0)
	return best
}

func TestHeldKarpIsExact(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for it := 0; it < 40; it++ {
		n := 2 + r.Intn(6)
		p := randomProblem(r, n, it%2 == 0)
		got := p.costOnly(heldKarp(p))
		want := brute(p)
		if math.Abs(got-want) > 1e-6 {
			t.Fatalf("n=%d: Хелд–Карп %.1f, перебор %.1f", n, got, want)
		}
	}
}

func TestHeuristicsCloseToExact(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	worst := 0.0
	for it := 0; it < 10; it++ {
		p := randomProblem(r, 9, it%2 == 0)
		exact := p.costOnly(heldKarp(p))
		h := nearestNeighbor(p)
		h = localSearch(p, h)
		h = anneal(p, h, Options{TimeLimit: 1e8})
		h = localSearch(p, h)
		gap := p.costOnly(h)/exact - 1
		worst = math.Max(worst, gap)
	}
	if worst > 0.05 {
		t.Fatalf("эвристики хуже точного на %.1f%%", worst*100)
	}
	t.Logf("наибольший отрыв эвристик от точного: %.2f%%", worst*100)
}

func TestSolveLarge(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	p := randomProblem(r, 40, false)
	order := Solve(p, Options{})
	seen := map[int]bool{}
	for _, i := range order {
		seen[i] = true
	}
	if len(order) != 40 || len(seen) != 40 {
		t.Fatalf("порядок неполный: %v", order)
	}
	ident := make([]int, 40)
	for i := range ident {
		ident[i] = i
	}
	if p.costOnly(order) >= p.costOnly(ident) {
		t.Fatal("оптимизация не улучшила порядок")
	}
}
