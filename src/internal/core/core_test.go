package core

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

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
