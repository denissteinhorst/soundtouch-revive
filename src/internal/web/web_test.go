package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"soundtouch-revive/internal/auth"
	"soundtouch-revive/internal/config"
)

const testPW = "1234-5678"

type fakeCore struct {
	srv              *httptest.Server
	puts             atomic.Int32
	forgets, applies atomic.Int32
	cfg              config.Config
}

func newFakeCore(t *testing.T, token string) *fakeCore {
	fc := &fakeCore{cfg: config.Defaults()}
	fc.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Strev-Token") != token {
			http.Error(w, "forbidden", 403)
			return
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/internal/presets":
			_ = json.NewEncoder(w).Encode(fc.cfg)
		case r.Method == "PUT" && r.URL.Path == "/internal/presets":
			fc.puts.Add(1)
			_ = json.NewDecoder(r.Body).Decode(&fc.cfg)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case r.Method == "POST" && r.URL.Path == "/internal/wifi/connect":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "started": true, "message": "Der Test läuft"})
		case r.Method == "GET" && r.URL.Path == "/internal/wifi/result":
			_ = json.NewEncoder(w).Encode(map[string]any{"running": true, "ssid": "Netz"})
		case r.Method == "POST" && r.URL.Path == "/internal/wifi/forget":
			fc.forgets.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "pending": 1})
		case r.Method == "POST" && r.URL.Path == "/internal/wifi/apply":
			fc.applies.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "reboot": true, "message": "Neustart folgt."})
		case r.Method == "GET" && r.URL.Path == "/internal/wifi/profiles":
			_ = json.NewEncoder(w).Encode(map[string]any{"profiles": []map[string]any{{"ssid": "Heimnetz <1>", "security": "wpa_or_wpa2"}, {"ssid": "Alt", "security": "none", "pending": true}}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fc.srv.Close)
	return fc
}

func setup(t *testing.T) (*Server, *fakeCore) {
	dir := t.TempDir()
	rec, err := auth.NewRecord(testPW, auth.MinIter)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(rec)
	authPath := filepath.Join(dir, "auth.json")
	os.WriteFile(authPath, b, 0o600)
	tokPath := filepath.Join(dir, "core.token")
	os.WriteFile(tokPath, []byte("tok123"), 0o600)
	fc := newFakeCore(t, "tok123")
	s, err := New(authPath, fc.srv.URL, tokPath, "test")
	if err != nil {
		t.Fatal(err)
	}
	return s, fc
}

