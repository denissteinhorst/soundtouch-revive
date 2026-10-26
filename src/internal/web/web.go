// Package web ist die HTTPS-Oberfläche (läuft als nobody). Kein JavaScript, deutsche Texte.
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
)

// Server ist die Weboberfläche.
type Server struct {
	AuthPath  string
	CoreURL   string
	TokenPath string
	Sessions  *auth.Sessions
	Limiter   *auth.Limiter
	Version   string

	tmpl    *template.Template
	loginMu sync.Mutex
	client  *http.Client

	scanMu   sync.Mutex
	lastScan []wifi.Network
}

// New erzeugt den Server.
func New(authPath, coreURL, tokenPath, version string) (*Server, error) {
	t, err := template.New("").Funcs(template.FuncMap{
		"inc": func(i int) int { return i + 1 },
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
	m.HandleFunc("GET /login", s.loginPage)
	m.HandleFunc("POST /login", s.login)
	m.HandleFunc("POST /logout", s.require(s.logout))
	m.HandleFunc("GET /presets", s.require(s.presetsPage))
	m.HandleFunc("POST /presets", s.require(s.presetsSave))
	m.HandleFunc("POST /presets/test", s.require(s.presetsTest))
	m.HandleFunc("GET /wlan", s.require(s.wlanPage))
	m.HandleFunc("POST /wlan/scan", s.require(s.wlanScan))
	m.HandleFunc("POST /wlan/connect", s.require(s.wlanConnect))
	return headers(m)
}

func headers(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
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
		data["Title"] = map[string]string{"login.html": "Anmelden", "presets.html": "Sender", "wlan.html": "Netzwerk"}[name]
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
	s.renderLogin(w, r, "")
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
	s.render(w, "login.html", map[string]any{"CSRF": pre, "Error": msg, "NoPassword": err != nil})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if err := r.ParseForm(); err != nil {
		s.renderLogin(w, r, "Ungültige Anfrage.")
		return
	}
	pre, err := r.Cookie(cookiePre)
	if err != nil || !auth.TokenEqual(pre.Value, r.PostForm.Get("csrf")) {
		log.Printf("login abgelehnt (Formular-Token): %s, Cookie vorhanden: %v", ip, err == nil)
		w.WriteHeader(http.StatusForbidden)
		s.renderLogin(w, r, "Formular abgelaufen. Bitte erneut versuchen.")
		return
	}
	if blocked, d := s.Limiter.Blocked(ip); blocked {
		log.Printf("login gesperrt: %s", ip)
		w.WriteHeader(http.StatusTooManyRequests)
		s.renderLogin(w, r, fmt.Sprintf("Zu viele Fehlversuche. Bitte in %d Minuten erneut versuchen.", int(d.Minutes())+1))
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
		w.WriteHeader(http.StatusUnauthorized)
		s.renderLogin(w, r, "Passwort falsch.")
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

// --- Presets ---

type row struct {
	Name, URL       string
	NameErr, URLErr string
	Sync            string
	Test            *proxy.Result
}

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

func (s *Server) presetsPage(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	rows, err := s.loadRows(r)
	info, msg := s.Sessions.PopFlash(ss.ID)
	if err != nil {
		msg = "Die Belegung konnte nicht geladen werden (" + err.Error() + ")."
	}
	s.render(w, "presets.html", map[string]any{"CSRF": ss.CSRF, "Rows": rows, "Error": msg, "Info": info, "Page": "presets"})
}

func (s *Server) presetsSave(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	rows := formRows(r)
	var c config.Config
	c.Version = 1
	for i, x := range rows {
		c.Presets[i] = config.Preset{Name: x.Name, URL: x.URL}
	}
	data := map[string]any{"CSRF": ss.CSRF, "Page": "presets"}
	if errs := c.Validate(); len(errs) > 0 {
		for _, e := range errs {
			if e.Field == "name" {
				rows[e.Slot-1].NameErr = e.Err.Error()
			} else {
				rows[e.Slot-1].URLErr = e.Err.Error()
			}
		}
		data["Rows"], data["Error"] = rows, "Nicht gespeichert: Bitte die markierten Felder korrigieren."
		w.WriteHeader(http.StatusUnprocessableEntity)
		s.render(w, "presets.html", data)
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
		data["Error"] = "Speichern fehlgeschlagen: " + err.Error()
	case code == http.StatusUnprocessableEntity:
		for _, e := range res.Errors {
			if e.Field == "name" {
				rows[e.Slot-1].NameErr = e.Message
			} else {
				rows[e.Slot-1].URLErr = e.Message
			}
		}
		data["Error"] = "Nicht gespeichert: Bitte die markierten Felder korrigieren."
	case code != http.StatusOK:
		data["Error"] = "Speichern fehlgeschlagen."
	default:
		for _, x := range res.Sync {
			if x.Slot >= 1 && x.Slot <= config.Slots {
				switch {
				case x.Error != "":
					rows[x.Slot-1].Sync = "Fehler beim Übertragen auf das Gerät."
				case x.Changed:
					rows[x.Slot-1].Sync = "Auf Taste " + strconv.Itoa(x.Slot) + " übertragen."
				}
			}
		}
		if res.OK {
			s.Sessions.SetFlash(ss.ID, "Gespeichert. Die Tasten sind sofort aktiv.", "")
			http.Redirect(w, r, "/presets", http.StatusSeeOther)
			return
		}
		data["Error"] = "Gespeichert, aber nicht alle Tasten konnten auf das Gerät übertragen werden."
	}
	data["Rows"] = rows
	s.render(w, "presets.html", data)
}

func (s *Server) presetsTest(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	rows := formRows(r)
	n, err := strconv.Atoi(r.PostForm.Get("test"))
	data := map[string]any{"CSRF": ss.CSRF, "Page": "presets"}
	if err != nil || n < 1 || n > config.Slots {
		data["Error"] = "Ungültige Taste."
	} else if verr := validate.URL(rows[n-1].URL); verr != nil {
		rows[n-1].URLErr = verr.Error()
	} else {
		var res proxy.Result
		if _, err := s.core(r.Context(), http.MethodPost, "/internal/test", map[string]string{"url": rows[n-1].URL}, &res); err != nil {
			res.Message = "Test fehlgeschlagen: " + err.Error()
		}
		rows[n-1].Test = &res
		data["Info"] = "Test für Taste " + strconv.Itoa(n) + " ausgeführt (noch nicht gespeichert)."
	}
	data["Rows"] = rows
	s.render(w, "presets.html", data)
}

// --- WLAN ---

type ifaceView struct {
	Label, State, IP, SSID string
	Active                 bool
}

func (s *Server) wlanData(r *http.Request, ss *auth.Session) map[string]any {
	data := map[string]any{"CSRF": ss.CSRF, "Page": "wlan", "Securities": validate.SecurityTypes}
	var st struct {
		Interfaces []struct {
			Type, Name, IP, SSID, State string
		} `json:"interfaces"`
		Profiles int    `json:"profiles"`
		Error    string `json:"error"`
	}
	if _, err := s.core(r.Context(), http.MethodGet, "/internal/wifi/status", nil, &st); err == nil && st.Error == "" {
		var views []ifaceView
		for _, i := range st.Interfaces {
			if i.Name == "wlan1" {
				continue
			}
			v := ifaceView{IP: i.IP, SSID: i.SSID}
			switch i.Type {
			case "ETHERNET_INTERFACE":
				v.Label = "LAN"
			default:
				v.Label = "WLAN"
			}
			v.Active = strings.HasSuffix(i.State, "_CONNECTED")
			v.State = map[bool]string{true: "verbunden", false: "nicht verbunden"}[v.Active]
			views = append(views, v)
		}
		data["Interfaces"], data["Profiles"] = views, st.Profiles
	} else {
		data["Error"] = "Netzwerkstatus nicht verfügbar."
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
	s.scanMu.Lock()
	data["Networks"] = s.lastScan
	s.scanMu.Unlock()
	return data
}

func (s *Server) wlanPage(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	data := s.wlanData(r, ss)
	if info, e := s.Sessions.PopFlash(ss.ID); info != "" || e != "" {
		data["Info"], data["Error"] = info, e
	}
	if n := s.Sessions.PopRefresh(ss.ID); n > 0 {
		data["Refresh"] = n
	}
	s.render(w, "wlan.html", data)
}

func (s *Server) wlanScan(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	var res struct {
		Networks []wifi.Network `json:"networks"`
		Error    string         `json:"error"`
	}
	_, err := s.core(r.Context(), http.MethodGet, "/internal/wifi/scan", nil, &res)
	if err == nil && res.Error == "" {
		s.scanMu.Lock()
		s.lastScan = res.Networks
		s.scanMu.Unlock()
	}
	if err != nil || res.Error != "" {
		s.Sessions.SetFlash(ss.ID, "", "Die WLAN-Suche ist fehlgeschlagen.")
	} else {
		s.Sessions.SetFlash(ss.ID, fmt.Sprintf("%d WLAN(s) gefunden.", len(res.Networks)), "")
	}
	http.Redirect(w, r, "/wlan", http.StatusSeeOther)
}

func (s *Server) wlanConnect(w http.ResponseWriter, r *http.Request, ss *auth.Session) {
	ssid := r.PostForm.Get("ssid")
	if m := r.PostForm.Get("ssid_manual"); m != "" {
		ssid = m
	}
	sec := r.PostForm.Get("security")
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
	pw := r.PostForm.Get("password") // WLAN-Passwort (nicht das Login-Passwort)
	data := map[string]any{}
	var verr error
	for _, e := range []error{validate.SSID(ssid), validate.Security(sec), validate.WifiPassword(pw, sec)} {
		if e != nil && verr == nil {
			verr = e
		}
	}
	if verr != nil {
		data = s.wlanData(r, ss)
		data["Error"] = verr.Error()
		s.render(w, "wlan.html", data)
		return
	}
	var res struct {
		OK      bool   `json:"ok"`
		Started bool   `json:"started"`
		Message string `json:"message"`
	}
	_, err := s.core(r.Context(), http.MethodPost, "/internal/wifi/connect", map[string]string{"ssid": ssid, "password": pw, "security": sec}, &res)
	switch {
	case err != nil:
		s.Sessions.SetFlash(ss.ID, "", "Test fehlgeschlagen: "+err.Error())
	case res.OK:
		s.Sessions.SetFlash(ss.ID, res.Message, "")
		s.Sessions.SetRefresh(ss.ID, 80) // nächste Seite lädt sich nach dem LAN-Ausfall selbst neu
	default:
		s.Sessions.SetFlash(ss.ID, "", res.Message)
	}
	http.Redirect(w, r, "/wlan", http.StatusSeeOther)
}
