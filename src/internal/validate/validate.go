// Package validate prüft alle Eingaben aus der Weboberfläche streng.
// Ungültiges wird mit einer deutschen Meldung abgelehnt und nie still korrigiert.
package validate

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	MaxURLLen  = 512
	MaxNameLen = 32
)

var nameRe = regexp.MustCompile(`^[A-Za-z0-9ÄÖÜäöüß .,:!?&'()+/-]+$`)

// URL prüft eine Stream-URL.
func URL(s string) error {
	if s == "" {
		return errors.New("Bitte eine Stream-URL angeben.")
	}
	if len(s) > MaxURLLen {
		return errors.New("Die URL ist zu lang (höchstens 512 Zeichen).")
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' {
			return errors.New("Die URL darf keine Leerzeichen enthalten.")
		}
		if c < 0x21 || c > 0x7e {
			return errors.New("Die URL enthält unzulässige Zeichen (Steuerzeichen, Zeilenumbrüche oder Nicht-ASCII).")
		}
	}
	scheme, _, ok := strings.Cut(s, "://")
	if !ok {
		return errors.New("Die URL muss mit http:// oder https:// beginnen.")
	}
	switch scheme {
	case "http", "https":
	default:
		if strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https") {
			return errors.New("Bitte das Schema kleinschreiben (http/https).")
		}
		return errors.New("Nur http:// und https:// sind erlaubt.")
	}
	u, err := url.Parse(s)
	if err != nil {
		return errors.New("Die URL ist ungültig.")
	}
	if u.Scheme != scheme || u.Opaque != "" {
		return errors.New("Die URL ist ungültig.")
	}
	if u.User != nil {
		return errors.New("Zugangsdaten in der URL (user:passwort@) sind nicht erlaubt.")
	}
	if u.Hostname() == "" {
		return errors.New("Die URL enthält keinen Hostnamen.")
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return errors.New("Der Port in der URL ist ungültig.")
		}
	}
	if u.Fragment != "" || strings.Contains(s, "#") {
		return errors.New("Die URL darf keinen Anker (#) enthalten.")
	}
	return nil
}

// Name prüft einen Sendernamen für das Display.
func Name(s string) error {
	if s == "" {
		return errors.New("Bitte einen Sendernamen angeben.")
	}
	if !utf8.ValidString(s) {
		return errors.New("Der Sendername enthält ungültige Zeichen.")
	}
	if utf8.RuneCountInString(s) > MaxNameLen {
		return errors.New("Der Sendername ist zu lang (höchstens 32 Zeichen).")
	}
	if !nameRe.MatchString(s) {
		return errors.New("Erlaubt sind Buchstaben (auch ÄÖÜäöüß), Ziffern, Leerzeichen und . , : ! ? & ' ( ) + / -")
	}
	if s != strings.TrimSpace(s) {
		return errors.New("Der Sendername darf nicht mit einem Leerzeichen beginnen oder enden.")
	}
	if strings.Contains(s, "  ") {
		return errors.New("Der Sendername darf keine doppelten Leerzeichen enthalten.")
	}
	return nil
}

// SSID prüft einen WLAN-Namen.
func SSID(s string) error {
	if s == "" {
		return errors.New("Bitte ein WLAN auswählen oder einen Namen eingeben.")
	}
	if len(s) > 32 {
		return errors.New("Der WLAN-Name ist zu lang (höchstens 32 Byte).")
	}
	if !utf8.ValidString(s) {
		return errors.New("Der WLAN-Name enthält ungültige Zeichen.")
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return errors.New("Der WLAN-Name enthält Steuerzeichen.")
		}
	}
	return nil
}

// SecurityTypes sind die von der Bose-Firmware akzeptierten Werte.
var SecurityTypes = []string{"wpa_or_wpa2", "wpa2aes", "wpaaes", "wpa2tkip", "wpatkip", "wep", "none"}

// Security prüft den Sicherheitstyp.
func Security(s string) error {
	for _, t := range SecurityTypes {
		if s == t {
			return nil
		}
	}
	return errors.New("Unbekannter Sicherheitstyp.")
}

var hex64 = regexp.MustCompile(`^[0-9A-Fa-f]{64}$`)

// WifiPassword prüft das WLAN-Passwort passend zum Sicherheitstyp.
func WifiPassword(pw, security string) error {
	if security == "none" {
		if pw != "" {
			return errors.New("Für ein offenes WLAN darf kein Passwort angegeben werden.")
		}
		return nil
	}
	if security == "wep" {
		if l := len(pw); l != 5 && l != 13 && l != 10 && l != 26 {
			return errors.New("Ein WEP-Schlüssel hat 5 oder 13 Zeichen (bzw. 10 oder 26 Hex-Zeichen).")
		}
	} else if !hex64.MatchString(pw) && (len(pw) < 8 || len(pw) > 63) {
		return errors.New("Das WLAN-Passwort muss 8 bis 63 Zeichen lang sein.")
	}
	for i := 0; i < len(pw); i++ {
		if pw[i] < 0x20 || pw[i] > 0x7e {
			return errors.New("Das WLAN-Passwort darf nur druckbare ASCII-Zeichen enthalten.")
		}
	}
	return nil
}
