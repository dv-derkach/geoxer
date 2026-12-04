package optimize

import (
	"math"
	"time"
)

// nearestNeighbor — жадное построение: на каждом шаге идём к точке с наименьшей
// «срочностью» — время прихода плюс штраф за опоздание, ожидание и запас до конца окна
// (точку с близким концом окна выгоднее взять раньше).
func nearestNeighbor(p *Problem) []int {
	n := p.n()
	used := make([]bool, n)
	order := make([]int, 0, n)
	t := float64(p.StartT)
	at := 0
	for len(order) < n {
		bi, bc := -1, math.Inf(1)
		for i := 0; i < n; i++ {
			if used[i] {
				continue
			}
			st := &p.Stops[i]
			arrive := t + p.Dur[at][i+1]
			late, wait, slack := 0.0, 0.0, 1800.0
			if st.To != nil {
				late = math.Max(0, arrive-float64(*st.To))
				slack = math.Max(0, float64(*st.To)-arrive) / 6
			}
			if st.From != nil {
				wait = math.Max(0, float64(*st.From)-arrive)
			}
			c := arrive + LateWeight*late + 0.7*wait + slack
			if c < bc {
				bi, bc = i, c
			}
		}
		used[bi] = true
		order = append(order, bi)
		t, _ = p.step(t, at, bi)
		at = bi + 1
	}
	return order
}

// cheapestInsertion — дешёвая вставка: точки с окнами (по раннему концу окна),
// затем без окон, каждая встаёт на позицию с наименьшим ростом цели.
func cheapestInsertion(p *Problem) []int {
	n := p.n()
	pending := make([]int, n)
	for i := range pending {
		pending[i] = i
	}
	key := func(i int) float64 {
		if p.Stops[i].To != nil {
			return float64(*p.Stops[i].To)
		}
		return math.Inf(1)
	}
	// сортировка вставками: n небольшое
	for i := 1; i < n; i++ {
		for j := i; j > 0 && key(pending[j]) < key(pending[j-1]); j-- {
			pending[j], pending[j-1] = pending[j-1], pending[j]
		}
	}
	order := make([]int, 0, n)
	buf := make([]int, 0, n)
	for _, x := range pending {
		bestPos, bestCost := 0, math.Inf(1)
		for pos := 0; pos <= len(order); pos++ {
			buf = append(append(append(buf[:0], order[:pos]...), x), order[pos:]...)
			if c := p.costOnly(buf); c < bestCost {
				bestPos, bestCost = pos, c
			}
		}
		order = append(order, 0)
		copy(order[bestPos+1:], order[bestPos:])
		order[bestPos] = x
	}
	return order
}

// localSearch — 2-opt (разворот отрезка) и Or-opt (перенос цепочки из 1–3 точек)
// с первым улучшением, пока улучшается.
func localSearch(p *Problem, order []int) []int {
	n := len(order)
	cur := append([]int(nil), order...)
	curCost := p.costOnly(cur)
	cand := make([]int, n)
	for improved, guard := true, 0; improved && guard < 200; guard++ {
		improved = false
		// 2-opt
		for i := 0; i < n-1; i++ {
			for k := i + 1; k < n; k++ {
				copy(cand, cur)
				reverse(cand[i : k+1])
				if c := p.costOnly(cand); c+1e-6 < curCost {
					cur, cand = cand, cur
					curCost = c
					improved = true
				}
			}
		}
		// Or-opt
		for l := 1; l <= 3 && l < n; l++ {
			for i := 0; i+l <= n; i++ {
				for j := 0; j <= n-l; j++ {
					if j == i {
						continue
					}
					moveSegment(cand, cur, i, l, j)
					if c := p.costOnly(cand); c+1e-6 < curCost {
						cur, cand = cand, cur
						curCost = c
						improved = true
					}
				}
			}
		}
	}
	return cur
}

func reverse(a []int) {
	for i, j := 0, len(a)-1; i < j; i, j = i+1, j-1 {
		a[i], a[j] = a[j], a[i]
	}
}

// moveSegment кладёт в dst порядок src, где цепочка src[i:i+l] перенесена так,
// чтобы начинаться с позиции j в итоговом порядке.
func moveSegment(dst, src []int, i, l, j int) {
	rest := make([]int, 0, len(src)-l)
	rest = append(rest, src[:i]...)
	rest = append(rest, src[i+l:]...)
	k := 0
	for pos := 0; pos < len(src); pos++ {
		switch {
		case pos >= j && pos < j+l:
			dst[pos] = src[i+pos-j]
		default:
			dst[pos] = rest[k]
			k++
		}
	}
}

// rng — xorshift64*: детерминированный генератор, чтобы расчёт повторялся.
type rng uint64

func (r *rng) next() uint64 {
	x := uint64(*r)
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	*r = rng(x)
	return x * 2685821657736338717
}

func (r *rng) intn(n int) int { return int(r.next() % uint64(n)) }

func (r *rng) float() float64 { return float64(r.next()>>11) / (1 << 53) }

// anneal — имитация отжига: случайные ходы (разворот отрезка, перенос цепочки,
// обмен двух точек); ухудшение принимается с вероятностью exp(-Δ/T),
// температура убывает геометрически. Возвращает лучший встреченный порядок.
func anneal(p *Problem, start []int, opt Options) []int {
	n := len(start)
	seed := opt.Seed
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15 ^ uint64(n)*1000003
	}
	r := rng(seed)
	cur := append([]int(nil), start...)
	curCost := p.costOnly(cur)
	best := append([]int(nil), cur...)
	bestCost := curCost
	cand := make([]int, n)

	// Начальная температура: средний рост цели на случайном ходе.
	sum, cnt := 0.0, 0
	for k := 0; k < 50; k++ {
		randomMove(&r, cand, cur)
		if d := p.costOnly(cand) - curCost; d > 0 {
			sum += d
			cnt++
		}
	}
	t0 := 60.0
	if cnt > 0 {
		t0 = sum / float64(cnt)
	}
	tEnd := t0 / 1000
	deadline := time.Now().Add(opt.TimeLimit)
	const batch = 200
	maxIter := 4000 * n
	for it := 0; it < maxIter; it += batch {
		frac := float64(it) / float64(maxIter)
		if time.Now().After(deadline) {
			break
		}
		T := t0 * math.Pow(tEnd/t0, frac)
		for b := 0; b < batch; b++ {
			randomMove(&r, cand, cur)
			c := p.costOnly(cand)
			d := c - curCost
			if d <= 0 || r.float() < math.Exp(-d/T) {
				cur, cand = cand, cur
				curCost = c
				if c < bestCost-1e-6 {
					bestCost = c
					copy(best, cur)
				}
			}
		}
	}
	return best
}

func randomMove(r *rng, dst, src []int) {
	n := len(src)
	copy(dst, src)
	switch r.intn(3) {
	case 0: // 2-opt
		i, k := r.intn(n), r.intn(n)
		if i > k {
			i, k = k, i
		}
		reverse(dst[i : k+1])
	case 1: // Or-opt
		l := 1 + r.intn(3)
		if l >= n {
			l = 1
		}
		i := r.intn(n - l + 1)
		j := r.intn(n - l + 1)
		moveSegment(dst, src, i, l, j)
	default: // обмен
		i, k := r.intn(n), r.intn(n)
		dst[i], dst[k] = dst[k], dst[i]
	}
}
