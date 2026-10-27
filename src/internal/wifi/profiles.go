package wifi

import (
	"bytes"
	"encoding/xml"
	"errors"
	"os"
	"regexp"
	"sort"
)

// ProfilesPath ist die Profildatei der Firmware (NetManager).
const ProfilesPath = "/mnt/nv/BoseApp-Persistence/1/NetworkProfiles.xml"

// Profile ist ein gespeichertes WLAN. Passphrase und WEP-Schlüssel der Datei werden nie gelesen.
type Profile struct {
	SSID          string `json:"ssid"`
	Security      string `json:"security"`
	Priority      int    `json:"priority"`
	LastConnected string `json:"lastConnected"`
}

// Profiles liest die gespeicherten WLANs (höchste Priorität zuerst).
func Profiles(path string) ([]Profile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseProfiles(b)
}

// ParseProfiles wertet NetworkProfiles.xml aus.
func ParseProfiles(b []byte) ([]Profile, error) {
	var f struct {
		Profiles []struct {
			SSID          string `xml:"SSID,attr"`
			Security      string `xml:"security,attr"`
			Priority      int    `xml:"priority,attr"`
			LastConnected string `xml:"lastConnected,attr"`
		} `xml:"profile"`
	}
	if err := xml.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	list := make([]Profile, 0, len(f.Profiles))
	for _, p := range f.Profiles {
		if p.SSID != "" {
			list = append(list, Profile{p.SSID, p.Security, p.Priority, p.LastConnected})
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Priority > list[j].Priority })
	return list, nil
}

var profileElem = regexp.MustCompile(`(?s)[ \t]*<profile\b[^>]*/>[ \t]*\r?\n?`)

// RemoveProfile entfernt das Profil mit der SSID aus NetworkProfiles.xml. Alle anderen Bytes
// (insbesondere die verschlüsselten Passwörter der übrigen Profile) bleiben unverändert.
func RemoveProfile(b []byte, ssid string) ([]byte, error) {
	for _, loc := range profileElem.FindAllIndex(b, -1) {
		var p struct {
			SSID string `xml:"SSID,attr"`
		}
		if xml.Unmarshal(bytes.TrimSpace(b[loc[0]:loc[1]]), &p) != nil || p.SSID != ssid {
			continue
		}
		out := append(append([]byte{}, b[:loc[0]]...), b[loc[1]:]...)
		if _, err := ParseProfiles(out); err != nil {
			return nil, err
		}
		return out, nil
	}
	return nil, errors.New("WLAN nicht gespeichert")
}
