// Package bmx emuliert den Teil der Bose-BMX-Cloud, den der Lautsprecher für
// LOCAL_INTERNET_RADIO-Presets braucht: Registry, Orion-Token und Orion-Station.
// Formate nach gesellix/Bose-SoundTouch (pkg/service/handlers/static/bmx_services.json,
// pkg/service/bmx/bmx.go).
package bmx

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// OrionPath ist der Pfad des Orion-Adapters unterhalb der BMX-Basis-URL.
const OrionPath = "/core02/svc-bmx-adapter-orion/prod/orion"

// Station ist der Inhalt des data-Parameters einer Orion-Station-Location.
type Station struct {
	Name      string `json:"name"`
	ImageURL  string `json:"imageUrl"`
	StreamURL string `json:"streamUrl"`
}

// Location baut die relative Orion-Location ("/station?data=…") für ein Preset.
func Location(s Station) string {
	b, _ := json.Marshal(s)
	return "/station?data=" + url.QueryEscape(base64.StdEncoding.EncodeToString(b))
}

// DecodeStation decodiert den data-Parameter (Standard- oder URL-Base64, mit oder ohne Padding).
func DecodeStation(data string) (Station, error) {
	var s Station
	data = strings.TrimSpace(data)
	if data == "" {
		return s, errors.New("data fehlt")
	}
	var raw []byte
	var err error
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
		if raw, err = enc.DecodeString(data); err == nil {
			break
		}
	}
	if err != nil {
		return s, errors.New("data ist kein Base64")
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, errors.New("data ist kein gültiges JSON")
	}
	if s.StreamURL == "" {
		return s, errors.New("streamUrl fehlt")
	}
	return s, nil
}

type stream struct {
	HasPlaylist bool   `json:"hasPlaylist"`
	IsRealtime  bool   `json:"isRealtime"`
	StreamURL   string `json:"streamUrl"`
}

type audio struct {
	HasPlaylist bool     `json:"hasPlaylist"`
	IsRealtime  bool     `json:"isRealtime"`
	MaxTimeout  int      `json:"maxTimeout"`
	StreamURL   string   `json:"streamUrl"`
	Streams     []stream `json:"streams"`
}

// Playback ist die Antwort auf GET …/orion/station.
type Playback struct {
	Audio      audio  `json:"audio"`
	ImageURL   string `json:"imageUrl"`
	IsFavorite bool   `json:"isFavorite"`
	Name       string `json:"name"`
	StreamType string `json:"streamType"`
}

// NewPlayback liefert die Playback-Antwort für eine Stream-URL.
func NewPlayback(name, streamURL string) Playback {
	return Playback{
		Audio: audio{
			HasPlaylist: false,
			IsRealtime:  true,
			MaxTimeout:  60,
			StreamURL:   streamURL,
			Streams:     []stream{{HasPlaylist: false, IsRealtime: true, StreamURL: streamURL}},
		},
		Name:       name,
		StreamType: "liveRadio",
	}
}

// service beschreibt den LOCAL_INTERNET_RADIO-Eintrag der Registry.
func service(base string) map[string]any {
	return map[string]any{
		"_links": map[string]any{
			"bmx_token": map[string]string{"href": "/token"},
			"self":      map[string]string{"href": "/"},
		},
		"askAdapter": false,
		"assets": map[string]any{
			"color":       "#000000",
			"description": "Eigene Radiosender (soundtouch-revive).",
			"icons":       map[string]string{},
			"name":        "Custom Stations",
		},
		"authenticationModel": map[string]any{
			"anonymousAccount": map[string]bool{"autoCreate": true, "enabled": true},
		},
		"baseUrl":     base + OrionPath,
		"id":          map[string]any{"name": "LOCAL_INTERNET_RADIO", "value": 11},
		"streamTypes": []string{"liveRadio"},
	}
}

// Registry liefert die BMX-Registry mit nur dem Orion-Dienst.
func Registry(base string) map[string]any {
	return map[string]any{
		"_links":        map[string]any{"bmx_services_availability": map[string]string{"href": "../servicesAvailability"}},
		"askAgainAfter": 1230482,
		"bmx_services":  []any{service(base)},
	}
}

// Service liefert den Deskriptor des Orion-Dienstes (GET …/orion).
func Service(base string) map[string]any { return service(base) }

// Token liefert eine anonyme Orion-Token-Antwort.
func Token() map[string]any {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	t := hex.EncodeToString(b)
	return map[string]any{
		"_embedded":     map[string]any{"bmx_account": map[string]string{"displayName": "", "username": ""}},
		"access_token":  t,
		"refresh_token": t,
	}
}

// WriteJSON schreibt v als JSON.
func WriteJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
