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
