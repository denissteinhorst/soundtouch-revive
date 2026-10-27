package core

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"soundtouch-revive/internal/bose"
	"soundtouch-revive/internal/display"
	"soundtouch-revive/internal/proxy"
)

// DisplayRoutes ergänzt die interne API um das Display (nur wenn ein Framebuffer vorhanden ist).
//
//	POST /internal/display/text      {"text":{…display.Text…},"seconds":60}
//	POST /internal/display/png?seconds=10   (Body: PNG)
//	GET  /internal/display/snapshot  → PNG des aktuellen Displayinhalts
//	POST /internal/display/clear     laufende Szene beenden, Bose-Inhalt wiederherstellen
func (s *Server) DisplayRoutes(m *http.ServeMux) {
	if s.Display == nil {
		return
	}
	m.HandleFunc("POST /internal/display/text", s.auth(s.displayText))
	m.HandleFunc("POST /internal/display/png", s.auth(s.displayPNG))
	m.HandleFunc("POST /internal/display/layout", s.auth(s.displayLayout))
	m.HandleFunc("POST /internal/display/effect", s.auth(s.displayEffect))
	m.HandleFunc("GET /internal/display/snapshot", s.auth(s.displaySnapshot))
	m.HandleFunc("POST /internal/display/clear", s.auth(func(w http.ResponseWriter, r *http.Request) {
		s.Display.Stop()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))
}

// ShowScene zeigt eine Szene sicher an: Im Standby wird die Bose-Uhr für die Dauer der Szene
// abgeschaltet (sonst zeichnet Bose alle 2–5 s neu); wird das Gerät eingeschaltet, endet die Szene
// sofort, damit wir nie gleichzeitig mit Bose ins Display schreiben.
func (s *Server) ShowScene(sc display.Scene) {
	ctx := context.Background()
	// Erst alle Abfragen, dann den Szenenwechsel ohne Lücke (sonst zeichnet Bose dazwischen seine Uhr)
	standby, err := s.Bose.Standby(ctx)
	if err != nil || !standby {
		log.Printf("display: Gerät nicht im Standby, Szene %q entfällt", sc.Name)
		return
	}
	clockWasOn := false
	if cc, err := s.Bose.ClockDisplay(ctx); s.DisableClock && err == nil && cc.Config.UserEnable == "true" {
		clockWasOn = true
		_ = os.WriteFile(ClockOffMarker, nil, 0o600) // falls core abstürzt: beim nächsten Start wieder einschalten
		if err := s.Bose.SetClockEnabled(ctx, false); err != nil {
			log.Printf("display: Bose-Uhr abschalten: %v", err)
			return
		}
		// Bose wechselt nach StandbyNoClock und zeichnet dann einen schwarzen „Off screen“ – erst danach schreiben
		if !s.Display.WaitBlank(10 * time.Second) {
			log.Printf("display: Bose hat das Display nicht geleert, schreibe trotzdem")
		}
		time.Sleep(time.Second)
	}
	stopWatch := make(chan struct{})
	sc.Restore = false
	s.Display.Stop() // vorige Szene beenden – direkt vor dem Start der neuen
	s.setScene(sc.Name, time.Now().Add(sc.Total))
	sc.OnDone = func() {
		s.setScene("", time.Time{})
		close(stopWatch)
		if clockWasOn {
			if err := s.Bose.SetClockEnabled(context.Background(), true); err != nil {
				log.Printf("display: Bose-Uhr einschalten: %v", err)
			} else {
				os.Remove(ClockOffMarker)
			}
		}
	}
	s.Display.Show(sc)
	go func() { // Gerät eingeschaltet → Szene beenden, Bose übernimmt
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-stopWatch:
				return
			case <-t.C:
				if st, err := s.Bose.Standby(ctx); err == nil && !st {
					log.Printf("display: Gerät eingeschaltet, Szene %q beendet", sc.Name)
					go s.Display.Stop()
					return
				}
			}
		}
	}()
}

// ClockOffMarker zeigt an, dass strev die Bose-Uhr abgeschaltet hat.
const ClockOffMarker = "/mnt/nv/strev/data/clock-off"

// RestoreClock schaltet die Bose-Uhr wieder ein, falls strev sie zuletzt abgeschaltet hatte.
func (s *Server) RestoreClock(ctx context.Context) {
	if _, err := os.Stat(ClockOffMarker); err != nil {
		return
	}
	if err := s.Bose.SetClockEnabled(ctx, true); err != nil {
		log.Printf("display: Bose-Uhr wiederherstellen: %v", err)
		return
	}
	os.Remove(ClockOffMarker)
	log.Printf("display: Bose-Uhr nach Absturz wieder eingeschaltet")
}

func clampSeconds(v float64) time.Duration {
	if v <= 0 {
		v = 10
	}
	if v > 3600 {
		v = 3600
	}
	return time.Duration(v * float64(time.Second))
}

