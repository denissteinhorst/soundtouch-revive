// Package bose spricht mit der lokalen SoundTouch-Web-API (127.0.0.1:8090).
// XML wird ausschließlich über encoding/xml erzeugt und gelesen.
package bose

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Client für die Web-API.
type Client struct {
	Base string
	HTTP *http.Client
}

// New liefert einen Client für base (z. B. "http://127.0.0.1:8090").
func New(base string) *Client {
	return &Client{Base: base, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// ContentItem wie in /presets und /storePreset.
type ContentItem struct {
	Source        string `xml:"source,attr"`
	Type          string `xml:"type,attr,omitempty"`
	Location      string `xml:"location,attr,omitempty"`
	SourceAccount string `xml:"sourceAccount,attr"`
	IsPresetable  string `xml:"isPresetable,attr,omitempty"`
	ItemName      string `xml:"itemName"`
}

// Preset wie in /presets.
type Preset struct {
	XMLName     xml.Name    `xml:"preset"`
	ID          int         `xml:"id,attr"`
	ContentItem ContentItem `xml:"ContentItem"`
}

type presets struct {
	Presets []Preset `xml:"preset"`
}

type apiErrors struct {
	XMLName xml.Name `xml:"errors"`
	Errors  []struct {
		Value string `xml:"value,attr"`
		Name  string `xml:"name,attr"`
		Text  string `xml:",chardata"`
	} `xml:"error"`
}

// APIError ist eine Fehlerantwort der Firmware (ohne den ancillary-Teil, der SSIDs enthält).
type APIError struct {
	Value, Name, Text string
}

func (e *APIError) Error() string { return fmt.Sprintf("%s (%s): %s", e.Name, e.Value, e.Text) }

func (c *Client) do(ctx context.Context, method, path string, body []byte, timeout time.Duration) ([]byte, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, rd)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/xml")
	}
	hc := *c.HTTP
	hc.Timeout = 0 // Timeout über ctx
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if bytes.Contains(b, []byte("<errors")) {
		var e apiErrors
		if xml.Unmarshal(b, &e) == nil && len(e.Errors) > 0 {
			return nil, &APIError{e.Errors[0].Value, e.Errors[0].Name, strings.TrimSpace(e.Errors[0].Text)}
		}
		return nil, errors.New("Fehlerantwort der Firmware")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return b, nil
}

// Ping prüft, ob die API antwortet.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.do(ctx, http.MethodGet, "/info", nil, 5*time.Second)
	return err
}

// Presets liest die aktuellen Presets.
func (c *Client) Presets(ctx context.Context) (map[int]Preset, error) {
	b, err := c.do(ctx, http.MethodGet, "/presets", nil, 10*time.Second)
	if err != nil {
		return nil, err
	}
	var p presets
	if err := xml.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	m := map[int]Preset{}
	for _, x := range p.Presets {
		m[x.ID] = x
	}
	return m, nil
}

// StorePreset speichert ein Preset und prüft, ob es in der Antwort enthalten ist.
func (c *Client) StorePreset(ctx context.Context, p Preset) error {
	body, err := xml.Marshal(p)
	if err != nil {
		return err
	}
	b, err := c.do(ctx, http.MethodPost, "/storePreset", body, 15*time.Second)
	if err != nil {
		return err
	}
	var got presets
	if err := xml.Unmarshal(b, &got); err != nil {
		return err
	}
	for _, x := range got.Presets {
		if x.ID == p.ID && x.ContentItem.Location == p.ContentItem.Location && x.ContentItem.ItemName == p.ContentItem.ItemName {
			return nil
		}
	}
	return errors.New("Preset nicht in der Antwort enthalten")
}

// Interface aus /networkInfo.
type Interface struct {
	Type      string `xml:"type,attr" json:"type"`
	Name      string `xml:"name,attr" json:"name"`
	IPAddress string `xml:"ipAddress,attr" json:"ip"`
	SSID      string `xml:"ssid,attr" json:"ssid"`
	State     string `xml:"state,attr" json:"state"`
	Signal    string `xml:"signal,attr" json:"signal"`
}

type networkInfo struct {
	ProfileCount string      `xml:"wifiProfileCount,attr"`
	Interfaces   []Interface `xml:"interfaces>interface"`
}

