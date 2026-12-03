// Package clock — часы сервера. Обычно это настоящее время; в демо-режиме —
// «виртуальное»: стартует с заданного времени дня и идёт быстрее настоящего,
// чтобы демонстрационные смены были в разгаре в любое время суток.
package clock

import "time"

// Clock — источник текущего момента.
type Clock interface {
	Now() time.Time
	Speed() float64
}

// Real — настоящее время.
type Real struct{}

func (Real) Now() time.Time { return time.Now().UTC() }
func (Real) Speed() float64 { return 1 }

// Virtual — виртуальные часы демо-режима.
type Virtual struct {
	realStart time.Time
	vStart    time.Time
	speed     float64
}

// NewVirtual: сегодня в startSec (секунды от полуночи в поясе loc), скорость speed.
func NewVirtual(loc *time.Location, startSec int, speed float64) *Virtual {
	now := time.Now()
	y, m, d := now.In(loc).Date()
	v := time.Date(y, m, d, 0, 0, 0, 0, loc).Add(time.Duration(startSec) * time.Second)
	return &Virtual{realStart: now, vStart: v.UTC(), speed: speed}
}

func (v *Virtual) Now() time.Time {
	return v.vStart.Add(time.Duration(float64(time.Since(v.realStart)) * v.speed)).UTC()
}

func (v *Virtual) Speed() float64 { return v.speed }
