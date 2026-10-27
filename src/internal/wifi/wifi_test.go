package wifi

import "testing"

const sample = `BSS aa:bb:cc:dd:ee:00(on wlan0)
	TSF: 3568216790427 usec (41d, 07:10:16)
	freq: 2447
	capability: ESS Privacy ShortSlotTime (0x0411)
	signal: -66.00 dBm
	SSID: Heimnetz
	RSN:	 * Version: 1
BSS aa:bb:cc:dd:ee:01(on wlan0)
	capability: ESS Privacy (0x0011)
	signal: -80.00 dBm
	SSID: Heimnetz
	RSN:	 * Version: 1
BSS aa:bb:cc:dd:ee:02(on wlan0)
	capability: ESS (0x0001)
	signal: -70.00 dBm
	SSID: Gast\x20WLAN
BSS aa:bb:cc:dd:ee:03(on wlan0)
	capability: ESS Privacy (0x0011)
	signal: -75.00 dBm
	SSID: Alt
BSS aa:bb:cc:dd:ee:04(on wlan0)
	signal: -50.00 dBm
	SSID:
`

func TestParse(t *testing.T) {
	got := Parse([]byte(sample))
	want := []Network{{"Heimnetz", -66, "wpa_or_wpa2"}, {"Gast WLAN", -70, "none"}, {"Alt", -75, "wep"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v want %+v", i, got[i], want[i])
		}
	}
}

func TestParseProfiles(t *testing.T) {
	b := []byte(`<?xml version="1.0" encoding="UTF-8" ?>
<WiFiProfiles>
    <profile SSID="Heimnetz" priority="0" security="wpa_or_wpa2" passphrase="geheim" wepKey="" encrypted="true" lastConnected="1700000000" />
    <profile SSID="Hotspot &amp; Co" priority="1" security="wpa_or_wpa2" passphrase="x" wepKey="" encrypted="true" lastConnected="0" />
    <profile SSID="" priority="2" security="none" />
</WiFiProfiles>`)
	got, err := ParseProfiles(b)
	if err != nil {
		t.Fatal(err)
	}
	want := []Profile{{"Hotspot & Co", "wpa_or_wpa2", 1, "0"}, {"Heimnetz", "wpa_or_wpa2", 0, "1700000000"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v want %+v", i, got[i], want[i])
		}
	}
}

func TestRemoveProfile(t *testing.T) {
	in := "<?xml version=\"1.0\" encoding=\"UTF-8\" ?>\n<WiFiProfiles>\n" +
		"    <profile SSID=\"A\" priority=\"0\" security=\"wpa_or_wpa2\" passphrase=\"enc1\" wepKey=\"\" encrypted=\"true\" lastConnected=\"1\" />\n" +
		"    <profile SSID=\"Hotspot &amp; Co\" priority=\"1\" security=\"wpa_or_wpa2\" passphrase=\"enc2\" wepKey=\"\" encrypted=\"true\" lastConnected=\"2\" />\n" +
		"    <profile SSID=\"AB\" priority=\"0\" security=\"none\" passphrase=\"\" wepKey=\"\" encrypted=\"true\" lastConnected=\"3\" />\n" +
		"</WiFiProfiles>\n"
	out, err := RemoveProfile([]byte(in), "Hotspot & Co")
	if err != nil {
		t.Fatal(err)
	}
	want := "<?xml version=\"1.0\" encoding=\"UTF-8\" ?>\n<WiFiProfiles>\n" +
		"    <profile SSID=\"A\" priority=\"0\" security=\"wpa_or_wpa2\" passphrase=\"enc1\" wepKey=\"\" encrypted=\"true\" lastConnected=\"1\" />\n" +
		"    <profile SSID=\"AB\" priority=\"0\" security=\"none\" passphrase=\"\" wepKey=\"\" encrypted=\"true\" lastConnected=\"3\" />\n" +
		"</WiFiProfiles>\n"
	if string(out) != want {
		t.Errorf("got\n%s", out)
	}
	if _, err := RemoveProfile([]byte(in), "Fehlt"); err == nil {
		t.Error("unbekannte SSID ohne Fehler")
	}
	// nur exakte Treffer: "A" entfernt nicht "AB"
	out, _ = RemoveProfile([]byte(want), "A")
	if p, _ := ParseProfiles(out); len(p) != 1 || p[0].SSID != "AB" {
		t.Errorf("got %+v", p)
	}
}
