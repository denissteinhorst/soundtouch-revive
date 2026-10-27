// Package core ist der lokale Ersatz für die Bose-Cloud (nur 127.0.0.1):
// BMX-Registry und Orion für LOCAL_INTERNET_RADIO, Stream-Proxy, Preset-Abgleich,
// Cloud-Stubs und die interne API für die Weboberfläche.
package core

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"soundtouch-revive/internal/bmx"
	"soundtouch-revive/internal/bose"
	"soundtouch-revive/internal/config"
	"soundtouch-revive/internal/display"
	"soundtouch-revive/internal/proxy"
	"soundtouch-revive/internal/validate"
	"soundtouch-revive/internal/wifi"
)

// Server hält den Zustand von strev core.
type Server struct {
	Base       string // z. B. http://127.0.0.1:8181
	BaseDir    string // /mnt/nv/strev
	ConfigPath string
	Token      string
	Bose       *bose.Client
	Proxy      *proxy.Proxy
	WiFi       *wifi.Scanner
	Display    *display.Overlay // nil, wenn kein Framebuffer vorhanden ist
	Fonts      *display.Fonts
	// DisableClock: Bose-Uhr während Szenen abschalten (Standard aus: auch ohne Uhr zeichnet Bose alle 2–3 s neu)
	DisableClock bool

	mu  sync.RWMutex
	cfg config.Config

	syncMu sync.Mutex
	wifiMu sync.Mutex

	resMu      sync.Mutex
	wifiResult WifiResult

	sess session

	sceneMu   sync.Mutex
	sceneName string // Name der laufenden Szene ("" = keine)
	sceneEnd  time.Time

	metaMu    sync.Mutex
	metaGen   int       // zählt Stream-Starts; nur der neueste Stream setzt Metadaten
	metaTitle string    // letzter ICY-StreamTitle des laufenden Streams
	metaSince time.Time // Start des laufenden Streams
}

// WifiResult ist das Ergebnis des letzten WLAN-Tests.
type WifiResult struct {
	Running  bool      `json:"running"`
	Done     bool      `json:"done"`
	OK       bool      `json:"ok"`
	SSID     string    `json:"ssid"`
	Message  string    `json:"message"`
	Finished time.Time `json:"finished"`
}

// WifiTestMarker zeigt dem Wächter in strev-boot.sh, dass eth0 absichtlich kurz aus ist.
const WifiTestMarker = "/var/volatile/strev/wifitest"

// Load liest die Konfiguration (Defaults, falls nicht vorhanden).
func (s *Server) Load() error {
	c, err := config.Load(s.ConfigPath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(s.ConfigPath); errors.Is(err, os.ErrNotExist) {
		if err := config.Save(s.ConfigPath, c); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.cfg = c
	s.mu.Unlock()
	return nil
}

func (s *Server) config() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// WriteToken legt das Token für die Weboberfläche ab (tmpfs, pro Start neu).
func WriteToken(path, token string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return config.WriteAtomic(path, []byte(token), 0o644)
}

// Handler liefert alle Routen.
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /bmx/registry/v1/services", func(w http.ResponseWriter, r *http.Request) {
		bmx.WriteJSON(w, bmx.Registry(s.Base))
	})
	m.HandleFunc("GET /bmx/registry/v1/servicesAvailability", func(w http.ResponseWriter, r *http.Request) {
		bmx.WriteJSON(w, map[string]any{"services": []any{}})
	})
	m.HandleFunc(bmx.OrionPath+"/token", func(w http.ResponseWriter, r *http.Request) {
		bmx.WriteJSON(w, bmx.Token())
	})
	m.HandleFunc("GET "+bmx.OrionPath, func(w http.ResponseWriter, r *http.Request) {
		bmx.WriteJSON(w, bmx.Service(s.Base))
	})
	m.HandleFunc("GET "+bmx.OrionPath+"/station", s.station)
	m.HandleFunc("GET /stream/{slot}", s.stream)

	m.HandleFunc("GET /internal/presets", s.auth(s.getPresets))
	m.HandleFunc("PUT /internal/presets", s.auth(s.putPresets))
	m.HandleFunc("POST /internal/test", s.auth(s.test))
	m.HandleFunc("GET /internal/wifi/scan", s.auth(s.wifiScan))
	m.HandleFunc("POST /internal/wifi/connect", s.auth(s.wifiConnect))
	m.HandleFunc("GET /internal/wifi/status", s.auth(s.wifiStatus))
	m.HandleFunc("GET /internal/wifi/result", s.auth(s.wifiResultGet))
	m.HandleFunc("POST /internal/session/renew", s.auth(s.sessionRenew))
	s.DisplayRoutes(m)

	// Alles andere (marge, stats, updates, unbekannte Pfade): schnelle 404, damit BoseApp nicht wartet.
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		log.Printf("stub %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	})
	return m
}