// NetworkInfo liest den Netzwerkstatus.
func (c *Client) NetworkInfo(ctx context.Context) ([]Interface, int, error) {
	b, err := c.do(ctx, http.MethodGet, "/networkInfo", nil, 10*time.Second)
	if err != nil {
		return nil, 0, err
	}
	var n networkInfo
	if err := xml.Unmarshal(b, &n); err != nil {
		return nil, 0, err
	}
	cnt, _ := strconv.Atoi(n.ProfileCount)
	return n.Interfaces, cnt, nil
}

type addProfile struct {
	XMLName xml.Name `xml:"AddWirelessProfile"`
	Timeout int      `xml:"timeout,attr"`
	Profile struct {
		SSID         string `xml:"ssid,attr"`
		Password     string `xml:"password,attr"`
		SecurityType string `xml:"securityType,attr"`
	} `xml:"profile"`
}

// AddWirelessProfile lässt die Firmware ein WLAN-Profil verbinden und testen (auch bei gestecktem LAN).
// Erfolg: Profil gespeichert. Fehler: *APIError mit Grund (z. B. SSID_NOT_FOUND, AUTHENTICATION_FAILED).
func (c *Client) AddWirelessProfile(ctx context.Context, ssid, password, security string) error {
	var a addProfile
	a.Timeout = 30
	a.Profile.SSID, a.Profile.Password, a.Profile.SecurityType = ssid, password, security
	body, err := xml.Marshal(a)
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodPost, "/addWirelessProfile", body, 75*time.Second)
	return err
}

// WifiReason übersetzt Fehlergründe der Firmware ins Deutsche.
func WifiReason(err error) string {
	var ae *APIError
	if !errors.As(err, &ae) {
		return "Keine Antwort von der Firmware: " + err.Error()
	}
	switch {
	case strings.Contains(ae.Text, "ETHERNET_PLUGGED_IN"):
		return "Die Firmware hat das Profil nicht gespeichert, weil LAN aktiv war. Bitte erneut versuchen."
	case strings.Contains(ae.Text, "SSID_NOT_FOUND"):
		return "Das WLAN wurde nicht gefunden (außer Reichweite oder falscher Name)."
	case strings.Contains(ae.Text, "AUTHENTICATION_FAILED"), strings.Contains(ae.Text, "INCORRECT_SECURITY"):
		return "Anmeldung fehlgeschlagen – Passwort oder Sicherheitstyp falsch."
	case strings.Contains(ae.Text, "AUTHENTICATION_TIMEOUT"):
		return "Zeitüberschreitung bei der Anmeldung am WLAN."
	case strings.Contains(ae.Text, "INVALID_IP"), strings.Contains(ae.Text, "DHCP"), strings.Contains(ae.Text, "NO_IP_ADDRESS"):
		return "Keine IP-Adresse vom WLAN erhalten. Das Gerät unterstützt nur 2,4 GHz – bei Handy-Hotspots „Kompatibilität maximieren“ bzw. 2,4 GHz einschalten und die Hotspot-Einstellungen während des Tests geöffnet lassen."
	case strings.Contains(ae.Text, "ALREADY_PROCESSING"):
		return "Es läuft bereits ein Verbindungstest. Bitte kurz warten."
	}
	return "Die Verbindung ist fehlgeschlagen (" + ae.Text + ")."
}

// ClockConfig ist die Uhr-Einstellung (/clockDisplay).
type ClockConfig struct {
	XMLName xml.Name `xml:"clockDisplay"`
	Config  struct {
		TimezoneInfo     string `xml:"timezoneInfo,attr"`
		UserEnable       string `xml:"userEnable,attr"`
		TimeFormat       string `xml:"timeFormat,attr"`
		UserOffsetMinute string `xml:"userOffsetMinute,attr"`
		BrightnessLevel  string `xml:"brightnessLevel,attr"`
		UserUtcTime      string `xml:"userUtcTime,attr"`
	} `xml:"clockConfig"`
}

// ClockDisplay liest die Uhr-Einstellung.
func (c *Client) ClockDisplay(ctx context.Context) (ClockConfig, error) {
	var cc ClockConfig
	b, err := c.do(ctx, http.MethodGet, "/clockDisplay", nil, 10*time.Second)
	if err != nil {
		return cc, err
	}
	err = xml.Unmarshal(b, &cc)
	return cc, err
}

