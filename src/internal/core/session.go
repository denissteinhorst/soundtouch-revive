package core

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"soundtouch-revive/internal/auth"
	"soundtouch-revive/internal/config"
)

// Sitzungspasswort: Bei jedem Start (und auf Anforderung) erzeugt core ein neues Passwort NNNN-NNNN.
// Es wird nur als Hash gespeichert (PBKDF2 für die Weboberfläche, SHA-512-crypt als root-Passwort
// für SSH) und im Display angezeigt; Klartext existiert nur im Speicher von core.

const (
	nogroup     = 65534
	shadowRound = 100_000
)

type session struct {
	mu sync.Mutex
	pw string
}

// AuthPath, ShadowPath, OrigShadow: Pfade unter BaseDir.
func (s *Server) authPath() string   { return filepath.Join(s.BaseDir, "data/auth.json") }
func (s *Server) shadowPath() string { return filepath.Join(s.BaseDir, "etc/shadow") }
func (s *Server) origShadow() string { return filepath.Join(s.BaseDir, "etc/orig/shadow") }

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
	if err := s.writeShadow(pw); err != nil {
		log.Printf("session: root-Passwort nicht gesetzt: %v", err)
	}
	s.sess.mu.Lock()
	s.sess.pw = pw
	s.sess.mu.Unlock()
	log.Printf("session: neues Sitzungspasswort gesetzt")
	return pw, nil
}

func randomSalt(n int) (string, error) {
	out := make([]byte, n)
	max := big.NewInt(int64(len(auth.SaltChars)))
	for i := range out {
		k, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = auth.SaltChars[k.Int64()]
	}
	return string(out), nil
}

// writeShadow setzt das root-Passwort in der überlagerten shadow-Datei und hängt sie neu ein.
func (s *Server) writeShadow(pw string) error {
	orig, err := os.ReadFile(s.origShadow())
	if err != nil {
		return fmt.Errorf("Original-shadow fehlt: %w", err)
	}
	salt, err := randomSalt(16)
	if err != nil {
		return err
	}
	hash := auth.SHA512Crypt(pw, salt, shadowRound)
	var lines []string
	found := false
	for _, l := range strings.Split(strings.TrimRight(string(orig), "\n"), "\n") {
		f := strings.Split(l, ":")
		if len(f) >= 2 && f[0] == "root" {
			f[1] = hash
			l = strings.Join(f, ":")
			found = true
		}
		lines = append(lines, l)
	}
	if !found {
		return errors.New("kein root-Eintrag in shadow")
	}
	if err := config.WriteAtomic(s.shadowPath(), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	// Der Bind-Mount hängt am alten Inode → neu einhängen
	mounts, _ := os.ReadFile("/proc/mounts")
	if strings.Contains(string(mounts), " /etc/shadow ") {
		if out, err := exec.Command("/bin/umount", "/etc/shadow").CombinedOutput(); err != nil {
			return fmt.Errorf("umount: %v %s", err, out)
		}
	}
	if out, err := exec.Command("/bin/mount", "-o", "bind", s.shadowPath(), "/etc/shadow").CombinedOutput(); err != nil {
		return fmt.Errorf("mount: %v %s", err, out)
	}
	return nil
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