// station beantwortet die Orion-Anfrage eines Presets. Nur konfigurierte URLs werden bedient.
func (s *Server) station(w http.ResponseWriter, r *http.Request) {
	st, err := bmx.DecodeStation(r.URL.Query().Get("data"))
	if err != nil {
		log.Printf("station: %v", err)
		http.NotFound(w, r)
		return
	}
	cfg := s.config()
	for i, p := range cfg.Presets {
		if p.URL == st.StreamURL {
			log.Printf("station: Taste %d (%s)", i+1, p.Name)
			bmx.WriteJSON(w, bmx.NewPlayback(p.Name, s.Base+"/stream/"+strconv.Itoa(i+1)))
			return
		}
	}
	log.Printf("station: URL nicht konfiguriert, abgelehnt")
	http.NotFound(w, r)
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("slot"))
	if err != nil || n < 1 || n > config.Slots {
		http.NotFound(w, r)
		return
	}
	p := s.config().Presets[n-1]
	log.Printf("stream: Taste %d (%s)", n, p.Name)
	s.metaMu.Lock()
	s.metaGen++
	gen := s.metaGen
	s.metaTitle = ""
	s.metaSince = time.Now()
	s.metaMu.Unlock()
	s.Proxy.Serve(w, r, p.URL, func(t string) {
		s.metaMu.Lock()
		if gen == s.metaGen && t != s.metaTitle {
			s.metaTitle = t
			log.Printf("stream: Titel %q", t)
		}
		s.metaMu.Unlock()
	})
}

func (s *Server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Strev-Token")), []byte(s.Token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

// Location baut die Preset-Location für eine Belegung.
func Location(p config.Preset) string {
	return bmx.Location(bmx.Station{Name: p.Name, StreamURL: p.URL})
}

// SlotResult ist das Ergebnis des Abgleichs für eine Taste.
type SlotResult struct {
	Slot    int    `json:"slot"`
	Changed bool   `json:"changed"`
	Error   string `json:"error,omitempty"`
}

// Sync gleicht die Presets am Gerät mit der Konfiguration ab.
func (s *Server) Sync(ctx context.Context) ([]SlotResult, error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	cfg := s.config()
	have, err := s.Bose.Presets(ctx)
	if err != nil {
		return nil, err
	}
	res := make([]SlotResult, 0, config.Slots)
	for i, p := range cfg.Presets {
		want := bose.Preset{ID: i + 1, ContentItem: bose.ContentItem{
			Source: "LOCAL_INTERNET_RADIO", Type: "stationurl", Location: Location(p),
			SourceAccount: "", IsPresetable: "true", ItemName: p.Name,
		}}
		cur, ok := have[i+1]
		r := SlotResult{Slot: i + 1}
		if !ok || cur.ContentItem.Source != want.ContentItem.Source || cur.ContentItem.Location != want.ContentItem.Location || cur.ContentItem.ItemName != want.ContentItem.ItemName {
			r.Changed = true
			if err := s.Bose.StorePreset(ctx, want); err != nil {
				r.Error = err.Error()
				log.Printf("sync Taste %d: %v", i+1, err)
			} else {
				log.Printf("sync Taste %d: gesetzt (%s)", i+1, p.Name)
			}
		}
		res = append(res, r)
	}
	return res, nil
}

// StartupSync wartet auf die Web-API und gleicht dann ab (mehrere Versuche).
func (s *Server) StartupSync(ctx context.Context) {
	deadline := time.Now().Add(180 * time.Second)
	for time.Now().Before(deadline) {
		if s.Bose.Ping(ctx) == nil {
			break
		}
		time.Sleep(3 * time.Second)
	}
	for i := 0; i < 5; i++ {
		res, err := s.Sync(ctx)
		if err == nil {
			ok := true
			for _, r := range res {
				if r.Error != "" {
					ok = false
				}
			}
			if ok {
				log.Printf("sync beim Start abgeschlossen")
				return
			}
		} else {
			log.Printf("sync beim Start: %v", err)
		}
		time.Sleep(10 * time.Second)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) getPresets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.config())
}

