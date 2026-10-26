package auth

import (
	"sync"
	"time"
)

// Limiter sperrt nach Fehlversuchen: pro IP nach 5 Fehlern 15 min (danach verdoppelt bis 24 h),
// global nach 20 Fehlern in 15 min für 15 min.
type Limiter struct {
	mu        sync.Mutex
	ip        map[string]*ipState
	global    []time.Time
	globalTil time.Time
	now       func() time.Time

	PerIP      int
	Base       time.Duration
	MaxLock    time.Duration
	GlobalMax  int
	GlobalWin  time.Duration
	GlobalLock time.Duration
}

type ipState struct {
	fails   int
	lockTil time.Time
	lockDur time.Duration
	last    time.Time
}

// NewLimiter mit Standardwerten.
func NewLimiter() *Limiter {
	return &Limiter{
		ip: map[string]*ipState{}, now: time.Now,
		PerIP: 5, Base: 15 * time.Minute, MaxLock: 24 * time.Hour,
		GlobalMax: 20, GlobalWin: 15 * time.Minute, GlobalLock: 15 * time.Minute,
	}
}

// Blocked meldet, ob ein Versuch von ip jetzt gesperrt ist, und wie lange noch.
func (l *Limiter) Blocked(ip string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	if t.Before(l.globalTil) {
		return true, l.globalTil.Sub(t)
	}
	if s, ok := l.ip[ip]; ok && t.Before(s.lockTil) {
		return true, s.lockTil.Sub(t)
	}
	return false, 0
}

// Fail registriert einen Fehlversuch.
func (l *Limiter) Fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	s, ok := l.ip[ip]
	if !ok {
		s = &ipState{}
		l.ip[ip] = s
	}
	s.fails++
	s.last = t
	if s.fails >= l.PerIP {
		if s.lockDur == 0 {
			s.lockDur = l.Base
		} else {
			s.lockDur *= 2
			if s.lockDur > l.MaxLock {
				s.lockDur = l.MaxLock
			}
		}
		s.lockTil = t.Add(s.lockDur)
		s.fails = 0
	}
	cut := t.Add(-l.GlobalWin)
	kept := l.global[:0]
	for _, g := range l.global {
		if g.After(cut) {
			kept = append(kept, g)
		}
	}
	l.global = append(kept, t)
	if len(l.global) >= l.GlobalMax {
		l.globalTil = t.Add(l.GlobalLock)
		l.global = l.global[:0]
	}
	// Speicher begrenzen: alte Einträge ohne Sperre entfernen
	if len(l.ip) > 1000 {
		for k, v := range l.ip {
			if t.After(v.lockTil) && t.Sub(v.last) > l.MaxLock {
				delete(l.ip, k)
			}
		}
	}
}

// Success setzt den Fehlerzähler der IP zurück (die Sperrdauer-Eskalation bleibt).
func (l *Limiter) Success(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s, ok := l.ip[ip]; ok {
		s.fails = 0
	}
}
