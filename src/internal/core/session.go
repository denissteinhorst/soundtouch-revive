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

const nogroup = 65534

type session struct {
	mu sync.Mutex
	pw string
}

// AuthPath, ShadowPath, OrigShadow: Pfade unter BaseDir.
func (s *Server) authPath() string { return filepath.Join(s.BaseDir, "data/auth.json") }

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
	go s.BootScreen(context.Background(), 60)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