func do(h http.Handler, method, path string, form url.Values, cookies []*http.Cookie, hdr map[string]string) *httptest.ResponseRecorder {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	r := httptest.NewRequest(method, "https://st.local"+path, body)
	r.RemoteAddr = "192.168.2.50:5555"
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func cookie(w *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func login(t *testing.T, h http.Handler, pw string) (*httptest.ResponseRecorder, *http.Cookie) {
	g := do(h, "GET", "/login", nil, nil, nil)
	pre := cookie(g, cookiePre)
	if pre == nil {
		t.Fatal("kein Pre-Session-Cookie")
	}
	f := url.Values{"csrf": {pre.Value}}
	digits := strings.ReplaceAll(pw, "-", "")
	if len(digits) == 8 && strings.Trim(digits, "0123456789") == "" {
		for i := 0; i < 8; i++ {
			f.Set("d"+string(rune('1'+i)), digits[i:i+1])
		}
	} else {
		f.Set("password", pw)
	}
	w := do(h, "POST", "/login", f, []*http.Cookie{pre}, nil)
	return w, cookie(w, cookieSID)
}

// loginMsgAfter folgt dem Redirect nach einem fehlgeschlagenen Login und liefert die angezeigte Meldung.
func loginMsgAfter(h http.Handler, w *httptest.ResponseRecorder) string {
	if w.Header().Get("Location") != "/login" {
		return ""
	}
	var cs []*http.Cookie
	if c := cookie(w, cookieMsg); c != nil {
		cs = append(cs, c)
	}
	g := do(h, "GET", "/login", nil, cs, nil)
	body := g.Body.String()
	i := strings.Index(body, `<p class="form-message" role="alert">`)
	if i < 0 {
		return ""
	}
	rest := body[i+len(`<p class="form-message" role="alert">`):]
	return rest[:strings.Index(rest, "</p>")]
}

func csrfOf(t *testing.T, h http.Handler, sid *http.Cookie) string {
	w := do(h, "GET", "/presets", nil, []*http.Cookie{sid}, nil)
	body := w.Body.String()
	i := strings.Index(body, `name="csrf" value="`)
	if i < 0 {
		t.Fatalf("kein CSRF-Token auf der Seite (%d)", w.Code)
	}
	rest := body[i+len(`name="csrf" value="`):]
	return rest[:strings.Index(rest, `"`)]
}

func TestHeadersAndLoginCookie(t *testing.T) {
	s, _ := setup(t)
	h := s.Handler()
	w := do(h, "GET", "/login", nil, nil, nil)
	if w.Code != 200 {
		t.Fatalf("login-Seite %d", w.Code)
	}
	for _, k := range []string{"Content-Security-Policy", "X-Frame-Options", "X-Content-Type-Options", "Referrer-Policy"} {
		if w.Header().Get(k) == "" {
			t.Errorf("Header %s fehlt", k)
		}
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Error("CSP ohne frame-ancestors")
	}
	c := cookie(w, cookiePre)
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
		t.Errorf("Pre-Cookie-Attribute falsch: %+v", c)
	}
	// nur externes Skript vom eigenen Server, kein Inline-JavaScript (CSP script-src 'self')
	body := w.Body.String()
	if strings.Count(body, "<script") != 1 || !strings.Contains(body, `<script src="/static/login.js"></script>`) || strings.Contains(body, "onload=") || strings.Contains(body, "javascript:") {
		t.Error("unerwartetes Skript auf der Login-Seite")
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'self'") {
		t.Error("CSP ohne script-src 'self'")
	}
}

func TestLoginFlowLockoutLogout(t *testing.T) {
	s, _ := setup(t)
	h := s.Handler()
	// ohne CSRF: zurück zur Login-Seite (Post/Redirect/Get), keine Sitzung
	if w := do(h, "POST", "/login", url.Values{"password": {testPW}}, nil, nil); w.Code != 303 || cookie(w, cookieSID) != nil || loginMsgAfter(h, w) != "Formular abgelaufen. Bitte erneut versuchen." {
		t.Errorf("Login ohne CSRF: %d", w.Code)
	}
	// richtiges Passwort
	w, sid := login(t, h, testPW)
	if w.Code != 303 || sid == nil {
		t.Fatalf("Login fehlgeschlagen: %d", w.Code)
	}
	if !sid.HttpOnly || !sid.Secure || sid.SameSite != http.SameSiteStrictMode || sid.Path != "/" {
		t.Errorf("Session-Cookie-Attribute falsch: %+v", sid)
	}
	if g := do(h, "GET", "/presets", nil, []*http.Cookie{sid}, nil); g.Code != 200 {
		t.Fatalf("Presets nach Login: %d", g.Code)
	}
	// Logout
	tok := csrfOf(t, h, sid)
	if l := do(h, "POST", "/logout", url.Values{"csrf": {tok}}, []*http.Cookie{sid}, nil); l.Code != 303 {
		t.Fatalf("Logout: %d", l.Code)
	}
	if g := do(h, "GET", "/presets", nil, []*http.Cookie{sid}, nil); g.Code != 303 {
		t.Errorf("Sitzung nach Logout noch gültig: %d", g.Code)
	}
	// falsches Passwort → Redirect mit Meldung (F5 schickt nichts erneut), nach 5 Versuchen gesperrt
	for i := 0; i < 5; i++ {
		if w, sid := login(t, h, "1111-1111"); w.Code != 303 || sid != nil || loginMsgAfter(h, w) != "Passwort falsch." {
			t.Fatalf("Fehlversuch %d: %d", i+1, w.Code)
		}
	}
	if w, sid := login(t, h, testPW); w.Code != 303 || sid != nil || !strings.HasPrefix(loginMsgAfter(h, w), "Zu viele Fehlversuche.") {
		t.Fatalf("nach 5 Fehlversuchen nicht gesperrt: %d", w.Code)
	}
}

func TestCSRFAndOriginAndMaliciousInput(t *testing.T) {
	s, fc := setup(t)
	h := s.Handler()
	_, sid := login(t, h, testPW)
	tok := csrfOf(t, h, sid)
	good := url.Values{"csrf": {tok}}
	for i, p := range config.Defaults().Presets {
		n := string(rune('1' + i))
		good.Set("name"+n, p.Name)
		good.Set("url"+n, p.URL)
	}
	// ohne / mit falschem CSRF
	bad := url.Values{}
	for k, v := range good {
		bad[k] = v
	}
	bad.Del("csrf")
	if w := do(h, "POST", "/presets", bad, []*http.Cookie{sid}, nil); w.Code != 403 {
		t.Errorf("ohne CSRF: %d", w.Code)
	}
	bad.Set("csrf", "falsch")
	if w := do(h, "POST", "/presets", bad, []*http.Cookie{sid}, nil); w.Code != 403 {
		t.Errorf("falsches CSRF: %d", w.Code)
	}
	if w := do(h, "POST", "/presets", good, []*http.Cookie{sid}, map[string]string{"Origin": "https://evil.example"}); w.Code != 403 {
		t.Errorf("fremder Origin: %d", w.Code)
	}
	if w := do(h, "POST", "/presets", good, []*http.Cookie{sid}, map[string]string{"Origin": "null"}); w.Code != 403 {
		t.Errorf("Origin null: %d", w.Code)
	}
	if fc.puts.Load() != 0 {
		t.Fatal("core trotz Ablehnung aufgerufen")
	}
	// gleicher Ursprung (wie Safari/Chrome ihn senden) wird akzeptiert
	if w := do(h, "POST", "/presets", good, []*http.Cookie{sid}, map[string]string{"Origin": "https://st.local"}); w.Code != 303 {
		t.Errorf("eigener Origin abgelehnt: %d", w.Code)
	}
	fc.puts.Store(0)
	// bösartige Eingaben → 422, nichts gespeichert, Ausgabe escaped
	payloads := []string{"; rm -rf /", "$(id)", "`id`", "<script>alert(1)</script>", `"><svg onload=alert(1)>`,
		"\r\nSet-Cookie: x=y", "javascript:alert(1)", "file:///etc/passwd", "data:text/html,x", strings.Repeat("A", 600)}
	for _, p := range payloads {
		for _, field := range []string{"name3", "url3"} {
			if field == "name3" && (strings.HasPrefix(p, "javascript:") || strings.HasPrefix(p, "file:") || strings.HasPrefix(p, "data:")) {
				continue // als Name nur Text aus erlaubten Zeichen (wird escaped, nie als URL benutzt); als URL abgelehnt
			}
			f := url.Values{}
			for k, v := range good {
				f[k] = append([]string(nil), v...)
			}
			f.Set(field, p)
			w := do(h, "POST", "/presets", f, []*http.Cookie{sid}, map[string]string{"Origin": "https://st.local"})
			if w.Code != 303 {
				t.Errorf("%s=%q: Code %d", field, p, w.Code)
			}
			// die Folgeseite zeigt Fehler und Eingabe, escaped
			g := do(h, "GET", "/presets", nil, []*http.Cookie{sid}, nil)
			if !strings.Contains(g.Body.String(), invalidMsg) || !strings.Contains(g.Body.String(), `aria-invalid="true"`) {
				t.Errorf("%s=%q: Fehler nicht angezeigt", field, p)
			}
			if strings.Contains(g.Body.String(), "<script>alert") || strings.Contains(g.Body.String(), "<svg onload") {
				t.Errorf("%s=%q: nicht escaped", field, p)
			}
		}
	}
	if fc.puts.Load() != 0 {
		t.Fatalf("ungültige Eingaben an core weitergegeben (%d)", fc.puts.Load())
	}
	// gültig → gespeichert, Post/Redirect/Get
	if w := do(h, "POST", "/presets", good, []*http.Cookie{sid}, nil); w.Code != 303 || fc.puts.Load() != 1 {
		t.Errorf("gültiges Speichern: %d, puts=%d", w.Code, fc.puts.Load())
	}
}

func TestOutputEscaping(t *testing.T) {
	s, fc := setup(t)
	fc.cfg.Presets[0].Name = `<b onmouseover="x">`
	h := s.Handler()
	_, sid := login(t, h, testPW)
	w := do(h, "GET", "/presets", nil, []*http.Cookie{sid}, nil)
	if strings.Contains(w.Body.String(), `<b onmouseover`) || !strings.Contains(w.Body.String(), "&lt;b onmouseover=") {
		t.Error("Wert aus core nicht HTML-escaped")
	}
}

func TestLoginPasswordParsing(t *testing.T) {
	mk := func(v url.Values) *http.Request {
		r := httptest.NewRequest("POST", "/login", strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.ParseForm()
		return r
	}
	d := url.Values{}
	for i, c := range "12345678" {
		d.Set("d"+string(rune('1'+i)), string(c))
	}
	if got := loginPassword(mk(d)); got != "1234-5678" {
		t.Errorf("Ziffernfelder: %q", got)
	}
	d.Set("d3", "x")
	if got := loginPassword(mk(d)); got != "" {
		t.Errorf("ungültige Ziffer akzeptiert: %q", got)
	}
	d.Set("d3", "33")
	if got := loginPassword(mk(d)); got != "" {
		t.Errorf("zwei Zeichen in einem Feld akzeptiert: %q", got)
	}
	for in, want := range map[string]string{"1234-5678": "1234-5678", "12345678": "1234-5678", " 1234-5678 ": "1234-5678", "1234-567": "", "abcd-efgh": "", "1234-5678; rm": ""} {
		if got := loginPassword(mk(url.Values{"password": {in}})); got != want {
			t.Errorf("password=%q: %q, erwartet %q", in, got, want)
		}
	}
}

func TestPostRedirectGet(t *testing.T) {
	s, fc := setup(t)
	h := s.Handler()
	_, sid := login(t, h, testPW)
	tok := csrfOf(t, h, sid)
	f := url.Values{"csrf": {tok}}
	for i, p := range config.Defaults().Presets {
		n := string(rune('1' + i))
		f.Set("name"+n, p.Name)
		f.Set("url"+n, p.URL)
	}
	f.Set("url2", "ftp://x")
	w := do(h, "POST", "/presets", f, []*http.Cookie{sid}, nil)
	if w.Code != 303 || w.Header().Get("Location") != "/presets#sender" {
		t.Fatalf("ungültiges Speichern: %d %q", w.Code, w.Header().Get("Location"))
	}
	g := do(h, "GET", "/presets", nil, []*http.Cookie{sid}, nil)
	if !strings.Contains(g.Body.String(), `value="ftp://x"`) || !strings.Contains(g.Body.String(), "Nicht gespeichert") {
		t.Error("Eingabe/Fehler nach Redirect nicht angezeigt")
	}
	// Neuladen zeigt wieder den gespeicherten Stand, ohne erneut etwas abzuschicken
	g = do(h, "GET", "/presets", nil, []*http.Cookie{sid}, nil)
	if strings.Contains(g.Body.String(), `value="ftp://x"`) || strings.Contains(g.Body.String(), invalidMsg) || fc.puts.Load() != 0 {
		t.Error("Zustand nach Neuladen nicht zurückgesetzt")
	}
	// gültig → Meldung genau einmal
	f.Set("url2", config.Defaults().Presets[1].URL)
	if w := do(h, "POST", "/presets", f, []*http.Cookie{sid}, nil); w.Code != 303 || fc.puts.Load() != 1 {
		t.Fatalf("Speichern: %d", w.Code)
	}
	if g := do(h, "GET", "/presets", nil, []*http.Cookie{sid}, nil); !strings.Contains(g.Body.String(), "Gespeichert. Die Tasten sind sofort aktiv.") {
		t.Error("Erfolgsmeldung fehlt")
	}
	if g := do(h, "GET", "/presets", nil, []*http.Cookie{sid}, nil); strings.Contains(g.Body.String(), "Gespeichert. Die Tasten sind sofort aktiv.") {
		t.Error("Erfolgsmeldung nach Neuladen noch da")
	}
	// WLAN-Eingabefehler: Redirect, Passwort wird nie in die Seite geschrieben
	wf := url.Values{"csrf": {tok}, "ssid_manual": {"Netz"}, "security": {"wpa_or_wpa2"}, "wkey": {"kurz7"}}
	if w := do(h, "POST", "/wlan/connect", wf, []*http.Cookie{sid}, nil); w.Code != 303 {
		t.Fatalf("WLAN ungültig: %d", w.Code)
	}
	g = do(h, "GET", "/wlan", nil, []*http.Cookie{sid}, nil)
	if !strings.Contains(g.Body.String(), `value="Netz"`) || strings.Contains(g.Body.String(), "kurz7") {
		t.Error("WLAN-Eingaben nach Redirect falsch")
	}
	// kein Passwortfeld auf der Seite (Browser fragen sonst „Passwort speichern?“)
	if strings.Contains(g.Body.String(), `type="password"`) || strings.Contains(g.Body.String(), `name="password"`) {
		t.Error("type=password auf der Seite")
	}
}

func TestWlanAsync(t *testing.T) {
	s, fc := setup(t)
	h := s.Handler()
	_, sid := login(t, h, testPW)
	tok := csrfOf(t, h, sid)
	wf := url.Values{"csrf": {tok}, "ssid_manual": {"Netz"}, "security": {"wpa_or_wpa2"}, "wkey": {"langgenug"}}
	w := do(h, "POST", "/wlan/connect", wf, []*http.Cookie{sid}, map[string]string{"X-Strev-Async": "1"})
	var res struct {
		Started  bool
		Location string
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &res) != nil || !res.Started || res.Location != "/wlan#netzwerk" {
		t.Fatalf("async connect: %d %s", w.Code, w.Body)
	}
	// Eingabefehler: kein Start, Meldung liegt für die nächste Seite bereit
	wf.Set("wkey", "kurz7")
	w = do(h, "POST", "/wlan/connect", wf, []*http.Cookie{sid}, map[string]string{"X-Strev-Async": "1"})
	if json.Unmarshal(w.Body.Bytes(), &res) != nil || res.Started {
		t.Fatalf("async ungültig: %s", w.Body)
	}
	g := do(h, "GET", "/wlan", nil, []*http.Cookie{sid}, nil)
	if !strings.Contains(g.Body.String(), `value="Netz"`) || strings.Contains(g.Body.String(), "kurz7") {
		t.Error("Eingaben nach async-Fehler nicht angezeigt")
	}
	if !strings.Contains(g.Body.String(), "Heimnetz &lt;1&gt;") {
		t.Error("gespeicherte SSID fehlt oder nicht escaped")
	}
	if w := do(h, "GET", "/wlan/status", nil, []*http.Cookie{sid}, nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"running":true`) {
		t.Errorf("status: %d %s", w.Code, w.Body)
	}
	body := g.Body.String()
	if !strings.Contains(body, `action="/wlan/forget"`) || !strings.Contains(body, "Alle entfernen") || !strings.Contains(body, "Rückgängig") {
		t.Error("Entfernen/Alle entfernen/Rückgängig fehlt")
	}
	if !strings.Contains(body, `name="apply_network"`) || !strings.Contains(body, "erst nach einem Neustart") {
		t.Error("Leiste für Netzwerkänderungen fehlt")
	}
	// Entfernen merkt nur vor (Redirect), kein Übernehmen
	if w := do(h, "POST", "/wlan/forget", url.Values{"csrf": {tok}, "ssid": {"Heimnetz <1>"}}, []*http.Cookie{sid}, nil); w.Code != 303 || fc.forgets.Load() != 1 || fc.applies.Load() != 0 {
		t.Errorf("forget: %d", w.Code)
	}
	if w := do(h, "POST", "/wlan/forget", url.Values{"ssid": {"x"}}, []*http.Cookie{sid}, nil); w.Code != 403 {
		t.Errorf("forget ohne CSRF: %d", w.Code)
	}
	// Übernehmen speichert die Sender mit und startet neu
	pf := url.Values{"csrf": {tok}, "apply_network": {"1"}}
	for i, p := range config.Defaults().Presets {
		pf.Set("name"+strconv.Itoa(i+1), p.Name)
		pf.Set("url"+strconv.Itoa(i+1), p.URL)
	}
	w = do(h, "POST", "/presets", pf, []*http.Cookie{sid}, map[string]string{"X-Strev-Async": "1"})
	if json.Unmarshal(w.Body.Bytes(), &res) != nil || !res.Started || fc.puts.Load() != 1 || fc.applies.Load() != 1 {
		t.Errorf("apply: %d %s puts=%d applies=%d", w.Code, w.Body, fc.puts.Load(), fc.applies.Load())
	}
	// ungültige Sender: nichts übernehmen, kein Neustart
	pf.Set("url2", "ftp://x")
	w = do(h, "POST", "/presets", pf, []*http.Cookie{sid}, map[string]string{"X-Strev-Async": "1"})
	if json.Unmarshal(w.Body.Bytes(), &res) != nil || res.Started || fc.applies.Load() != 1 {
		t.Errorf("apply ungültig: %s", w.Body)
	}
	if w := do(h, "GET", "/wlan/status", nil, nil, nil); w.Code != 303 {
		t.Errorf("status ohne Sitzung: %d", w.Code)
	}
}

func TestPing(t *testing.T) {
	s, _ := setup(t)
	h := s.Handler()
	if w := do(h, "GET", "/ping", nil, nil, nil); w.Code != 401 {
		t.Errorf("ping ohne Sitzung: %d", w.Code)
	}
	_, sid := login(t, h, testPW)
	if w := do(h, "GET", "/ping", nil, []*http.Cookie{sid}, nil); w.Code != 204 {
		t.Errorf("ping mit Sitzung: %d", w.Code)
	}
	if !strings.Contains(do(h, "GET", "/presets", nil, []*http.Cookie{sid}, nil).Header().Get("Content-Security-Policy"), "connect-src 'self'") {
		t.Error("CSP ohne connect-src 'self' (Lebenszeichen blockiert)")
	}
}
