// Package web ist die HTTPS-Oberfläche (läuft als nobody), deutsche Texte. Alles funktioniert ohne
// JavaScript; static/app.js ergänzt nur Komfort (Hinweise, Sitzung pro Tab, Lebenszeichen).
// Jedes Formular antwortet mit Post/Redirect/Get, F5 schickt also nie ein Formular erneut ab.
// Schreibende Aktionen gehen über die interne API von strev core (Loopback, Token).
package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"soundtouch-revive/internal/auth"
	"soundtouch-revive/internal/config"
	"soundtouch-revive/internal/proxy"
	"soundtouch-revive/internal/validate"
	"soundtouch-revive/internal/wifi"
)

//go:embed templates/*.html static/*
var assets embed.FS

const (
	cookieSID = "__Host-strev_sid"
	cookiePre = "__Host-strev_pre"
	cookieMsg = "__Host-strev_msg" // Login-Fehler für die nächste Login-Seite (Post/Redirect/Get)
)

// Server ist die Weboberfläche.
type Server struct {
	AuthPath  string
	CoreURL   string
	TokenPath string
	Sessions  *auth.Sessions
	Limiter   *auth.Limiter
	Version   string
	// USB: Gerät ohne Display und LAN (SoundTouch 10): Passwort wird vorgelesen statt angezeigt
	USB bool

	tmpl    *template.Template
	loginMu sync.Mutex
	client  *http.Client

	scanMu   sync.Mutex
	lastScan []wifi.Network
}

// New erzeugt den Server.
func New(authPath, coreURL, tokenPath, version string) (*Server, error) {
	t, err := template.New("").Funcs(template.FuncMap{
		"inc":      func(i int) int { return i + 1 },
		"secLabel": secLabel,
	}).ParseFS(assets, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &Server{
		AuthPath: authPath, CoreURL: coreURL, TokenPath: tokenPath, Version: version,
		Sessions: auth.NewSessions(), Limiter: auth.NewLimiter(), tmpl: t,
		client: &http.Client{Timeout: 100 * time.Second},
	}, nil
}

// secLabel ist die Anzeige eines Sicherheitstyps der Bose-Firmware.
func secLabel(t string) string {
	if l, ok := map[string]string{"wpa_or_wpa2": "WPA/WPA2", "wpa2aes": "WPA2 (AES)", "wpaaes": "WPA (AES)",
		"wpa2tkip": "WPA2 (TKIP)", "wpatkip": "WPA (TKIP)", "wep": "WEP", "none": "offen"}[t]; ok {
		return l
	}
	return t
}

// Handler mit Sicherheits-Headern.
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.Handle("GET /static/", http.FileServerFS(assets))
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if s.session(r) != nil {
			http.Redirect(w, r, "/presets", http.StatusSeeOther)
		} else {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
		}
	})
	// Lebenszeichen der offenen Seite (app.js): hält die Sitzung, solange der Tab offen ist.
	m.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) {
		if s.session(r) == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	m.HandleFunc("GET /login", s.loginPage)
	m.HandleFunc("POST /login", s.login)
	m.HandleFunc("POST /logout", s.require(s.logout))
	m.HandleFunc("GET /presets", s.require(s.page))
	m.HandleFunc("POST /presets", s.require(s.presetsSave))
	m.HandleFunc("POST /presets/test", s.require(s.presetsTest))
	m.HandleFunc("GET /wlan", s.require(s.page))
	m.HandleFunc("POST /wlan/scan", s.require(s.wlanScan))
	m.HandleFunc("POST /wlan/connect", s.require(s.wlanConnect))
	m.HandleFunc("GET /wlan/status", s.require(s.wlanStatus))
	m.HandleFunc("POST /wlan/forget", s.require(s.wlanForget))
	return headers(m)
}

