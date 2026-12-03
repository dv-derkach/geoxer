// Package geo — общие геометрические помощники: расстояния, полилинии, проекции.
package geo

import "math"

// LatLng — точка на карте (WGS 84).
type LatLng struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

const earthR = 6371000.0

func rad(d float64) float64 { return d * math.Pi / 180 }

// Haversine — расстояние по большому кругу, м.
func Haversine(a, b LatLng) float64 {
	dLat := rad(b.Lat - a.Lat)
	dLng := rad(b.Lng - a.Lng)
	s := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(rad(a.Lat))*math.Cos(rad(b.Lat))*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthR * math.Asin(math.Sqrt(s))
}

// Offset сдвигает точку на dx (восток) и dy (север) метров.
func Offset(p LatLng, dxM, dyM float64) LatLng {
	return LatLng{Lat: p.Lat + dyM/111320, Lng: p.Lng + dxM/(111320*math.Cos(rad(p.Lat)))}
}

// Lerp — точка на отрезке a→b, t в [0..1].
func Lerp(a, b LatLng, t float64) LatLng {
	return LatLng{Lat: a.Lat + (b.Lat-a.Lat)*t, Lng: a.Lng + (b.Lng-a.Lng)*t}
}

// DistToSegment — расстояние от точки до отрезка, м (локальная плоская проекция).
func DistToSegment(p, a, b LatLng) float64 {
	d, _ := ProjectToSegment(p, a, b)
	return d
}

// ProjectToSegment возвращает расстояние до отрезка и долю t (0..1) проекции от a.
func ProjectToSegment(p, a, b LatLng) (float64, float64) {
	kx := 111320 * math.Cos(rad(p.Lat))
	ky := 111320.0
	ax, ay := (a.Lng-p.Lng)*kx, (a.Lat-p.Lat)*ky
	bx, by := (b.Lng-p.Lng)*kx, (b.Lat-p.Lat)*ky
	dx, dy := bx-ax, by-ay
	l2 := dx*dx + dy*dy
	t := 0.0
	if l2 > 0 {
		t = -(ax*dx + ay*dy) / l2
	}
	t = math.Max(0, math.Min(1, t))
	cx, cy := ax+dx*t, ay+dy*t
	return math.Sqrt(cx*cx + cy*cy), t
}

// Line — полилиния [[lat, lng], …] в формате контракта API.
type Line [][2]float64

// DistToLine — расстояние от точки до полилинии, м.
func DistToLine(p LatLng, line Line) float64 {
	if len(line) == 0 {
		return math.Inf(1)
	}
	if len(line) == 1 {
		return Haversine(p, LatLng{line[0][0], line[0][1]})
	}
	best := math.Inf(1)
	for i := 1; i < len(line); i++ {
		d := DistToSegment(p, LatLng{line[i-1][0], line[i-1][1]}, LatLng{line[i][0], line[i][1]})
		if d < best {
			best = d
		}
	}
	return best
}

// LineMeters — длина полилинии, м.
func LineMeters(line Line) float64 {
	m := 0.0
	for i := 1; i < len(line); i++ {
		m += Haversine(LatLng{line[i-1][0], line[i-1][1]}, LatLng{line[i][0], line[i][1]})
	}
	return m
}

// Round6 округляет координату до 6 знаков (~10 см).
func Round6(x float64) float64 { return math.Round(x*1e6) / 1e6 }

// Simplify — упрощение полилинии Дугласа–Пекера с допуском tol метров.
func Simplify(line Line, tol float64) Line {
	if len(line) < 3 {
		return line
	}
	keep := make([]bool, len(line))
	keep[0], keep[len(line)-1] = true, true
	var rec func(i, j int)
	rec = func(i, j int) {
		if j <= i+1 {
			return
		}
		a := LatLng{line[i][0], line[i][1]}
		b := LatLng{line[j][0], line[j][1]}
		best, bi := -1.0, -1
		for k := i + 1; k < j; k++ {
			d := DistToSegment(LatLng{line[k][0], line[k][1]}, a, b)
			if d > best {
				best, bi = d, k
			}
		}
		if best > tol {
			keep[bi] = true
			rec(i, bi)
			rec(bi, j)
		}
	}
	rec(0, len(line)-1)
	out := make(Line, 0, len(line)/2+2)
	for i, k := range keep {
		if k {
			out = append(out, [2]float64{Round6(line[i][0]), Round6(line[i][1])})
		}
	}
	return out
}
