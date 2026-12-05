package core

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"soundtouch-revive/internal/bmx"
	"soundtouch-revive/internal/bose"
)

// Sprachansage für Geräte ohne Display (SoundTouch 10): Lauter + Leiser im Standby liest Adresse
// und Sitzungspasswort vor. Die Ansage läuft wie ein eigener Sender (LOCAL_INTERNET_RADIO): core
// beantwortet die Orion-Anfrage für announceStation und liefert die MP3-Datei unter announcePath.

const (
	announcePath  = "/announce"
	announceScene = "ansage"
	announceName  = "Einrichtung"
	// minAnnounceVolume: leiser wird die Ansage nicht abgespielt (danach zurück auf den alten Wert)
	minAnnounceVolume = 25
)

type announcement struct {
	mu    sync.Mutex
	data  []byte
	serve int // so oft darf die Datei noch ausgeliefert werden (BoseApp fragt teils doppelt an)
}

func (s *Server) announceURL() string { return s.Base + announcePath }

// announcing meldet, ob gerade eine Ansage vorbereitet ist bzw. läuft.
func (s *Server) announcing() bool {
	s.ann.mu.Lock()
	defer s.ann.mu.Unlock()
	return s.ann.data != nil
}

// announceItem ist der ContentItem, den BoseApp für die Ansage abspielt.
func (s *Server) announceItem() bose.ContentItem {
	return bose.ContentItem{
		Source: "LOCAL_INTERNET_RADIO", Type: "stationurl", SourceAccount: "", IsPresetable: "false",
		Location: bmx.Location(bmx.Station{Name: announceName, StreamURL: s.announceURL()}),
		ItemName: announceName,
	}
}

// serveAnnouncement liefert die vorbereitete Ansage (nur während einer laufenden Ansage).
func (s *Server) serveAnnouncement(w http.ResponseWriter, r *http.Request) {
	a := &s.ann
	a.mu.Lock()
	b := a.data
	ok := a.serve > 0 && b != nil
	if ok {
		a.serve--
	}
	a.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	log.Printf("ansage: wird abgespielt (%d Byte)", len(b))
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}

// AnnounceIP liefert die Adresse für die Ansage: WLAN, sonst LAN; leer = nur über USB erreichbar.
func (s *Server) announceIP(ctx context.Context) string {
	ifs, _, err := s.Bose.NetworkInfo(ctx)
	if err != nil {
		return ""
	}
	for _, name := range []string{"wlan0", "eth0"} {
		for _, i := range ifs {
			if i.Name == name && i.IPAddress != "" {
				return i.IPAddress
			}
		}
	}
	return ""
}

// Announce liest Adresse und Sitzungspasswort vor und schaltet danach wieder in den Standby.
func (s *Server) Announce(ctx context.Context) {
	if s.Voice == nil {
		return
	}
	pw := s.SessionPassword()
	if pw == "" {
		log.Printf("ansage: kein Sitzungspasswort")
		return
	}
	data, dur, err := s.Voice.Build(s.announceIP(ctx), pw)
	if err != nil {
		log.Printf("ansage: %v", err)
		return
	}
	// Szene belegen: KeyLoop löst währenddessen nicht erneut aus (auch nicht durch die eigene Lautstärkeänderung)
	total := dur + 20*time.Second
	s.setScene(announceScene, time.Now().Add(total))
	defer s.setScene("", time.Time{})

	// danach zurück in den Standby, wenn vorher nichts lief (Standby oder ohne Quelle)
	wasStandby, _ := s.Bose.Idle(ctx)
	vol, verr := s.Bose.Volume(ctx)
	raised := verr == nil && vol.Actual < minAnnounceVolume
	if raised {
		if err := s.Bose.SetVolume(ctx, minAnnounceVolume); err != nil {
			log.Printf("ansage: Lautstärke: %v", err)
			raised = false
		}
	}
	s.ann.mu.Lock()
	s.ann.data, s.ann.serve = data, 2
	s.ann.mu.Unlock()
	defer func() {
		s.ann.mu.Lock()
		s.ann.data, s.ann.serve = nil, 0
		s.ann.mu.Unlock()
	}()

	log.Printf("ansage: startet (%v)", dur.Round(time.Second))
	interrupted := false
	if err := s.Bose.Select(ctx, s.announceItem()); err != nil {
		log.Printf("ansage: select: %v", err)
	} else {
		interrupted = s.waitAnnouncement(ctx, dur)
	}
	// zurück in den Standby, aber nur, wenn noch die Ansage läuft (nicht etwa Bluetooth, das jemand eingeschaltet hat)
	if wasStandby && !interrupted {
		if np, err := s.Bose.NowPlaying(ctx); err == nil && (np.Source == "LOCAL_INTERNET_RADIO" || np.Source == "INVALID_SOURCE") {
			if err := s.Bose.Key(ctx, "POWER"); err != nil {
				log.Printf("ansage: Standby: %v", err)
			}
		}
	}
	if raised {
		time.Sleep(2 * time.Second)
		if err := s.Bose.SetVolume(ctx, vol.Actual); err != nil {
			log.Printf("ansage: Lautstärke zurück: %v", err)
		}
	}
	log.Printf("ansage: beendet")
}

// waitAnnouncement wartet, bis die Ansage abgespielt ist: höchstens Dauer + 20 s ab Start der
// Wiedergabe. Am Ende des Streams springt BoseApp selbst auf INVALID_SOURCE (eingeschaltet ohne
// Quelle), das gilt als fertig. true = abgebrochen: jemand hat ausgeschaltet (STANDBY) oder eine
// andere Quelle gewählt (Bluetooth, AUX, Sender) – dann bleibt der Zustand, wie er ist.
func (s *Server) waitAnnouncement(ctx context.Context, dur time.Duration) bool {
	start := time.Now()
	var playing time.Time
	for time.Since(start) < dur+40*time.Second {
		time.Sleep(time.Second)
		np, err := s.Bose.NowPlaying(ctx)
		if err != nil {
			continue
		}
		ours := np.Source == "LOCAL_INTERNET_RADIO" && (np.StationName == "" || np.StationName == announceName)
		switch {
		case ours:
			if playing.IsZero() && np.PlayStatus == "PLAY_STATE" {
				playing = time.Now()
			}
			if !playing.IsZero() && time.Since(playing) > dur+2*time.Second {
				return false
			}
		case playing.IsZero():
			// Wiedergabe noch nicht gestartet
		case np.Source == "INVALID_SOURCE":
			log.Printf("ansage: zu Ende abgespielt (%v)", time.Since(playing).Round(time.Second))
			return false
		default:
			log.Printf("ansage: abgebrochen (%s)", np.Source)
			return true
		}
	}
	return false
}
