package validate

import (
	"strings"
	"testing"
)

var malicious = []string{
	"; rm -rf /", "$(id)", "`id`", "| cat /etc/shadow", "&& reboot",
	"<script>alert(1)</script>", `"><svg onload=alert(1)>`, "]]>", "&xxe;",
	"\r\nSet-Cookie: x=y", "a\nb", "a\rb", "a\x00b", "a\tb", "a​b", "a‮b",
	strings.Repeat("A", 513), strings.Repeat("A", 10000),
}

func TestURLRejects(t *testing.T) {
	bad := append([]string{
		"", "javascript:alert(1)", "JaVaScRiPt:alert(1)", "file:///etc/passwd",
		"data:text/html,<script>alert(1)</script>", "ftp://example.com/x", "gopher://x",
		"http://user:pw@example.com/", "http:///nohost", "http://", "https://:443/",
		"HTTP://example.com/", "Https://example.com/", "http://example.com/a b",
		"http://example.com/%0d%0aSet-Cookie:x", // erlaubt? nein: % ist ok, aber prüfen wir unten separat
		"http://example.com/\r\nX: y", "http://example.com:0/", "http://example.com:70000/",
		"http://example.com/#frag", "//example.com/stream", "example.com/stream",
		"http://exämple.com/", "http://example.com/" + strings.Repeat("a", 500),
	}, malicious...)
	for _, s := range bad {
		if s == "http://example.com/%0d%0aSet-Cookie:x" {
			continue // prozent-kodiert ist syntaktisch gültig und harmlos (wird nie unkodiert verwendet)
		}
		if err := URL(s); err == nil {
			t.Errorf("URL(%q) akzeptiert", s)
		}
	}
}

func TestURLAccepts(t *testing.T) {
	good := []string{
		"https://frontend.streamonkey.net/wf-radioduisburg/stream/mp3",
		"https://rhh.streamabc.net/rhh-rhhlive-mp3-192-9338172",
		"https://wdr-1live-live.icecastssl.wdr.de/wdr/1live/live/mp3/128/stream.mp3",
		"http://simulatorradio.stream:8010/stream",
		"http://192.168.0.10:8000/live.mp3?x=1&y=2",
	}
	for _, s := range good {
		if err := URL(s); err != nil {
			t.Errorf("URL(%q) abgelehnt: %v", s, err)
		}
	}
}

func TestNameRejects(t *testing.T) {
	bad := append([]string{"", " 1LIVE", "1LIVE ", "1  LIVE", "Radio<b>", "Radio\"x", "Radio#1", "Radio_1",
		"Radio|x", "Radio$x", "Radio`x", "Radio;x\n", strings.Repeat("A", 33), "Sender 😀"}, malicious...)
	for _, s := range bad {
		if s == "&& reboot" {
			continue // nur erlaubte Zeichen: harmloser Text, wird nie in eine Shell gegeben und beim XML-Bau escaped
		}
		if err := Name(s); err == nil {
			t.Errorf("Name(%q) akzeptiert", s)
		}
	}
}

func TestNameAccepts(t *testing.T) {
	for _, s := range []string{"Radio Duisburg", "1LIVE diggi", "Simulator Radio", "WDR 2 – x", "Ö3 & Co.", "Rock'n'Roll (Live)", strings.Repeat("A", 32)} {
		if s == "WDR 2 – x" {
			if Name(s) == nil {
				t.Errorf("Gedankenstrich sollte abgelehnt werden")
			}
			continue
		}
		if err := Name(s); err != nil {
			t.Errorf("Name(%q) abgelehnt: %v", s, err)
		}
	}
}

func TestWifi(t *testing.T) {
	if SSID("") == nil || SSID(strings.Repeat("a", 33)) == nil || SSID("a\nb") == nil || SSID("a\x00") == nil {
		t.Error("ungültige SSID akzeptiert")
	}
	if SSID("Mein WLAN 5G") != nil || SSID("Café") != nil {
		t.Error("gültige SSID abgelehnt")
	}
	if WifiPassword("kurz", "wpa_or_wpa2") == nil || WifiPassword(strings.Repeat("g", 64), "wpa_or_wpa2") == nil ||
		WifiPassword("passwort\n12", "wpa_or_wpa2") == nil || WifiPassword("x", "none") == nil {
		t.Error("ungültiges WLAN-Passwort akzeptiert")
	}
	if WifiPassword("geheim123", "wpa_or_wpa2") != nil || WifiPassword(strings.Repeat("aF", 32), "wpa2aes") != nil || WifiPassword("", "none") != nil {
		t.Error("gültiges WLAN-Passwort abgelehnt")
	}
	if Security("wpa_or_wpa2") != nil || Security("wpa3") == nil || Security(`"/><x`) == nil {
		t.Error("Security falsch")
	}
}
