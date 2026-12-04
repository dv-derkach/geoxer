// Package optimize — порядок обхода точек смены: задача коммивояжёра с мягкими
// временными окнами (TSP with soft time windows). Готовые солверы не используются.
//
// Модель:
//   - старт в известной точке и в известный момент (начало смены или «сейчас»);
//   - у точки может быть окно «с–до»: раньше начала окна сотрудник не приходит
//     (ждёт), позже конца — опоздание со штрафом, маршрут всё равно строится;
//   - время на точке (обслуживание);
//   - конец — база или «Произвольное» (открытый маршрут: фиктивная точка с нулевыми
//     расстояниями — маршрут заканчивается на последнем заказе);
//   - конец смены мягкий: работа после него штрафуется.
//
// Цель: время всего маршрута + LateWeight × суммарное опоздание + OverWeight × переработка.
//
// Алгоритмы:
//   - до ExactMax точек — точный Хелд–Карп (динамика по подмножествам) с парето-метками
//     (время, штраф), поэтому окна учитываются без потери точности;
//   - больше — начальный маршрут (ближайший сосед по «срочности» и дешёвая вставка,
//     берётся лучший), локальный поиск 2-opt и Or-opt, затем имитация отжига
//     и финальный локальный поиск.
package optimize

import (
	"math"
	"time"
)

const (
	LateWeight = 4.0 // секунда опоздания стоит как 4 секунды пути
	OverWeight = 3.0 // секунда после конца смены — как 3 секунды пути
	ExactMax   = 10  // до стольких точек — точный алгоритм
)

// Stop — точка маршрута. Времена — секунды от полуночи по часовому поясу организации.
type Stop struct {
	ID      string
	From    *int // начало окна
	To      *int // конец окна
	Service int  // время на точке, с
}

// Problem — задача для одной смены. Dur — время в пути между узлами, с:
// узел 0 — старт, 1..n — точки Stops, n+1 — конечная база (если HasEnd).
type Problem struct {
	StartT   int
	Stops    []Stop
	HasEnd   bool
	ShiftEnd *int
	Dur      [][]float64
}

// Visit — расписание одной точки.
type Visit struct {
	Arrive float64 // приход (с учётом ожидания начала окна)
	Late   float64 // опоздание к концу окна, с
	Leave  float64
}

// Schedule — расписание порядка обхода.
type Schedule struct {
	Visits    []Visit // в порядке обхода
	EndArrive float64
	LateSum   float64
	Cost      float64
}

func (p *Problem) n() int { return len(p.Stops) }

func (p *Problem) endNode() int { return p.n() + 1 }

// Evaluate — расписание для порядка order (индексы в Stops).
func (p *Problem) Evaluate(order []int) Schedule {
	s := Schedule{Visits: make([]Visit, len(order))}
	t := float64(p.StartT)
	at := 0
	for k, i := range order {
		st := p.Stops[i]
		arrive := t + p.Dur[at][i+1]
		if st.From != nil && arrive < float64(*st.From) {
			arrive = float64(*st.From)
		}
		late := 0.0
		if st.To != nil && arrive > float64(*st.To) {
			late = arrive - float64(*st.To)
		}
		s.LateSum += late
		t = arrive + float64(st.Service)
		s.Visits[k] = Visit{Arrive: arrive, Late: late, Leave: t}
		at = i + 1
	}
	if p.HasEnd {
		t += p.Dur[at][p.endNode()]
	}
	s.EndArrive = t
	s.Cost = p.cost(t, s.LateSum)
	return s
}

func (p *Problem) cost(end, lateSum float64) float64 {
	c := end - float64(p.StartT) + LateWeight*lateSum
	if p.ShiftEnd != nil && end > float64(*p.ShiftEnd) {
		c += OverWeight * (end - float64(*p.ShiftEnd))
	}
	return c
}

// costOnly — то же, что Evaluate, без выделения памяти (для перебора).
func (p *Problem) costOnly(order []int) float64 {
	t := float64(p.StartT)
	at := 0
	lateSum := 0.0
	for _, i := range order {
		st := &p.Stops[i]
		arrive := t + p.Dur[at][i+1]
		if st.From != nil && arrive < float64(*st.From) {
			arrive = float64(*st.From)
		}
		if st.To != nil && arrive > float64(*st.To) {
			lateSum += arrive - float64(*st.To)
		}
		t = arrive + float64(st.Service)
		at = i + 1
	}
	if p.HasEnd {
		t += p.Dur[at][p.endNode()]
	}
	return p.cost(t, lateSum)
}