// SetClockEnabled schaltet die Standby-Uhr der Firmware ein oder aus (übrige Werte bleiben).
func (c *Client) SetClockEnabled(ctx context.Context, on bool) error {
	cc, err := c.ClockDisplay(ctx)
	if err != nil {
		return err
	}
	cc.Config.UserEnable = strconv.FormatBool(on)
	body, err := xml.Marshal(cc)
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodPost, "/clockDisplay", body, 10*time.Second)
	return err
}

// Standby meldet, ob das Gerät im Standby ist.
func (c *Client) Standby(ctx context.Context) (bool, error) {
	b, err := c.do(ctx, http.MethodGet, "/now_playing", nil, 5*time.Second)
	if err != nil {
		return false, err
	}
	return bytes.Contains(b, []byte(`source="STANDBY"`)), nil
}

// NowPlaying ist der Auszug aus /now_playing, den die Senderanzeige braucht.
type NowPlaying struct {
	Source      string `xml:"source,attr"`
	Track       string `xml:"track"`
	Artist      string `xml:"artist"`
	StationName string `xml:"stationName"`
	PlayStatus  string `xml:"playStatus"`
}

// NowPlaying liest den Wiedergabezustand.
func (c *Client) NowPlaying(ctx context.Context) (NowPlaying, error) {
	var np NowPlaying
	b, err := c.do(ctx, http.MethodGet, "/now_playing", nil, 5*time.Second)
	if err != nil {
		return np, err
	}
	err = xml.Unmarshal(b, &np)
	return np, err
}

// Volume ist die Lautstärke (0–100) und der Stummzustand.
type Volume struct {
	Actual int  `xml:"actualvolume"`
	Mute   bool `xml:"muteenabled"`
}

// Volume liest die Lautstärke.
func (c *Client) Volume(ctx context.Context) (Volume, error) {
	var v Volume
	b, err := c.do(ctx, http.MethodGet, "/volume", nil, 3*time.Second)
	if err != nil {
		return v, err
	}
	err = xml.Unmarshal(b, &v)
	return v, err
}

// Select spielt einen ContentItem ab (POST /select).
func (c *Client) Select(ctx context.Context, ci ContentItem) error {
	body, err := xml.Marshal(struct {
		XMLName xml.Name `xml:"ContentItem"`
		ContentItem
	}{ContentItem: ci})
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodPost, "/select", body, 15*time.Second)
	return err
}

// SetVolume setzt die Lautstärke (0–100).
func (c *Client) SetVolume(ctx context.Context, v int) error {
	if v < 0 || v > 100 {
		return fmt.Errorf("Lautstärke %d außerhalb 0–100", v)
	}
	_, err := c.do(ctx, http.MethodPost, "/volume", []byte("<volume>"+strconv.Itoa(v)+"</volume>"), 5*time.Second)
	return err
}

// Key drückt eine Taste (POST /key, press und release), z. B. "POWER".
func (c *Client) Key(ctx context.Context, name string) error {
	for _, st := range []string{"press", "release"} {
		body, err := xml.Marshal(struct {
			XMLName xml.Name `xml:"key"`
			State   string   `xml:"state,attr"`
			Sender  string   `xml:"sender,attr"`
			Name    string   `xml:",chardata"`
		}{State: st, Sender: "Gabbo", Name: name})
		if err != nil {
			return err
		}
		if _, err := c.do(ctx, http.MethodPost, "/key", body, 5*time.Second); err != nil {
			return err
		}
	}
	return nil
}

// Idle meldet, ob nichts abgespielt wird: Standby oder eingeschaltet ohne Quelle (INVALID_SOURCE,
// so steht der SoundTouch 10 z. B. nach dem Verbinden mit einem WLAN da).
func (c *Client) Idle(ctx context.Context) (bool, error) {
	b, err := c.do(ctx, http.MethodGet, "/now_playing", nil, 5*time.Second)
	if err != nil {
		return false, err
	}
	return bytes.Contains(b, []byte(`source="STANDBY"`)) || bytes.Contains(b, []byte(`source="INVALID_SOURCE"`)), nil
}
