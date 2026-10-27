package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"sync"
	"time"
)

// Session ist eine angemeldete Browsersitzung.
type Session struct {
	ID       string
	CSRF     string
	Created  time.Time
	LastSeen time.Time
	stash    any // Zustand für die nächste Seite (Post/Redirect/Get): Meldung, Eingaben, Testergebnis
}

// Sessions speichert Sitzungen nur im Speicher (nach einem Neustart neu anmelden).
type Sessions struct {
	mu       sync.Mutex
	m        map[string]*Session
	Idle     time.Duration
	Absolute time.Duration
	Max      int
	now      func() time.Time
}

// NewSessions mit Standardwerten: 15 min Leerlauf, 8 h absolut, höchstens 5 Sitzungen.
func NewSessions() *Sessions {
	return &Sessions{m: map[string]*Session{}, Idle: 15 * time.Minute, Absolute: 8 * time.Hour, Max: 5, now: time.Now}
}

// RandomToken liefert 32 zufällige Bytes als base64url.
func RandomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Create legt eine neue Sitzung an (älteste fliegt bei Überlauf).
func (s *Sessions) Create() *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gc()
	for len(s.m) >= s.Max {
		var oldest *Session
		for _, v := range s.m {
			if oldest == nil || v.Created.Before(oldest.Created) {
				oldest = v
			}
		}
		delete(s.m, oldest.ID)
	}
	t := s.now()
	ss := &Session{ID: RandomToken(), CSRF: RandomToken(), Created: t, LastSeen: t}
	s.m[ss.ID] = ss
	return ss
}

// Get liefert eine gültige Sitzung und verlängert den Leerlauf-Timer.
func (s *Sessions) Get(id string) *Session {
	if id == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gc()
	ss, ok := s.m[id]
	if !ok {
		return nil
	}
	ss.LastSeen = s.now()
	return ss
}

// SetStash merkt den Zustand für die nächste angezeigte Seite vor (ersetzt einen vorhandenen).
func (s *Sessions) SetStash(id string, v any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ss, ok := s.m[id]; ok {
		ss.stash = v
	}
}

// PopStash liefert und löscht den vorgemerkten Zustand (nil, wenn keiner da ist).
func (s *Sessions) PopStash(id string) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, ok := s.m[id]
	if !ok {
		return nil
	}
	v := ss.stash
	ss.stash = nil
	return v
}

// Delete beendet eine Sitzung.
func (s *Sessions) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, id)
}

// DeleteAll beendet alle Sitzungen.
func (s *Sessions) DeleteAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m = map[string]*Session{}
}

func (s *Sessions) gc() {
	t := s.now()
	for id, v := range s.m {
		if t.Sub(v.LastSeen) > s.Idle || t.Sub(v.Created) > s.Absolute {
			delete(s.m, id)
		}
	}
}

// TokenEqual vergleicht zwei Tokens in konstanter Zeit.
func TokenEqual(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