// Options — ограничения на время работы эвристик.
type Options struct {
	TimeLimit time.Duration // на отжиг; по умолчанию 400 мс
	Seed      uint64
}

// Solve возвращает лучший найденный порядок обхода (индексы в Stops).
func Solve(p *Problem, opt Options) []int {
	n := p.n()
	switch {
	case n == 0:
		return nil
	case n == 1:
		return []int{0}
	case n <= ExactMax:
		return heldKarp(p)
	}
	if opt.TimeLimit == 0 {
		opt.TimeLimit = 400 * time.Millisecond
	}
	best := nearestNeighbor(p)
	if ins := cheapestInsertion(p); p.costOnly(ins) < p.costOnly(best) {
		best = ins
	}
	best = localSearch(p, best)
	best = anneal(p, best, opt)
	return localSearch(p, best)
}

// ---------- Точный алгоритм: Хелд–Карп ----------

// Метка состояния (подмножество S, последняя точка j): момент ухода с j и штраф
// за опоздания. Метка a доминирует b, если и время, и штраф не хуже. Для каждого
// состояния храним только недоминируемые метки, поэтому результат точный и при окнах.
type label struct {
	t, pen float64
	prev   int32 // индекс метки в состоянии (S \ {j}, prevJ)
	prevJ  int8
}

const maxLabels = 24

func heldKarp(p *Problem) []int {
	n := p.n()
	full := 1 << n
	states := make([][]label, full*n) // [S*n + j]
	idx := func(S, j int) int { return S*n + j }
	for j := 0; j < n; j++ {
		t, pen := p.step(float64(p.StartT), 0, j)
		states[idx(1<<j, j)] = []label{{t: t, pen: pen, prev: -1, prevJ: -1}}
	}
	for S := 1; S < full; S++ {
		for j := 0; j < n; j++ {
			if S&(1<<j) == 0 {
				continue
			}
			cur := states[idx(S, j)]
			if len(cur) == 0 {
				continue
			}
			for k := 0; k < n; k++ {
				if S&(1<<k) != 0 {
					continue
				}
				S2 := S | 1<<k
				for li, l := range cur {
					t, pen := p.step(l.t, j+1, k)
					states[idx(S2, k)] = addLabel(states[idx(S2, k)], label{t: t, pen: l.pen + pen, prev: int32(li), prevJ: int8(j)})
				}
			}
		}
	}
	// Завершение: путь до конечной базы и штраф за переработку.
	bestCost, bestJ, bestL := math.Inf(1), -1, -1
	for j := 0; j < n; j++ {
		for li, l := range states[idx(full-1, j)] {
			end := l.t
			if p.HasEnd {
				end += p.Dur[j+1][p.endNode()]
			}
			c := end - float64(p.StartT) + l.pen
			if p.ShiftEnd != nil && end > float64(*p.ShiftEnd) {
				c += OverWeight * (end - float64(*p.ShiftEnd))
			}
			if c < bestCost {
				bestCost, bestJ, bestL = c, j, li
			}
		}
	}
	order := make([]int, 0, n)
	S, j, li := full-1, bestJ, bestL
	for j >= 0 {
		order = append(order, j)
		l := states[idx(S, j)][li]
		S &^= 1 << j
		j, li = int(l.prevJ), int(l.prev)
	}
	for a, b := 0, len(order)-1; a < b; a, b = a+1, b-1 {
		order[a], order[b] = order[b], order[a]
	}
	return order
}

// step — уход с точки k, если вышли из узла from в момент t; и штраф за опоздание.
func (p *Problem) step(t float64, from, k int) (float64, float64) {
	st := &p.Stops[k]
	arrive := t + p.Dur[from][k+1]
	if st.From != nil && arrive < float64(*st.From) {
		arrive = float64(*st.From)
	}
	pen := 0.0
	if st.To != nil && arrive > float64(*st.To) {
		pen = LateWeight * (arrive - float64(*st.To))
	}
	return arrive + float64(st.Service), pen
}

func addLabel(ls []label, x label) []label {
	for _, l := range ls {
		if l.t <= x.t && l.pen <= x.pen {
			return ls // x доминируется
		}
	}
	out := ls[:0]
	for _, l := range ls {
		if !(x.t <= l.t && x.pen <= l.pen) {
			out = append(out, l)
		}
	}
	out = append(out, x)
	if len(out) > maxLabels {
		// Защита от взрыва числа меток: выбрасываем худшую по сумме.
		w := 0
		for i := range out {
			if out[i].t+out[i].pen > out[w].t+out[w].pen {
				w = i
			}
		}
		out = append(out[:w], out[w+1:]...)
	}
	return out
}
