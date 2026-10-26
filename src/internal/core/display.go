package core

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"soundtouch-revive/internal/display"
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
	m.HandleFunc("GET /internal/display/snapshot", s.auth(s.displaySnapshot))
	m.HandleFunc("POST /internal/display/clear", s.auth(func(w http.ResponseWriter, r *http.Request) {
		s.Display.Stop()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))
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
	s.Display.Show(display.Scene{Name: "text", Frames: []display.Frame{{Img: img}}, Total: clampSeconds(req.Seconds)})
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
		s.Display.Show(display.Scene{Name: "layout", Frames: c.Frames(img, req.Layout.Invert), Total: time.Duration(c.Seconds) * time.Second})
	} else {
		s.Display.Show(display.Scene{Name: "layout", Frames: []display.Frame{{Img: img}}, Total: clampSeconds(req.Seconds)})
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
	s.Display.Show(display.Scene{Name: "png", Frames: []display.Frame{{Img: img}}, Total: clampSeconds(sec)})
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

// BootIP zeigt nach dem Start die IP-Adresse an, sobald das Gerät eine hat.
func (s *Server) BootIP(ctx context.Context, dur time.Duration) {
	if s.Display == nil || dur <= 0 {
		return
	}
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		ifs, _, err := s.Bose.NetworkInfo(ctx)
		if err == nil {
			for _, i := range ifs {
				if i.IPAddress != "" && (i.Name == "eth0" || i.Name == "wlan0") {
					time.Sleep(3 * time.Second) // Bose-Startanzeige abschließen lassen
					img, err := s.Fonts.Render(display.Text{Lines: []display.Line{
						{Text: "IP-Adresse", Size: 15},
						{Text: i.IPAddress, Size: 15},
					}}, s.Display.FB.W, s.Display.FB.H)
					if err != nil {
						log.Printf("display: %v", err)
						return
					}
					s.Display.Show(display.Scene{Name: "boot-ip", Frames: []display.Frame{{Img: img}}, Total: dur})
					return
				}
			}
		}
		time.Sleep(3 * time.Second)
	}
	log.Printf("display: keine IP-Adresse nach 3 min, Boot-Anzeige entfällt")
}
