package core

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"soundtouch-revive/internal/announce"
	"soundtouch-revive/internal/bmx"
	"soundtouch-revive/internal/bose"
)

// fakeBose bildet die Teile der Web-API nach, die die Ansage benutzt.
type fakeBose struct {
	mu      sync.Mutex
	source  string    // STANDBY, INVALID_SOURCE oder LOCAL_INTERNET_RADIO
	endAt   time.Time // ab dann meldet die Wiedergabe „zu Ende“ (INVALID_SOURCE); leer = nie
	volume  int
	volSets []string
	keys    []string
	selects []string
}

func (f *fakeBose) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	switch r.URL.Path {
	case "/now_playing":
		if f.source == "LOCAL_INTERNET_RADIO" && !f.endAt.IsZero() && time.Now().After(f.endAt) {
			f.source = "INVALID_SOURCE"
		}
		if f.source == "STANDBY" || f.source == "INVALID_SOURCE" {
			io.WriteString(w, `<nowPlaying source="`+f.source+`"><ContentItem source="`+f.source+`" /></nowPlaying>`)
		} else {
			io.WriteString(w, `<nowPlaying source="LOCAL_INTERNET_RADIO"><stationName>Einrichtung</stationName><playStatus>PLAY_STATE</playStatus></nowPlaying>`)
		}
	case "/volume":
		if r.Method == http.MethodPost {
			f.volSets = append(f.volSets, string(body))
			var v int
			for _, c := range strings.TrimSuffix(strings.TrimPrefix(string(body), "<volume>"), "</volume>") {
				v = v*10 + int(c-'0')
			}
			f.volume = v
		}
		io.WriteString(w, "<volume><actualvolume>"+itoa(f.volume)+"</actualvolume><muteenabled>false</muteenabled></volume>")
	case "/select":
		f.selects = append(f.selects, string(body))
		f.source = "LOCAL_INTERNET_RADIO"
		io.WriteString(w, `<status>/select</status>`)
	case "/key":
		f.keys = append(f.keys, string(body))
		if strings.Contains(string(body), `state="release"`) && strings.Contains(string(body), "POWER") {
			f.source = "STANDBY"
		}
		io.WriteString(w, `<status>/key</status>`)
	case "/networkInfo":
		io.WriteString(w, `<networkInfo wifiProfileCount="1"><interfaces><interface type="WIFI_INTERFACE" name="wlan0" ipAddress="192.168.1.20" state="NETWORK_WIFI_CONNECTED" /><interface name="usb0" ipAddress="203.0.113.1" /></interfaces></networkInfo>`)
	default:
		http.NotFound(w, r)
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	s := ""
	for ; v > 0; v /= 10 {
		s = string(rune('0'+v%10)) + s
	}
	return s
}

// silentClips: je ein stiller MP3-Frame (MPEG-2 Layer III, 22050 Hz, mono, 32 kbit/s), die Ansage dauert so ~3 s.
func silentClips() map[string][]byte {
	f := make([]byte, 104)
	copy(f, []byte{0xFF, 0xF3, 0x40, 0xC0})
	m := map[string][]byte{}
	for _, n := range announce.Names {
		m[n] = f
	}
	return m
}

func TestAnnounce(t *testing.T) {
	fb := &fakeBose{source: "STANDBY", volume: 10}
	api := httptest.NewServer(fb)
	defer api.Close()
	v, err := announce.New(silentClips())
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(t)
	s.Bose = bose.New(api.URL)
	s.Voice = v
	s.sess.pw = "1234-5678"
	h := s.Handler()

	// vor der Ansage: keine Datei
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", announcePath, nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("Ansage ohne laufende Ansage ausgeliefert: %d", w.Code)
	}

	done := make(chan struct{})
	go func() { s.Announce(context.Background()); close(done) }()

	// während der Ansage: Orion-Anfrage und Datei (höchstens zweimal). Warten, bis die Ansage bereitsteht.
	for i := 0; i < 300; i++ {
		s.ann.mu.Lock()
		ready := s.ann.data != nil
		s.ann.mu.Unlock()
		if ready {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	loc := bmx.Location(bmx.Station{Name: announceName, StreamURL: s.announceURL()})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", bmx.OrionPath+loc, nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), s.announceURL()) {
		t.Fatalf("Orion für die Ansage: %d %s", w.Code, w.Body.String())
	}
	for i, want := range []int{200, 200, 404} {
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", announcePath, nil))
		if w.Code != want {
			t.Fatalf("Abruf %d: %d, erwartet %d", i+1, w.Code, want)
		}
		if want == 200 && (w.Header().Get("Content-Type") != "audio/mpeg" || w.Body.Len() == 0) {
			t.Fatalf("Abruf %d: falscher Inhalt", i+1)
		}
	}
	if cur, _ := s.currentScene(); cur != announceScene {
		t.Fatalf("Szene während der Ansage: %q", cur)
	}

	select {
	case <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("Ansage endet nicht")
	}
	fb.mu.Lock()
	defer fb.mu.Unlock()
	if len(fb.selects) != 1 || !strings.Contains(fb.selects[0], `source="LOCAL_INTERNET_RADIO"`) {
		t.Errorf("select: %v", fb.selects)
	}
	if strings.Join(fb.volSets, ",") != "<volume>25</volume>,<volume>10</volume>" {
		t.Errorf("Lautstärke nicht angehoben und zurückgesetzt: %v", fb.volSets)
	}
	if fb.source != "STANDBY" || len(fb.keys) != 2 {
		t.Errorf("nicht zurück im Standby: %s, Tasten %v", fb.source, fb.keys)
	}
	if cur, _ := s.currentScene(); cur != "" {
		t.Errorf("Szene nach der Ansage: %q", cur)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", announcePath, nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("Ansage nach dem Ende noch abrufbar")
	}
}