func headers(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "same-origin") // nicht no-referrer: sonst senden Browser bei Formularen "Origin: null"
		hd.Set("Cache-Control", "no-store")
		hd.Set("Cross-Origin-Opener-Policy", "same-origin")
		hd.Set("Cross-Origin-Resource-Policy", "same-origin")
		// Cross-Origin-Anfragen ablehnen
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if o := r.Header.Get("Origin"); o != "" && o != "https://"+r.Host {
				log.Printf("abgelehnt (Origin %q, Host %q): %s %s", o, r.Host, r.Method, r.URL.Path)
				http.Error(w, "Anfrage abgelehnt (fremder Ursprung).", http.StatusForbidden)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		}
		h.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func (s *Server) session(r *http.Request) *auth.Session {
	c, err := r.Cookie(cookieSID)
	if err != nil {
		return nil
	}
	return s.Sessions.Get(c.Value)
}

func (s *Server) require(h func(http.ResponseWriter, *http.Request, *auth.Session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ss := s.session(r)
		if ss == nil {
			if r.Method == http.MethodGet {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
			} else {
				http.Error(w, "Nicht angemeldet oder Sitzung abgelaufen.", http.StatusForbidden)
			}
			return
		}
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil || !auth.TokenEqual(r.PostForm.Get("csrf"), ss.CSRF) {
				http.Error(w, "Ungültiges Formular-Token (CSRF). Bitte Seite neu laden.", http.StatusForbidden)
				return
			}
		}
		h(w, r, ss)
	}
}

func setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
}

func (s *Server) render(w http.ResponseWriter, name string, data map[string]any) {
	data["Version"] = s.Version
	if _, ok := data["Title"]; !ok {
		data["Title"] = map[string]string{"login.html": "Anmelden", "index.html": "Einstellungen"}[name]
	}
	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		log.Printf("template %s: %v", name, err)
		http.Error(w, "Interner Fehler", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(buf.Bytes())
}

// --- Login ---

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	if s.session(r) != nil {
		http.Redirect(w, r, "/presets", http.StatusSeeOther)
		return
	}
	msg := ""
	if c, err := r.Cookie(cookieMsg); err == nil {
		msg = loginMessage(c.Value)
		setCookie(w, cookieMsg, "", -1)
	}
	s.renderLogin(w, r, msg)
}