func (s *Server) displayText(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text    display.Text `json:"text"`
		Seconds float64      `json:"seconds"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ungültige Anfrage"})
		return
	}
	img, err := s.Fonts.Render(req.Text, s.Display.FB.W, s.Display.FB.H)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	s.ShowScene(display.Scene{Name: "text", Frames: []display.Frame{{Img: img}}, Total: clampSeconds(req.Seconds)})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) displayLayout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Layout  display.Layout `json:"layout"`
		Seconds float64        `json:"seconds"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 32<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ungültige Anfrage: " + err.Error()})
		return
	}
	img, err := s.Fonts.RenderLayout(req.Layout, s.Display.FB.W, s.Display.FB.H)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	if c := req.Layout.Countdown; c != nil {
		s.ShowScene(display.Scene{Name: "layout", Frames: c.Frames(img, req.Layout.Invert), Total: time.Duration(c.Seconds) * time.Second})
	} else {
		s.ShowScene(display.Scene{Name: "layout", Frames: []display.Frame{{Img: img}}, Total: clampSeconds(req.Seconds)})
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) displayEffect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		Seconds int    `json:"seconds"`
		FPS     int    `json:"fps"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ungültige Anfrage"})
		return
	}
	switch req.Name {
	case "matrix":
		frames, err := s.Fonts.MatrixFrames(s.Display.FB.W, s.Display.FB.H, req.Seconds, req.FPS)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		var total time.Duration
		for _, f := range frames {
			total += f.Dur
		}
		s.ShowScene(display.Scene{Name: req.Name, Frames: frames, Total: total})
	default:
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "unbekannter Effekt (verfügbar: matrix)"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) displayPNG(w http.ResponseWriter, r *http.Request) {
	sec, _ := strconv.ParseFloat(r.URL.Query().Get("seconds"), 64)
	img, err := display.FromPNG(r.Body, s.Display.FB.W, s.Display.FB.H)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	s.ShowScene(display.Scene{Name: "png", Frames: []display.Frame{{Img: img}}, Total: clampSeconds(sec)})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) displaySnapshot(w http.ResponseWriter, r *http.Request) {
	img, err := s.Display.FB.Read()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	b, err := display.PNG(img)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(b)
}

// BootSeconds: so lange stehen Adresse und Sitzungspasswort nach dem Start im Display.
const BootSeconds = 30

// BootLayout ist der Boot-Bildschirm: Marke, „Konfiguration“, Linie, Adresse, Sitzungspasswort,
// unten ein Balken, der in seconds Sekunden auf null schrumpft. Nullen mit Schrägstrich.
func BootLayout(ip, pw string, seconds int) display.Layout {
	return display.Layout{
		Top: 2,
		Elements: []display.Element{
			{Kind: "text", Text: "SoundTouch-Revive", Size: 11, Gray: 115, Height: 5},
			{Kind: "text", Text: "Konfiguration", Size: 15, Height: 5},
			{Kind: "rule", Thickness: 4, Height: 8},
			{Kind: "text", Text: "https://" + ip, Size: 15, Height: 7, SlashZero: true},
			{Kind: "text", Text: pw, Size: 15, SlashZero: true},
		},
		Countdown: &display.Countdown{Seconds: seconds, Thickness: 4},
	}
}

// BootScreen zeigt nach dem Start Adresse und Sitzungspasswort an, sobald das Gerät eine IP hat.
func (s *Server) BootScreen(ctx context.Context, seconds int) {
	if s.Display == nil {
		return
	}
	for i := 0; i < 60 && s.Bose.Ping(ctx) != nil; i++ {
		time.Sleep(3 * time.Second)
	}
	s.RestoreClock(ctx)
	if seconds <= 0 {
		return
	}
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		ifs, _, err := s.Bose.NetworkInfo(ctx)
		if err == nil {
			for _, i := range ifs {
				if i.IPAddress != "" && (i.Name == "eth0" || i.Name == "wlan0") {
					pw := s.SessionPassword()
					if pw == "" {
						log.Printf("display: kein Sitzungspasswort")
						return
					}
					l := BootLayout(i.IPAddress, pw, seconds)
					img, err := s.Fonts.RenderLayout(l, s.Display.FB.W, s.Display.FB.H)
					if err != nil {
						log.Printf("display: %v", err)
						return
					}
					// Bose anhalten (sonst flackert die Uhr durch); kurz und nur im Standby, das ist erprobt
					s.ShowScene(display.Scene{Name: "boot", Frames: l.Countdown.Frames(img, false), Total: time.Duration(seconds) * time.Second, Hold: true})
					return
				}
			}
		}
		time.Sleep(3 * time.Second)
	}
	log.Printf("display: keine IP-Adresse nach 3 min, Boot-Anzeige entfällt")
}

func (s *Server) setScene(n string, end time.Time) {
	s.sceneMu.Lock()
	s.sceneName, s.sceneEnd = n, end
	s.sceneMu.Unlock()
}

func (s *Server) currentScene() (string, time.Time) {
	s.sceneMu.Lock()
	defer s.sceneMu.Unlock()
	return s.sceneName, s.sceneEnd
}

const radioScene = "radio"

// radioState ist der Zustand der Senderanzeige (geteilt zwischen Abfrage-Schleifen und Szene).
type radioState struct {
	mu       sync.Mutex
	station  string
	since    time.Time // Zeitpunkt, an dem der Sender (zuletzt) gewechselt hat
	vol      bose.Volume
	volKnown bool
	volUntil time.Time // bis dahin Lautstärke statt Interpret/Titel zeigen
}

// metaWait: so lange wartet die Senderanzeige mit Ladekreisel auf Interpret/Titel.
const metaWait = 20 * time.Second

// volumeShow: so lange bleibt die Lautstärke nach einer Änderung sichtbar.
const volumeShow = 2500 * time.Millisecond

// RadioLoop zeigt während der Wiedergabe eigener Sender (LOCAL_INTERNET_RADIO) die Senderanzeige
// statt der Bose-Anzeige: Sendername, Linie, Interpret und Titel (aus den ICY-Metadaten des
// Streams). Weil Bose während der Szene nicht zeichnet (BoseHold), zeigt sie auch Lautstärke und
// Stummschaltung selbst an. Andere Quellen (Bluetooth, AUX …) und der Standby gehören Bose.
func (s *Server) RadioLoop(ctx context.Context) {
	if s.Display == nil {
		return
	}
	t := time.NewTicker(time.Second)
	defer t.Stop()
	var st *radioState
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		np, err := s.Bose.NowPlaying(ctx)
		if err != nil {
			continue
		}
		playing := np.Source == "LOCAL_INTERNET_RADIO" && (np.PlayStatus == "PLAY_STATE" || np.PlayStatus == "BUFFERING_STATE")
		station := np.StationName
		if station == "" {
			station = np.Track
		}
		cur, _ := s.currentScene()
		switch {
		case playing && cur == "":
			st = s.startRadio(ctx, station)
		case playing && cur == radioScene && st != nil:
			st.mu.Lock()
			if station != st.station {
				st.station, st.since = station, time.Now()
			}
			st.mu.Unlock()
		case !playing && cur == radioScene:
			log.Printf("display: Wiedergabe beendet (%s %s), Senderanzeige aus", np.Source, np.PlayStatus)
			s.Display.Stop()
		}
	}
}

func (s *Server) startRadio(ctx context.Context, station string) *radioState {
	st := &radioState{station: station, since: time.Now()}
	view := s.Fonts.NewNowPlayingView(s.Display.FB.W, s.Display.FB.H)
	content := func() display.NowPlaying {
		st.mu.Lock()
		defer st.mu.Unlock()
		s.metaMu.Lock()
		meta, metaSince := s.metaTitle, s.metaSince
		s.metaMu.Unlock()
		// Metadaten gehören nur dann zum angezeigten Sender, wenn ihr Stream nach dem Senderwechsel
		// begonnen hat (Bose meldet den neuen Sender vor dem Stream-Abruf; die Abfrage ist bis 1 s alt).
		// Bis dahin Ladekreisel; sendet der Sender keine Metadaten, nach metaWait nur der Sendername.
		var artist, title string
		loading := time.Since(st.since) < metaWait
		if metaSince.After(st.since.Add(-1500 * time.Millisecond)) {
			artist, title = proxy.SplitTitle(meta)
			loading = meta == "" && time.Since(metaSince) < metaWait
		}
		return display.NowPlaying{
			Station: st.station, Artist: artist, Title: title,
			Volume: st.vol.Actual, Mute: st.vol.Mute,
			ShowVolume: st.vol.Mute || time.Now().Before(st.volUntil),
			Loading:    loading,
		}
	}
	now := time.Now()
	if err := view.Set(content(), now); err != nil {
		log.Printf("display: Senderanzeige: %v", err)
		return nil
	}
	pctx, cancel := context.WithCancel(ctx)
	go s.pollVolume(pctx, st)
	s.setScene(radioScene, now.Add(24*time.Hour))
	s.Display.Show(display.Scene{
		Name:   radioScene,
		Frames: view.Frames(now),
		Total:  24 * time.Hour,
		More: func() []display.Frame {
			now := time.Now()
			if err := view.Set(content(), now); err != nil {
				log.Printf("display: Senderanzeige: %v", err)
			}
			return view.Frames(now)
		},
		OnDone: func() {
			cancel()
			s.setScene("", time.Time{})
		},
	})
	return st
}

// pollVolume fragt die Lautstärke ab, solange die Senderanzeige läuft (Bose zeichnet sie dann nicht).
func (s *Server) pollVolume(ctx context.Context, st *radioState) {
	t := time.NewTicker(300 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		v, err := s.Bose.Volume(ctx)
		if err != nil {
			continue
		}
		st.mu.Lock()
		if st.volKnown && v != st.vol {
			st.volUntil = time.Now().Add(volumeShow)
		}
		st.vol, st.volKnown = v, true
		st.mu.Unlock()
	}
}