// PutResult ist die Antwort auf PUT /internal/presets.
type PutResult struct {
	OK     bool               `json:"ok"`
	Errors []config.SlotError `json:"-"`
	Fields []FieldError       `json:"errors,omitempty"`
	Sync   []SlotResult       `json:"sync,omitempty"`
}

// FieldError ist ein Validierungsfehler für die Oberfläche.
type FieldError struct {
	Slot    int    `json:"slot"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (s *Server) putPresets(w http.ResponseWriter, r *http.Request) {
	var c config.Config
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ungültige Anfrage"})
		return
	}
	c.Version = 1
	if errs := c.Validate(); len(errs) > 0 {
		var fe []FieldError
		for _, e := range errs {
			fe = append(fe, FieldError{e.Slot, e.Field, e.Err.Error()})
		}
		writeJSON(w, http.StatusUnprocessableEntity, PutResult{Fields: fe})
		return
	}
	if err := config.Save(s.ConfigPath, c); err != nil {
		log.Printf("config speichern: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Speichern fehlgeschlagen"})
		return
	}
	s.mu.Lock()
	s.cfg = c
	s.mu.Unlock()
	res, err := s.Sync(r.Context())
	if err != nil {
		log.Printf("sync nach Speichern: %v", err)
		writeJSON(w, http.StatusOK, PutResult{OK: false, Sync: nil})
		return
	}
	ok := true
	for _, x := range res {
		if x.Error != "" {
			ok = false
		}
	}
	writeJSON(w, http.StatusOK, PutResult{OK: ok, Sync: res})
}

func (s *Server) test(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ungültige Anfrage"})
		return
	}
	if err := validate.URL(req.URL); err != nil {
		writeJSON(w, http.StatusOK, proxy.Result{Message: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.Proxy.Test(r.Context(), req.URL))
}

func (s *Server) wifiScan(w http.ResponseWriter, r *http.Request) {
	list, err := s.WiFi.Scan(r.Context())
	if err != nil {
		log.Printf("wifi scan: %v", err)
		writeJSON(w, http.StatusOK, map[string]any{"error": "WLAN-Suche fehlgeschlagen"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"networks": list})
}

func (s *Server) wifiConnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SSID     string `json:"ssid"`
		Password string `json:"password"`
		Security string `json:"security"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ungültige Anfrage"})
		return
	}
	for _, err := range []error{validate.SSID(req.SSID), validate.Security(req.Security), validate.WifiPassword(req.Password, req.Security)} {
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "message": err.Error()})
			return
		}
	}
	if !s.wifiMu.TryLock() {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "message": "Es läuft bereits ein Verbindungstest. Bitte kurz warten."})
		return
	}
	s.setWifiResult(WifiResult{Running: true, SSID: req.SSID, Message: "Test läuft …"})
	go func() {
		defer s.wifiMu.Unlock()
		s.runWifiTest(req.SSID, req.Password, req.Security)
	}()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "started": true,
		"message": "Der Test läuft (ca. 1 Minute). Währenddessen ist die Oberfläche über LAN nicht erreichbar, die Seite lädt sich danach selbst neu."})
}

func (s *Server) setWifiResult(r WifiResult) {
	s.resMu.Lock()
	s.wifiResult = r
	s.resMu.Unlock()
}