// loginFailed leitet mit einem Fehlercode zurück zur Login-Seite (F5 sendet das Passwort nicht erneut).
func loginFailed(w http.ResponseWriter, r *http.Request, code string) {
	setCookie(w, cookieMsg, code, 60)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func loginMessage(code string) string {
	switch {
	case code == "falsch":
		return "Passwort falsch."
	case code == "abgelaufen":
		return "Formular abgelaufen. Bitte erneut versuchen."
	case code == "ungueltig":
		return "Ungültige Anfrage."
	case strings.HasPrefix(code, "gesperrt-"):
		if n, err := strconv.Atoi(code[len("gesperrt-"):]); err == nil && n > 0 && n <= 60 {
			return fmt.Sprintf("Zu viele Fehlversuche. Bitte in %d Minuten erneut versuchen.", n)
		}
	}
	return ""
}

// renderLogin verwendet ein vorhandenes Pre-Session-Cookie weiter (mehrere Tabs, Zurück-Taste,
// Seiten aus dem Cache bleiben gültig) und setzt sonst ein neues.
func (s *Server) renderLogin(w http.ResponseWriter, r *http.Request, msg string) {
	pre := ""
	if c, err := r.Cookie(cookiePre); err == nil && len(c.Value) == 43 {
		pre = c.Value
	} else {
		pre = auth.RandomToken()
	}
	setCookie(w, cookiePre, pre, 1800)
	_, err := os.Stat(s.AuthPath)
	s.render(w, "login.html", map[string]any{"CSRF": pre, "Error": msg, "NoPassword": err != nil, "USB": s.USB})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if err := r.ParseForm(); err != nil {
		loginFailed(w, r, "ungueltig")
		return
	}
	pre, err := r.Cookie(cookiePre)
	if err != nil || !auth.TokenEqual(pre.Value, r.PostForm.Get("csrf")) {
		log.Printf("login abgelehnt (Formular-Token): %s, Cookie vorhanden: %v", ip, err == nil)
		loginFailed(w, r, "abgelaufen")
		return
	}
	if blocked, d := s.Limiter.Blocked(ip); blocked {
		log.Printf("login gesperrt: %s", ip)
		loginFailed(w, r, "gesperrt-"+strconv.Itoa(int(d.Minutes())+1))
		return
	}
	pw := loginPassword(r)
	if pw == "" {
		log.Printf("login: Eingabe unvollständig/ungültig: %s", ip)
	}
	start := time.Now()
	s.loginMu.Lock() // PBKDF2 nacheinander, damit die CPU für die Wiedergabe frei bleibt
	ok := false
	if rec, err := auth.LoadRecord(s.AuthPath); err == nil && pw != "" {
		ok = rec.Verify(pw)
	}
	s.loginMu.Unlock()
	if !ok {
		s.Limiter.Fail(ip)
		if d := time.Second - time.Since(start); d > 0 {
			time.Sleep(d)
		}
		log.Printf("login fehlgeschlagen: %s", ip)
		loginFailed(w, r, "falsch")
		return
	}
	s.Limiter.Success(ip)
	ss := s.Sessions.Create()
	setCookie(w, cookiePre, "", -1)
	setCookie(w, cookieSID, ss.ID, 0)
	log.Printf("login erfolgreich: %s", ip)
	http.Redirect(w, r, "/presets", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	s.Sessions.Delete(ss.ID)
	setCookie(w, cookieSID, "", -1)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// loginPassword setzt das Passwort aus den 8 Ziffernfeldern zusammen (d1–d8 → NNNN-NNNN).
// Ohne JavaScript bzw. für Skripte ist auch ein Feld "password" (NNNN-NNNN oder NNNNNNNN) erlaubt.
func loginPassword(r *http.Request) string {
	var b strings.Builder
	for i := 1; i <= 8; i++ {
		v := r.PostForm.Get("d" + strconv.Itoa(i))
		if len(v) != 1 || v[0] < '0' || v[0] > '9' {
			b.Reset()
			break
		}
		b.WriteString(v)
		if i == 4 {
			b.WriteByte('-')
		}
	}
	if b.Len() == 9 {
		return b.String()
	}
	pw := strings.TrimSpace(r.PostForm.Get("password"))
	if len(pw) == 8 && strings.Trim(pw, "0123456789") == "" {
		pw = pw[:4] + "-" + pw[4:]
	}
	if !auth.FormatRe.MatchString(pw) {
		return ""
	}
	return pw
}

// --- Aufrufe an core ---

func (s *Server) core(ctx context.Context, method, path string, in, out any) (int, error) {
	tok, err := os.ReadFile(s.TokenPath)
	if err != nil {
		return 0, errors.New("strev core nicht erreichbar")
	}
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.CoreURL+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-Strev-Token", strings.TrimSpace(string(tok)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, errors.New("strev core nicht erreichbar")
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

// --- Seite ---

// pageState hinterlegt ein POST für die nächste Seite (Post/Redirect/Get): Meldung, nicht
// gespeicherte Eingaben, Testergebnis. Nach dem Anzeigen ist er weg, F5 zeigt den gespeicherten Stand.
type pageState struct {
	Notice  notice
	Rows    *[config.Slots]row
	WLAN    *wlanForm
	Refresh int // automatisches Neuladen der Seite (Sekunden)
}

// notice ist die Meldung im Hinweisfenster (unten rechts).
type notice struct {
	Kicker, Title string
	Info, Error   string
	Test          *proxy.Result
}

// wlanForm sind die WLAN-Eingaben ohne Passwort (das wird nie zurück in die Seite geschrieben).
type wlanForm struct{ SSID, Manual, Security string }

// done hinterlegt den Zustand und leitet auf die Seite (mit Abschnitt) um.
func (s *Server) done(w http.ResponseWriter, r *http.Request, ss *auth.Session, st *pageState, target string) {
	s.Sessions.SetStash(ss.ID, st)
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) page(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	st, _ := s.Sessions.PopStash(ss.ID).(*pageState)
	if st == nil {
		st = &pageState{}
	}
	data := s.wlanData(r, st)
	data["CSRF"], data["Page"] = ss.CSRF, strings.TrimPrefix(r.URL.Path, "/")
	saved, err := s.loadRows(r)
	if err != nil {
		data["LoadError"] = "Die Belegung konnte nicht geladen werden (" + err.Error() + ")."
	}
	rows := saved
	if st.Rows != nil {
		rows = *st.Rows
	}
	for i := range rows {
		rows[i].SavedName, rows[i].SavedURL = saved[i].Name, saved[i].URL
	}
	data["Rows"] = rows
	if st.Notice.Info != "" || st.Notice.Error != "" || st.Notice.Test != nil {
		data["Notice"] = st.Notice
	}
	if st.Refresh > 0 {
		data["Refresh"] = st.Refresh
	}
	s.render(w, "index.html", data)
}

// --- Presets ---

type row struct {
	Name, URL           string
	SavedName, SavedURL string // gespeicherter Stand (Anzeige „nicht gespeichert“)
	NameErr, URLErr     string
	Sync                string // Ergebnis der Übertragung auf das Gerät nach dem Speichern
	SyncErr             bool
	Test                *proxy.Result
}

// Dirty: Eingaben weichen vom gespeicherten Stand ab.
func (x row) Dirty() bool { return x.Name != x.SavedName || x.URL != x.SavedURL }

func (s *Server) loadRows(r *http.Request) ([config.Slots]row, error) {
	var rows [config.Slots]row
	var c config.Config
	if _, err := s.core(r.Context(), http.MethodGet, "/internal/presets", nil, &c); err != nil {
		return rows, err
	}
	for i, p := range c.Presets {
		rows[i].Name, rows[i].URL = p.Name, p.URL
	}
	return rows, nil
}

func formRows(r *http.Request) [config.Slots]row {
	var rows [config.Slots]row
	for i := range rows {
		rows[i].Name = r.PostForm.Get("name" + strconv.Itoa(i+1))
		rows[i].URL = r.PostForm.Get("url" + strconv.Itoa(i+1))
	}
	return rows
}

const invalidMsg = "Nicht gespeichert: Bitte die markierten Felder korrigieren."

func (s *Server) presetsSave(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	rows := formRows(r)
	st := &pageState{Rows: &rows, Notice: notice{Kicker: "Sender", Title: "Tasten 1–6"}}
	restart := false
	var c config.Config
	c.Version = 1
	for i, x := range rows {
		c.Presets[i] = config.Preset{Name: x.Name, URL: x.URL}
	}
	if errs := c.Validate(); len(errs) > 0 {
		for _, e := range errs {
			if e.Field == "name" {
				rows[e.Slot-1].NameErr = e.Err.Error()
			} else {
				rows[e.Slot-1].URLErr = e.Err.Error()
			}
		}
		st.Notice.Error = invalidMsg
		s.asyncDone(w, r, ss, st, false, "/presets#sender")
		return
	}
	var res struct {
		OK     bool `json:"ok"`
		Errors []struct {
			Slot    int    `json:"slot"`
			Field   string `json:"field"`
			Message string `json:"message"`
		} `json:"errors"`
		Sync []struct {
			Slot    int    `json:"slot"`
			Changed bool   `json:"changed"`
			Error   string `json:"error"`
		} `json:"sync"`
	}
	code, err := s.core(r.Context(), http.MethodPut, "/internal/presets", c, &res)
	switch {
	case err != nil:
		st.Notice.Error = "Speichern fehlgeschlagen: " + err.Error()
	case code == http.StatusUnprocessableEntity:
		for _, e := range res.Errors {
			if e.Slot < 1 || e.Slot > config.Slots {
				continue
			}
			if e.Field == "name" {
				rows[e.Slot-1].NameErr = e.Message
			} else {
				rows[e.Slot-1].URLErr = e.Message
			}
		}
		st.Notice.Error = invalidMsg
	case code != http.StatusOK:
		st.Notice.Error = "Speichern fehlgeschlagen."
	default:
		for _, x := range res.Sync {
			if x.Slot >= 1 && x.Slot <= config.Slots {
				switch {
				case x.Error != "":
					rows[x.Slot-1].Sync, rows[x.Slot-1].SyncErr = "Übertragung fehlgeschlagen", true
				case x.Changed:
					rows[x.Slot-1].Sync = "Auf Taste " + strconv.Itoa(x.Slot) + " übertragen"
				}
			}
		}
		if res.OK {
			st.Notice.Info = "Gespeichert. Die Tasten sind sofort aktiv."
		} else {
			st.Notice.Error = "Gespeichert, aber nicht alle Tasten konnten auf das Gerät übertragen werden."
		}
		if r.PostForm.Get("apply_network") == "1" {
			// Sender sind gespeichert, jetzt die vorgemerkten Netzwerkänderungen (mit Neustart)
			st.Notice.Kicker, st.Notice.Title = "Übernehmen", "Sender und Netzwerk"
			var ar struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}
			if _, err := s.core(r.Context(), http.MethodPost, "/internal/wifi/apply", nil, &ar); err != nil {
				st.Notice.Info, st.Notice.Error = "", "Sender gespeichert, Netzwerkänderungen fehlgeschlagen: "+err.Error()
			} else if !ar.OK {
				st.Notice.Info, st.Notice.Error = "", "Sender gespeichert. "+ar.Message
			} else {
				st.Notice.Info, st.Notice.Error = "Sender gespeichert. "+ar.Message, ""
				st.Refresh = 150 // ohne JavaScript: nach dem Neustart neu laden (führt zur Anmeldung)
				restart = true
			}
		}
	}
	s.asyncDone(w, r, ss, st, restart, "/presets#sender")
}

func (s *Server) presetsTest(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	rows := formRows(r)
	st := &pageState{Rows: &rows, Notice: notice{Kicker: "Stream-Test"}}
	n, err := strconv.Atoi(r.PostForm.Get("test"))
	if err != nil || n < 1 || n > config.Slots {
		st.Notice.Error = "Ungültige Taste."
		s.done(w, r, ss, st, "/presets#sender")
		return
	}
	x := &rows[n-1]
	st.Notice.Title = "Taste " + strconv.Itoa(n)
	if x.Name != "" {
		st.Notice.Title += " · " + x.Name
	}
	if verr := validate.URL(x.URL); verr != nil {
		x.URLErr = verr.Error()
		st.Notice.Error = "Nicht getestet: " + verr.Error()
	} else {
		var res proxy.Result
		if _, err := s.core(r.Context(), http.MethodPost, "/internal/test", map[string]string{"url": x.URL}, &res); err != nil {
			res.Message = "Test fehlgeschlagen: " + err.Error()
		}
		x.Test, st.Notice.Test = &res, &res
		st.Notice.Info = "Test ausgeführt (noch nicht gespeichert)."
	}
	s.done(w, r, ss, st, "/presets#taste-"+strconv.Itoa(n))
}

// --- WLAN ---

// savedProfile ist ein gespeichertes WLAN; Pending: zum Entfernen vorgemerkt.
type savedProfile struct {
	wifi.Profile
	Pending bool `json:"pending"`
}

type ifaceView struct {
	Label, State, IP, SSID string
	Ethernet, Active       bool
}

func (s *Server) wlanData(r *http.Request, st *pageState) map[string]any {
	data := map[string]any{"Securities": validate.SecurityTypes, "WLAN": st.WLAN}
	var ns struct {
		Interfaces []struct {
			Type, Name, IP, SSID, State string
		} `json:"interfaces"`
		Profiles int    `json:"profiles"`
		USB      bool   `json:"usb"` // Gerät ohne LAN, Wartung über USB (SoundTouch 10)
		Error    string `json:"error"`
	}
	if _, err := s.core(r.Context(), http.MethodGet, "/internal/wifi/status", nil, &ns); err == nil && ns.Error == "" {
		data["USB"] = ns.USB
		var views []ifaceView
		var active *ifaceView
		for _, i := range ns.Interfaces {
			if i.Name == "wlan1" || strings.Contains(i.Name, ":") { // zweite WLAN-Schnittstelle, Aliase (wlan0:avahi)
				continue
			}
			v := ifaceView{IP: i.IP, SSID: i.SSID, Ethernet: i.Type == "ETHERNET_INTERFACE"}
			v.Label = map[bool]string{true: "LAN", false: "WLAN"}[v.Ethernet]
			v.Active = strings.HasSuffix(i.State, "_CONNECTED")
			v.State = map[bool]string{true: "verbunden", false: "nicht verbunden"}[v.Active]
			views = append(views, v)
		}
		for i := range views {
			if views[i].Active && (active == nil || views[i].Ethernet) {
				active = &views[i] // steckt ein Kabel, gilt LAN
			}
		}
		data["Interfaces"], data["Profiles"], data["Active"] = views, ns.Profiles, active
	} else {
		data["NetError"] = "Netzwerkstatus nicht verfügbar."
	}
	var wr struct {
		Running, Done, OK bool
		SSID, Message     string
		Finished          time.Time
	}
	if _, err := s.core(r.Context(), http.MethodGet, "/internal/wifi/result", nil, &wr); err == nil && (wr.Running || wr.Done) {
		data["WifiResult"] = wr
		if wr.Running {
			data["Refresh"] = 10
		}
	}
	var pr struct {
		Profiles []savedProfile `json:"profiles"`
		Error    string         `json:"error"`
	}
	if _, err := s.core(r.Context(), http.MethodGet, "/internal/wifi/profiles", nil, &pr); err == nil && pr.Error == "" {
		pending := 0
		for _, p := range pr.Profiles {
			if p.Pending {
				pending++
			}
		}
		data["SavedProfiles"], data["PendingForget"] = pr.Profiles, pending
		data["AllPending"] = pending > 0 && pending == len(pr.Profiles)
	} else {
		data["ProfilesError"] = "Die Liste der gespeicherten WLANs ist nicht verfügbar."
	}
	s.scanMu.Lock()
	data["Networks"] = s.lastScan
	s.scanMu.Unlock()
	return data
}

func (s *Server) wlanScan(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	var res struct {
		Networks []wifi.Network `json:"networks"`
		Error    string         `json:"error"`
	}
	st := &pageState{Notice: notice{Kicker: "WLAN", Title: "WLAN-Suche"}}
	_, err := s.core(r.Context(), http.MethodGet, "/internal/wifi/scan", nil, &res)
	if err != nil || res.Error != "" {
		st.Notice.Error = "Die WLAN-Suche ist fehlgeschlagen."
	} else {
		s.scanMu.Lock()
		s.lastScan = res.Networks
		s.scanMu.Unlock()
		st.Notice.Info = fmt.Sprintf("%d WLAN(s) gefunden.", len(res.Networks))
	}
	s.done(w, r, ss, st, "/wlan#netzwerk")
}

func (s *Server) wlanConnect(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	f := &wlanForm{SSID: r.PostForm.Get("ssid"), Manual: r.PostForm.Get("ssid_manual"), Security: r.PostForm.Get("security")}
	ssid := f.SSID
	if f.Manual != "" {
		ssid = f.Manual
	}
	st := &pageState{Notice: notice{Kicker: "WLAN-Test", Title: ssid}}
	sec := f.Security
	if sec == "auto" {
		sec = "wpa_or_wpa2"
		s.scanMu.Lock()
		for _, n := range s.lastScan {
			if n.SSID == ssid {
				sec = n.Security
			}
		}
		s.scanMu.Unlock()
	}
	// WLAN-Schlüssel (nicht das Login-Passwort); Feldname bewusst nicht "password", sonst bieten
	// Browser an, ihn als Anmeldedaten zu speichern
	pw := r.PostForm.Get("wkey")
	for _, e := range []error{validate.SSID(ssid), validate.Security(sec), validate.WifiPassword(pw, sec)} {
		if e != nil {
			st.WLAN, st.Notice.Error = f, e.Error()
			s.asyncDone(w, r, ss, st, false, "/wlan#wlan-neu")
			return
		}
	}
	var res struct {
		OK      bool   `json:"ok"`
		Started bool   `json:"started"`
		Message string `json:"message"`
	}
	_, err := s.core(r.Context(), http.MethodPost, "/internal/wifi/connect", map[string]string{"ssid": ssid, "password": pw, "security": sec}, &res)
	switch {
	case err != nil:
		st.WLAN, st.Notice.Error = f, "Test fehlgeschlagen: "+err.Error()
	case res.OK:
		st.Notice.Info = res.Message
		// ohne JavaScript: nächste Seite lädt sich nach dem LAN-Ausfall selbst neu (mit Puffer)
		st.Refresh = 150
	default:
		st.WLAN, st.Notice.Error = f, res.Message
	}
	s.asyncDone(w, r, ss, st, err == nil && res.OK, "/wlan#netzwerk")
}

// wlanDone antwortet app.js (X-Strev-Async) mit JSON statt mit einer Weiterleitung: app.js zeigt
// selbst den Wartebildschirm und lädt erst neu, wenn das Gerät wieder antwortet (eine
// Weiterleitung kann im LAN-Ausfall hängen bleiben). Der Zustand liegt in beiden Fällen bereit.
func (s *Server) asyncDone(w http.ResponseWriter, r *http.Request, ss *auth.Session, st *pageState, started bool, target string) {
	if r.Header.Get("X-Strev-Async") != "1" {
		s.done(w, r, ss, st, target)
		return
	}
	s.Sessions.SetStash(ss.ID, st)
	writeJSONResp(w, map[string]any{"started": started, "location": target})
}

// wlanForget merkt WLANs zum Entfernen vor (ssid oder all=1, undo=1 hebt auf). Übernommen wird
// gesammelt über die Leiste unten („Übernehmen & neu starten“, presetsSave mit apply_network).
func (s *Server) wlanForget(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	ssid := r.PostForm.Get("ssid")
	all, undo := r.PostForm.Get("all") == "1", r.PostForm.Get("undo") == "1"
	title := ssid
	if all {
		title = "Alle gespeicherten WLANs"
	}
	st := &pageState{Notice: notice{Kicker: "WLAN entfernen", Title: title}}
	var res struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	_, err := s.core(r.Context(), http.MethodPost, "/internal/wifi/forget", map[string]any{"ssid": ssid, "all": all, "undo": undo}, &res)
	switch {
	case err != nil:
		st.Notice.Error = "Vormerken fehlgeschlagen: " + err.Error()
	case !res.OK:
		st.Notice.Error = res.Message
	case undo:
		st.Notice.Info = "Vormerkung aufgehoben."
	default:
		st.Notice.Info = "Zum Entfernen vorgemerkt. Wirksam erst mit „Übernehmen & neu starten“ in der Leiste unten."
	}
	s.done(w, r, ss, st, "/wlan#wlan-gespeichert")
}

// wlanStatus meldet app.js, ob der WLAN-Test noch läuft (Abfrage nach dem LAN-Ausfall).
func (s *Server) wlanStatus(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	var wr struct{ Running bool }
	if _, err := s.core(r.Context(), http.MethodGet, "/internal/wifi/result", nil, &wr); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	writeJSONResp(w, map[string]any{"running": wr.Running})
}

func writeJSONResp(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