// Läuft vorher schon etwas (nicht Standby), bleibt es nach der Ansage an (kein POWER).
func TestAnnounceNotFromStandby(t *testing.T) {
	fb := &fakeBose{source: "LOCAL_INTERNET_RADIO", volume: 40}
	api := httptest.NewServer(fb)
	defer api.Close()
	v, _ := announce.New(silentClips())
	s := newServer(t)
	s.Bose, s.Voice, s.sess.pw = bose.New(api.URL), v, "1234-5678"
	s.Announce(context.Background())
	fb.mu.Lock()
	defer fb.mu.Unlock()
	if len(fb.keys) != 0 || len(fb.volSets) != 0 {
		t.Errorf("Tasten %v, Lautstärke %v", fb.keys, fb.volSets)
	}
}

// SoundTouch 10 nach dem WLAN-Wechsel: eingeschaltet ohne Quelle gilt wie Standby.
func TestAnnounceFromInvalidSource(t *testing.T) {
	fb := &fakeBose{source: "INVALID_SOURCE", volume: 40}
	api := httptest.NewServer(fb)
	defer api.Close()
	v, _ := announce.New(silentClips())
	s := newServer(t)
	s.Bose, s.Voice, s.sess.pw = bose.New(api.URL), v, "1234-5678"
	s.Announce(context.Background())
	fb.mu.Lock()
	defer fb.mu.Unlock()
	if len(fb.selects) != 1 || fb.source != "STANDBY" {
		t.Errorf("select %d, danach %s", len(fb.selects), fb.source)
	}
}

// Am Ende des Streams springt BoseApp auf INVALID_SOURCE: gilt als fertig, danach Standby.
func TestAnnounceEndsWithInvalidSource(t *testing.T) {
	fb := &fakeBose{source: "STANDBY", volume: 40}
	api := httptest.NewServer(fb)
	defer api.Close()
	v, _ := announce.New(silentClips())
	s := newServer(t)
	s.Bose, s.Voice, s.sess.pw = bose.New(api.URL), v, "1234-5678"
	fb.endAt = time.Now().Add(4 * time.Second)
	s.Announce(context.Background())
	fb.mu.Lock()
	defer fb.mu.Unlock()
	if fb.source != "STANDBY" || len(fb.keys) != 2 {
		t.Errorf("nicht zurück im Standby: %s, Tasten %v", fb.source, fb.keys)
	}
}

// Nach der Ansage setzt Ein/Aus die „Einrichtung“ fort: dann den zuletzt gespielten Sender liefern.
func TestAnnounceStationAfterwards(t *testing.T) {
	s := newServer(t)
	h := s.Handler()
	loc := bmx.Location(bmx.Station{Name: announceName, StreamURL: s.announceURL()})
	get := func() string {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", bmx.OrionPath+loc, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("Orion: %d", w.Code)
		}
		return w.Body.String()
	}
	if b := get(); !strings.Contains(b, "/stream/1") {
		t.Errorf("ohne vorherigen Sender nicht Taste 1: %s", b)
	}
	s.metaMu.Lock()
	s.lastSlot = 4
	s.metaMu.Unlock()
	if b := get(); !strings.Contains(b, "/stream/4") || strings.Contains(b, announcePath) {
		t.Errorf("nicht der zuletzt gespielte Sender: %s", b)
	}
	s.ann.mu.Lock()
	s.ann.data, s.ann.serve = []byte{1}, 1
	s.ann.mu.Unlock()
	if b := get(); !strings.Contains(b, announcePath) {
		t.Errorf("während der Ansage nicht die Ansage: %s", b)
	}
}
