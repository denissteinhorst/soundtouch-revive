package core

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"soundtouch-revive/internal/bmx"
	"soundtouch-revive/internal/bose"
	"soundtouch-revive/internal/config"
)

func newServer(t *testing.T) *Server {
	s := &Server{Base: "http://127.0.0.1:8181", ConfigPath: filepath.Join(t.TempDir(), "config.json"), Token: "geheim", Bose: bose.New("http://127.0.0.1:1")}
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStationOnlyConfigured(t *testing.T) {
	s := newServer(t)
	h := s.Handler()
	p := config.Defaults().Presets[3]
	loc := Location(p) // "/station?data=…"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", bmx.OrionPath+loc, nil))
	if w.Code != 200 {
		t.Fatalf("konfigurierte Station: %d", w.Code)
	}
	var pb bmx.Playback
	json.Unmarshal(w.Body.Bytes(), &pb)
	if pb.Audio.StreamURL != "http://127.0.0.1:8181/stream/4" || pb.Name != p.Name {
		t.Errorf("Playback falsch: %+v", pb)
	}
	other := bmx.Location(bmx.Station{Name: "x", StreamURL: "http://evil.example/stream"})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", bmx.OrionPath+other, nil))
	if w.Code != 404 {
		t.Errorf("nicht konfigurierte URL bedient: %d", w.Code)
	}
}

func TestInternalNeedsToken(t *testing.T) {
	s := newServer(t)
	h := s.Handler()
	for _, tok := range []string{"", "falsch", "geheim "} {
		r := httptest.NewRequest("GET", "/internal/presets", nil)
		if tok != "" {
			r.Header.Set("X-Strev-Token", tok)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Errorf("Token %q: %d", tok, w.Code)
		}
	}
}

func TestPutRejectsInvalid(t *testing.T) {
	s := newServer(t)
	h := s.Handler()
	c := config.Defaults()
	c.Presets[1].URL = "javascript:alert(1)"
	b, _ := json.Marshal(c)
	r := httptest.NewRequest("PUT", "/internal/presets", bytes.NewReader(b))
	r.Header.Set("X-Strev-Token", "geheim")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("ungültige URL: %d", w.Code)
	}
	got, _ := config.Load(s.ConfigPath)
	if got.Presets[1].URL != config.Defaults().Presets[1].URL {
		t.Error("ungültige Konfiguration gespeichert")
	}
	// unbekannte Felder
	r = httptest.NewRequest("PUT", "/internal/presets", strings.NewReader(`{"version":1,"presets":[],"x":1}`))
	r.Header.Set("X-Strev-Token", "geheim")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Errorf("unbekanntes Feld: %d", w.Code)
	}
}

func TestStubs(t *testing.T) {
	h := newServer(t).Handler()
	for _, p := range []string{"/marge/streaming/support/power_on", "/stats", "/updates/soundtouch", "/irgendwas"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", p, nil))
		if w.Code != 404 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/stream/7", nil))
	if w.Code != 404 {
		t.Errorf("/stream/7: %d", w.Code)
	}
}

func TestPresetXMLEscaping(t *testing.T) {
	p := bose.Preset{ID: 1, ContentItem: bose.ContentItem{Source: "LOCAL_INTERNET_RADIO", Type: "stationurl",
		Location: `/station?data=a&b="c"<d>`, ItemName: `Rock & "Pop" <x> ]]>`}}
	b, err := xml.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte(`<x>`)) || bytes.Contains(b, []byte(`"c"`)) || bytes.Contains(b, []byte("& ")) {
		t.Errorf("nicht escaped: %s", b)
	}
	var back bose.Preset
	if err := xml.Unmarshal(b, &back); err != nil || back.ContentItem.ItemName != p.ContentItem.ItemName || back.ContentItem.Location != p.ContentItem.Location {
		t.Errorf("Rundlauf falsch: %v %+v", err, back)
	}
}

func TestLocationRoundTrip(t *testing.T) {
	for _, p := range config.Defaults().Presets {
		loc := Location(p)
		data := strings.TrimPrefix(loc, "/station?data=")
		u := httptest.NewRequest("GET", "/x?data="+data, nil).URL.Query().Get("data")
		st, err := bmx.DecodeStation(u)
		if err != nil || st.StreamURL != p.URL || st.Name != p.Name {
			t.Errorf("%s: %v %+v", p.Name, err, st)
		}
	}
}

func TestWifiForget(t *testing.T) {
	s := newServer(t)
	dir := t.TempDir()
	s.BaseDir = dir
	s.ProfilesPath = filepath.Join(dir, "NetworkProfiles.xml")
	orig := "<WiFiProfiles>\n    <profile SSID=\"A\" priority=\"0\" security=\"wpa_or_wpa2\" passphrase=\"enc\" />\n    <profile SSID=\"B\" priority=\"1\" security=\"none\" passphrase=\"\" />\n    <profile SSID=\"C\" priority=\"0\" security=\"none\" passphrase=\"\" />\n</WiFiProfiles>\n"
	os.WriteFile(s.ProfilesPath, []byte(orig), 0o644)
	rebooted := make(chan struct{}, 1)
	s.Reboot = func() { rebooted <- struct{}{} }
	h := s.Handler()
	call := func(method, path, body string) map[string]any {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-Strev-Token", "geheim")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var res map[string]any
		json.Unmarshal(w.Body.Bytes(), &res)
		return res
	}
	if res := call("POST", "/internal/wifi/apply", ""); res["ok"] != false {
		t.Fatalf("apply ohne Vormerkung: %v", res)
	}
	if res := call("POST", "/internal/wifi/forget", `{"ssid":"Fehlt"}`); res["ok"] != false {
		t.Fatalf("unbekannte SSID: %v", res)
	}
	// alle vormerken, B wieder aufheben → nur Vormerkung, Datei unverändert, kein Neustart
	call("POST", "/internal/wifi/forget", `{"all":true}`)
	if res := call("POST", "/internal/wifi/forget", `{"ssid":"B","undo":true}`); res["ok"] != true || res["pending"] != 2.0 {
		t.Fatalf("vormerken: %v", res)
	}
	if b, _ := os.ReadFile(s.ProfilesPath); string(b) != orig {
		t.Fatal("Datei vor dem Übernehmen geändert")
	}
	pr := call("GET", "/internal/wifi/profiles", "")
	if ps := pr["profiles"].([]any); ps[0].(map[string]any)["ssid"] != "B" || ps[0].(map[string]any)["pending"] != false || ps[1].(map[string]any)["pending"] != true {
		t.Errorf("profiles: %v", pr)
	}
	if res := call("POST", "/internal/wifi/apply", ""); res["ok"] != true || res["removed"] != 2.0 {
		t.Fatalf("apply: %v", res)
	}
	select {
	case <-rebooted:
	case <-time.After(5 * time.Second):
		t.Fatal("kein Neustart")
	}
	b, _ := os.ReadFile(s.ProfilesPath)
	if strings.Contains(string(b), `SSID="A"`) || strings.Contains(string(b), `SSID="C"`) || !strings.Contains(string(b), `SSID="B"`) {
		t.Errorf("Datei: %s", b)
	}
	baks, _ := filepath.Glob(filepath.Join(dir, "backup", "NetworkProfiles-*.xml"))
	if len(baks) != 1 {
		t.Fatalf("Sicherung: %v", baks)
	}
	if bb, _ := os.ReadFile(baks[0]); string(bb) != orig {
		t.Error("Sicherung weicht ab")
	}
}
