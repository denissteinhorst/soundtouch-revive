// strev-demo – Entwicklerwerkzeug, läuft nur auf dem Rechner (nie auf dem Gerät): startet die echte
// Weboberfläche mit erfundenen Daten auf 127.0.0.1, z. B. für Screenshots (scripts/screenshots.sh).
// Es gelangen keine echten Werte (SSIDs, IPs, Sender) ins Bild.
//
//	strev-demo -listen 127.0.0.1:8099 -model st20|st10
//
// GET /demo-login meldet eine Sitzung ohne Passwort an und leitet auf die Einstellungen weiter.
// Das gibt es nur in diesem Programm, nicht in strev.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"soundtouch-revive/internal/auth"
	"soundtouch-revive/internal/config"
	"soundtouch-revive/internal/web"
)

const token = "demo-token"

// Beispielbelegung mit öffentlich bekannten Sendern (nur als Bild, nichts wird abgespielt).
var demoConfig = config.Config{Version: 1, Presets: [config.Slots]config.Preset{
	{Name: "Deutschlandfunk", URL: "https://st01.sslstream.dlf.de/dlf/01/128/mp3/stream.mp3"},
	{Name: "Deutschlandfunk Kultur", URL: "https://st02.sslstream.dlf.de/dlf/02/128/mp3/stream.mp3"},
	{Name: "Deutschlandfunk Nova", URL: "https://st03.sslstream.dlf.de/dlf/03/128/mp3/stream.mp3"},
	{Name: "SWR3", URL: "https://liveradio.swr.de/sw282p3/swr3/play.mp3"},
	{Name: "NDR 2", URL: "https://icecast.ndr.de/ndr/ndr2/niedersachsen/mp3/128/stream.mp3"},
	{Name: "Bayern 3", URL: "https://dispatcher.rndfnk.com/br/br3/live/mp3/mid"},
}}

func fakeCore(model string) http.Handler {
	cfg := demoConfig
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Strev-Token") != token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		enc := json.NewEncoder(w)
		switch r.URL.Path {
		case "/internal/presets":
			if r.Method == http.MethodPut {
				_ = json.NewDecoder(r.Body).Decode(&cfg)
				_ = enc.Encode(map[string]any{"ok": true})
				return
			}
			_ = enc.Encode(cfg)
		case "/internal/test":
			_ = enc.Encode(map[string]any{"ok": true, "message": "Stream ist abspielbar (MP3, 128 kbit/s)."})
		case "/internal/wifi/status":
			ifs := []map[string]string{{"type": "WIFI_INTERFACE", "name": "wlan0", "ip": "192.168.0.42", "ssid": "Heim-WLAN", "state": "NETWORK_WIFI_CONNECTED"}}
			if model == "st20" {
				ifs = []map[string]string{
					{"type": "ETHERNET_INTERFACE", "name": "eth0", "state": "NETWORK_ETHERNET_DISCONNECTED"},
					ifs[0],
				}
			}
			_ = enc.Encode(map[string]any{"interfaces": ifs, "profiles": 1, "usb": model == "st10"})
		case "/internal/wifi/profiles":
			_ = enc.Encode(map[string]any{"profiles": []map[string]any{{"ssid": "Heim-WLAN", "security": "wpa_or_wpa2"}}})
		case "/internal/wifi/scan":
			_ = enc.Encode(map[string]any{"networks": []map[string]any{
				{"ssid": "Heim-WLAN", "signal": -48, "security": "wpa_or_wpa2"},
				{"ssid": "Gast-WLAN", "signal": -55, "security": "wpa_or_wpa2"},
				{"ssid": "Nachbar-WLAN", "signal": -78, "security": "wpa_or_wpa2"},
			}})
		case "/internal/wifi/result":
			_ = enc.Encode(map[string]any{})
		default:
			http.NotFound(w, r)
		}
	})
}

func main() {
	listen := flag.String("listen", "127.0.0.1:8099", "Adresse (nur lokal)")
	model := flag.String("model", "st20", "st20 (LAN) oder st10 (USB)")
	flag.Parse()
	if h, _, err := net.SplitHostPort(*listen); err != nil || !net.ParseIP(h).IsLoopback() {
		log.Fatalf("nur 127.0.0.1 erlaubt: %s", *listen)
	}

	dir, err := os.MkdirTemp("", "strev-demo")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	pw, _ := auth.Generate() // zufällig, wird nie angezeigt; Anmeldung nur über /demo-login
	rec, err := auth.NewRecord(pw, auth.MinIter)
	if err != nil {
		log.Fatal(err)
	}
	b, _ := json.Marshal(rec)
	_ = os.WriteFile(filepath.Join(dir, "auth.json"), b, 0o600)
	_ = os.WriteFile(filepath.Join(dir, "core.token"), []byte(token), 0o600)

	coreLn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	go func() { log.Fatal(http.Serve(coreLn, fakeCore(*model))) }()

	s, err := web.New(filepath.Join(dir, "auth.json"), "http://"+coreLn.Addr().String(), filepath.Join(dir, "core.token"), "demo")
	if err != nil {
		log.Fatal(err)
	}
	s.USB = *model == "st10"
	mux := http.NewServeMux()
	mux.Handle("/", s.Handler())
	// Anmeldung ohne Passwort: Sitzung anlegen und den Tab markieren wie login.js (Sitzung gilt pro Tab).
	// ?to=netzwerk springt zum Abschnitt Netzwerk.
	mux.HandleFunc("GET /demo-login", func(w http.ResponseWriter, r *http.Request) {
		ss := s.Sessions.Create()
		http.SetCookie(w, &http.Cookie{Name: "__Host-strev_sid", Value: ss.ID, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
		target := "/presets"
		if r.URL.Query().Get("to") == "netzwerk" {
			target = "/wlan#netzwerk"
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><script>sessionStorage.setItem("strev-tab","1");location.replace("` + target + `")</script>`))
	})
	log.Printf("strev-demo (%s) auf http://%s/  – Anmeldung: http://%s/demo-login", *model, *listen, *listen)
	srv := &http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