// runWifiTest legt das Profil an. Bei gestecktem LAN-Kabel speichert die Firmware keine Profile
// (ADD_PROFILE_ETHERNET_PLUGGED_IN), daher wird eth0 für die Dauer des Tests per Software
// abgeschaltet und danach garantiert wieder eingeschaltet.
func (s *Server) runWifiTest(ssid, password, security string) {
	ctx, cancel := context.WithTimeout(context.Background(), 110*time.Second)
	defer cancel()
	time.Sleep(2 * time.Second) // Antwort an den Browser zuerst ausliefern
	ethDown := false
	if ifs, _, err := s.Bose.NetworkInfo(ctx); err == nil {
		for _, i := range ifs {
			if i.Name == "eth0" && i.State == "NETWORK_ETHERNET_CONNECTED" {
				ethDown = true
			}
		}
	}
	if ethDown {
		// NetManager schaltet eth0 nach ~2 s selbst wieder ein (Auto-Umschaltung), daher während
		// des ganzen Tests im Abstand von 300 ms erneut abschalten; danach garantiert wieder ein.
		_ = os.WriteFile(WifiTestMarker, []byte(time.Now().Format(time.RFC3339)), 0o644)
		stop := make(chan struct{})
		var once sync.Once
		up := func() {
			once.Do(func() {
				close(stop)
				time.Sleep(500 * time.Millisecond)
				if out, err := exec.Command(s.ipBin(), "link", "set", "eth0", "up").CombinedOutput(); err != nil {
					log.Printf("wifi: eth0 up: %v %s", err, out)
				}
				os.Remove(WifiTestMarker)
				log.Printf("wifi: eth0 wieder eingeschaltet")
			})
		}
		safety := time.AfterFunc(120*time.Second, up)
		defer func() { safety.Stop(); up() }()
		go func() {
			t := time.NewTicker(300 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					_ = exec.Command(s.ipBin(), "link", "set", "eth0", "down").Run()
				}
			}
		}()
		log.Printf("wifi: eth0 für den Test abgeschaltet")
		s.waitEthDisconnected(ctx)
	}
	log.Printf("wifi: teste Profil (SSID-Länge %d)", len(ssid))
	err := s.Bose.AddWirelessProfile(ctx, ssid, password, security)
	res := WifiResult{Done: true, SSID: ssid, Finished: time.Now()}
	if err != nil {
		log.Printf("wifi: fehlgeschlagen: %v", err)
		res.Message = bose.WifiReason(err)
	} else {
		log.Printf("wifi: Profil gespeichert")
		res.OK = true
		res.Message = "Verbindung erfolgreich getestet, das WLAN ist gespeichert. Ohne LAN-Kabel verbindet sich das Gerät damit."
	}
	s.setWifiResult(res)
}

// waitEthDisconnected wartet, bis die Firmware den LAN-Verlust bemerkt hat (höchstens 20 s).
func (s *Server) waitEthDisconnected(ctx context.Context) {
	for i := 0; i < 20; i++ {
		time.Sleep(time.Second)
		ifs, _, err := s.Bose.NetworkInfo(ctx)
		if err != nil {
			continue
		}
		for _, x := range ifs {
			if x.Name == "eth0" && x.State != "NETWORK_ETHERNET_CONNECTED" {
				time.Sleep(2 * time.Second)
				log.Printf("wifi: Firmware meldet LAN getrennt nach %d s", i+1)
				return
			}
		}
	}
	log.Printf("wifi: Firmware meldet nach 20 s noch LAN")
}

func (s *Server) ipBin() string {
	if s.WiFi != nil && s.WiFi.IP != "" {
		return s.WiFi.IP
	}
	return "/sbin/ip"
}

func (s *Server) wifiResultGet(w http.ResponseWriter, r *http.Request) {
	s.resMu.Lock()
	res := s.wifiResult
	s.resMu.Unlock()
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) wifiStatus(w http.ResponseWriter, r *http.Request) {
	ifs, cnt, err := s.Bose.NetworkInfo(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"error": "Status nicht verfügbar"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"interfaces": ifs, "profiles": cnt})
}
