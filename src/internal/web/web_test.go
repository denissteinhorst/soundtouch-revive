package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"soundtouch-revive/internal/auth"
	"soundtouch-revive/internal/config"
)

const testPW = "1234-5678"

type fakeCore struct {
	srv  *httptest.Server
	puts atomic.Int32
	cfg  config.Config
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
	// ohne CSRF
	if w := do(h, "POST", "/login", url.Values{"password": {testPW}}, nil, nil); w.Code != 403 {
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
	// falsches Passwort → nach 5 Versuchen gesperrt
	for i := 0; i < 5; i++ {
		if w, _ := login(t, h, "1111-1111"); w.Code != 401 {
			t.Fatalf("Fehlversuch %d: %d", i+1, w.Code)
		}
	}
	if w, sid := login(t, h, testPW); w.Code != 429 || sid != nil {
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
			if w.Code != 422 {
				t.Errorf("%s=%q: Code %d", field, p, w.Code)
			}
			if strings.Contains(w.Body.String(), "<script>alert") || strings.Contains(w.Body.String(), "<svg onload") {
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
