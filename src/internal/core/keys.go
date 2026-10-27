package core

import (
	"bufio"
	"context"
	"log"
	"os/exec"
	"strings"
	"time"
)

// Tastenkombination Lauter + Leiser im Standby → Einrichtungs-Bildschirm (Adresse und aktuelles
// Sitzungspasswort), ohne das Gerät neu zu starten.
//
// Die Tasten erreichen Linux nicht als Eingabegerät, sondern nur BoseApp. Die meldet jede Taste im
// Syslog; zwei gleichzeitig gedrückte Tasten erscheinen nacheinander (erst Lauter, dann Leiser).
// Im Standby verwirft BoseApp beide („UnHandled Msg“), die Lautstärke ändert sich also nicht.
// Während der Wiedergabe würde die Kombination die Lautstärke verstellen, deshalb nur im Standby.

// comboWindow: so dicht müssen Lauter und Leiser aufeinander folgen.
const comboWindow = 600 * time.Millisecond

// comboDetector erkennt Lauter und Leiser (beliebige Reihenfolge) innerhalb von comboWindow.
type comboDetector struct {
	last    string // "up" oder "down"
	lastAt  time.Time
	pending bool
}

// Feed wertet eine Syslog-Zeile aus. true = Kombination erkannt.
func (d *comboDetector) Feed(line string, now time.Time) bool {
	var k string
	switch {
	case strings.Contains(line, "HandleMessage(EVT_VOLUME_UP) >> Standby"):
		k = "up"
	case strings.Contains(line, "HandleMessage(EVT_VOLUME_DOWN) >> Standby"):
		k = "down"
	default:
		return false
	}
	if d.pending && k != d.last && now.Sub(d.lastAt) <= comboWindow {
		d.pending = false
		return true
	}
	d.last, d.lastAt, d.pending = k, now, true
	return false
}

// KeyLoop liest das Syslog mit und zeigt bei Lauter + Leiser im Standby den Einrichtungs-Bildschirm.
func (s *Server) KeyLoop(ctx context.Context) {
	if s.Display == nil {
		return
	}
	for ctx.Err() == nil {
		if err := s.readKeys(ctx); err != nil {
			log.Printf("tasten: logread: %v", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(10 * time.Second):
		}
	}
}

func (s *Server) readKeys(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "/sbin/logread", "-f")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var d comboDetector
	// logread gibt zuerst den vorhandenen Puffer aus; alte Tastendrücke darin nicht auswerten
	skipUntil := time.Now().Add(3 * time.Second)
	var shown time.Time
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64<<10), 1<<20) // BoseApp schreibt teils sehr lange XML-Zeilen
	for sc.Scan() {
		now := time.Now()
		if !d.Feed(sc.Text(), now) || now.Before(skipUntil) {
			continue
		}
		// läuft schon eine Szene (z. B. dieser Bildschirm, auch während BootScreen noch die IP abfragt),
		// nicht dazwischenfunken: ein Szenenwechsel würde die abgeschaltete Bose-Uhr wieder einschalten
		if cur, _ := s.currentScene(); cur != "" || now.Sub(shown) < BootSeconds*time.Second {
			continue
		}
		shown = now
		log.Printf("tasten: Lauter + Leiser im Standby, zeige Einrichtungs-Bildschirm")
		go s.BootScreen(context.Background(), BootSeconds)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	return sc.Err()
}
