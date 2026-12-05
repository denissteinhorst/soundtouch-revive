package core

import (
	"bufio"
	"context"
	"log"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Tastenkombination Lauter + Leiser im Standby → Einrichtungs-Bildschirm (Adresse und aktuelles
// Sitzungspasswort), ohne das Gerät neu zu starten. Ohne Display (SoundTouch 10) wird beides
// stattdessen vorgelesen (Announce).
//
// Die Tasten erreichen Linux nicht als Eingabegerät, sondern nur die Bose-Programme. Die melden
// jede Taste im Syslog; zwei gleichzeitig gedrückte Tasten erscheinen nacheinander.
//
// SoundTouch 20: BoseApp meldet „HandleMessage(EVT_VOLUME_UP) >> Standby“ und verwirft die Taste
// im Standby („UnHandled Msg“), die Lautstärke ändert sich also nicht.
//
// SoundTouch 10: Der Prozess Rhino verarbeitet die Tasten und setzt die Lautstärke über die lokale
// Web-API; im Syslog steht nur „WebServer: HandleMessage: prop=0 url=[volume] body=[<volume>39</volume>]“.
// Die Richtung ergibt sich aus dem Vergleich mit dem vorigen Wert, Lauter + Leiser heben sich auf.
// Ob das Gerät im Standby ist, steht nicht in der Zeile (prüft KeyLoop über die API).
//
// Während der Wiedergabe würde die Kombination die Lautstärke verstellen, deshalb nur im Standby.

// comboWindow: so dicht müssen Lauter und Leiser aufeinander folgen.
const comboWindow = 600 * time.Millisecond

// comboDetector erkennt Lauter und Leiser (beliebige Reihenfolge) innerhalb von comboWindow.
type comboDetector struct {
	last    string // "up" oder "down"
	lastAt  time.Time
	pending bool

	vol      int // letzte gesehene Lautstärke (SoundTouch 10)
	volKnown bool
}

// volumeLine liest die Lautstärke aus einer Web-API-Zeile des SoundTouch 10.
func volumeLine(line string) (int, bool) {
	const pre = "url=[volume] body=[<volume>"
	i := strings.Index(line, pre)
	if i < 0 || !strings.Contains(line, "WebServer") {
		return 0, false
	}
	rest := line[i+len(pre):]
	j := strings.Index(rest, "</volume>")
	if j <= 0 || j > 3 {
		return 0, false
	}
	v, err := strconv.Atoi(rest[:j])
	if err != nil || v < 0 || v > 100 {
		return 0, false
	}
	return v, true
}

// SetVolume teilt dem Detektor die aktuelle Lautstärke mit (Startwert für den Vergleich).
func (d *comboDetector) SetVolume(v int) { d.vol, d.volKnown = v, true }

// Feed wertet eine Syslog-Zeile aus. true = Kombination erkannt.
func (d *comboDetector) Feed(line string, now time.Time) bool {
	var k string
	switch {
	case strings.Contains(line, "HandleMessage(EVT_VOLUME_UP) >> Standby"):
		k = "up"
	case strings.Contains(line, "HandleMessage(EVT_VOLUME_DOWN) >> Standby"):
		k = "down"
	default:
		v, ok := volumeLine(line)
		if !ok {
			return false
		}
		prev, known := d.vol, d.volKnown
		d.SetVolume(v)
		switch {
		case !known || v == prev:
			return false
		case v > prev:
			k = "up"
		default:
			k = "down"
		}
	}
	if d.pending && k != d.last && now.Sub(d.lastAt) <= comboWindow {
		d.pending = false
		return true
	}
	d.last, d.lastAt, d.pending = k, now, true
	return false
}

// KeyLoop liest das Syslog mit und zeigt bei Lauter + Leiser im Standby den Einrichtungs-Bildschirm
// (ohne Display: Sprachansage).
func (s *Server) KeyLoop(ctx context.Context) {
	if s.Display == nil && s.Voice == nil {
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
	if v, err := s.Bose.Volume(ctx); err == nil {
		d.SetVolume(v.Actual)
	}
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
		if s.Display == nil {
			// SoundTouch 10: die Zeile verrät den Zustand nicht. Erlaubt sind Standby und „eingeschaltet
			// ohne Quelle“ (INVALID_SOURCE, z. B. direkt nach dem Verbinden mit dem WLAN), nie während der Wiedergabe.
			if idle, err := s.Bose.Idle(ctx); err != nil || !idle {
				log.Printf("tasten: Lauter + Leiser erkannt, aber es läuft eine Wiedergabe – keine Ansage")
				continue
			}
			shown = now
			log.Printf("tasten: Lauter + Leiser ohne Wiedergabe, lese Adresse und Passwort vor")
			go s.Announce(context.Background())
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
