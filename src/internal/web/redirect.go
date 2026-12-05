package web

import (
	"net"
	"net/http"
	"regexp"
)

var hostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,252})$`)

// RedirectHTTPS leitet http://<Gerät>/… auf https://<Gerät>/ um (SoundTouch 10: dort beantwortet
// sonst Boses WLAN-Setup-Seite Port 80). Ziel ist immer die Startseite auf demselben Host, und nur
// IP-Adressen oder einfache Hostnamen werden übernommen (keine offene Weiterleitung).
func RedirectHTTPS() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if ip := net.ParseIP(host); ip != nil {
			if ip.To4() == nil {
				host = "[" + ip.String() + "]"
			}
		} else if !hostRe.MatchString(host) {
			http.Error(w, "Bitte https:// verwenden.", http.StatusBadRequest)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "https://"+host+"/", http.StatusMovedPermanently)
	})
}
