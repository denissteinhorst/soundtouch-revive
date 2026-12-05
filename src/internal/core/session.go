package core

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"soundtouch-revive/internal/auth"
	"soundtouch-revive/internal/config"
)

// Sitzungspasswort: Bei jedem Start (und auf Anforderung) erzeugt core ein neues Passwort NNNN-NNNN
// für die Weboberfläche. Es wird nur als PBKDF2-Hash gespeichert und im Display angezeigt; Klartext
// existiert nur im Speicher von core. SSH bleibt bewusst ohne Passwort (Entscheidung des Nutzers):
// sshd läuft nur mit gestecktem Wartungs-Stick und ist nur aus dem lokalen Netz erreichbar.
// SoundTouch 10 (ohne Display und LAN): Das Passwort wird vorgelesen (Lauter + Leiser im Standby),
// sshd läuft dauerhaft, ist aber nur über das USB-Kabel erreichbar (strev-fw.sh).

const nogroup = 65534

type session struct {
	mu sync.Mutex
	pw string
}

// AuthPath, ShadowPath, OrigShadow: Pfade unter BaseDir.
func (s *Server) authPath() string { return filepath.Join(s.BaseDir, "data/auth.json") }

// SessionFile hält das Sitzungspasswort im RAM (tmpfs, 0600 root), damit ein Neustart von core
// (z. B. beim Einspielen einer neuen Version) das Passwort nicht ändert. Beim Geräteneustart ist
// die Datei weg, und es wird ein neues Passwort erzeugt.
const SessionFile = "/var/volatile/strev/session"

// ResumeSession übernimmt ein Sitzungspasswort aus SessionFile. true = übernommen.
func (s *Server) ResumeSession() bool {
	b, err := os.ReadFile(SessionFile)
	if err != nil {
		return false
	}
	pw := string(b)
	if !auth.FormatRe.MatchString(pw) {
		return false
	}
	if rec, err := auth.LoadRecord(s.authPath()); err != nil || !rec.Verify(pw) {
		return false
	}
	s.sess.mu.Lock()
	s.sess.pw = pw
	s.sess.mu.Unlock()
	log.Printf("session: Sitzungspasswort übernommen (gleicher Gerätestart)")
	return true
}

// SessionPassword liefert das aktuelle Sitzungspasswort (nur für die Anzeige).
func (s *Server) SessionPassword() string {
	s.sess.mu.Lock()
	defer s.sess.mu.Unlock()
	return s.sess.pw
}

// RenewSession erzeugt ein neues Sitzungspasswort und setzt es für Weboberfläche und SSH.
func (s *Server) RenewSession() (string, error) {
	pw, err := auth.Generate()
	if err != nil {
		return "", err
	}
	rec, err := auth.NewRecord(pw, auth.MinIter)
	if err != nil {
		return "", err
	}
	b, _ := json.MarshalIndent(rec, "", "  ")
	if err := config.WriteAtomic(s.authPath(), append(b, '\n'), 0o640); err != nil {
		return "", fmt.Errorf("auth.json: %w", err)
	}
	if os.Getuid() == 0 {
		_ = os.Chown(s.authPath(), 0, nogroup)
		_ = os.Chmod(filepath.Dir(s.authPath()), 0o750)
		_ = os.Chown(filepath.Dir(s.authPath()), 0, nogroup)
	}
	if err := config.WriteAtomic(SessionFile, []byte(pw), 0o600); err != nil {
		log.Printf("session: %v", err)
	}
	s.sess.mu.Lock()
	s.sess.pw = pw
	s.sess.mu.Unlock()
	log.Printf("session: neues Sitzungspasswort gesetzt")
	return pw, nil
}

// sessionRenew: POST /internal/session/renew → neues Passwort, Boot-Bildschirm erneut anzeigen.
func (s *Server) sessionRenew(w http.ResponseWriter, r *http.Request) {
	if _, err := s.RenewSession(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if s.Display == nil && s.Voice != nil {
		go s.Announce(context.Background())
	} else {
		go s.BootScreen(context.Background(), BootSeconds)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
