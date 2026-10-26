// Package wifi sucht WLANs mit iw. Die Bose-Firmware verweigert den Scan bei gestecktem
// LAN-Kabel (error="ethernetConnected") und schaltet wlan0 dann ab; wir schalten wlan0
// für den Scan kurz ein und danach wieder in den vorherigen Zustand.
package wifi

import (
	"bufio"
	"bytes"
	"context"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Network ist ein gefundenes WLAN.
type Network struct {
	SSID     string `json:"ssid"`
	Signal   int    `json:"signal"` // dBm
	Security string `json:"security"`
}

// Scanner führt Scans seriell aus.
type Scanner struct {
	IP, IW string
	mu     sync.Mutex
	last   []Network
	at     time.Time
}

// Scan liefert die WLANs (höchstens alle 10 s ein neuer Scan).
func (s *Scanner) Scan(ctx context.Context) ([]Network, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.at) < 10*time.Second && s.last != nil {
		return s.last, nil
	}
	link, _ := exec.CommandContext(ctx, s.IP, "link", "show", "wlan0").Output()
	wasUp := bytes.Contains(link, []byte("<BROADCAST,MULTICAST,UP")) || bytes.Contains(link, []byte(",UP,")) || bytes.Contains(link, []byte(",UP>"))
	if !wasUp {
		_ = exec.CommandContext(ctx, s.IP, "link", "set", "wlan0", "up").Run()
		defer exec.Command(s.IP, "link", "set", "wlan0", "down").Run()
		time.Sleep(time.Second)
	}
	sctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(sctx, s.IW, "dev", "wlan0", "scan").Output()
	if err != nil {
		return nil, err
	}
	s.last = Parse(out)
	s.at = time.Now()
	return s.last, nil
}

// Parse wertet die Ausgabe von "iw dev wlan0 scan" aus (stärkstes Signal je SSID).
func Parse(out []byte) []Network {
	best := map[string]Network{}
	var cur *Network
	privacy := false
	flush := func() {
		if cur != nil && cur.SSID != "" {
			if cur.Security == "" {
				if privacy {
					cur.Security = "wep"
				} else {
					cur.Security = "none"
				}
			}
			if b, ok := best[cur.SSID]; !ok || cur.Signal > b.Signal {
				best[cur.SSID] = *cur
			}
		}
	}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "BSS "):
			flush()
			cur = &Network{Signal: -100}
			privacy = false
		case cur == nil:
		case strings.HasPrefix(t, "signal:"):
			f := strings.Fields(t)
			if len(f) >= 2 {
				if v, err := strconv.ParseFloat(f[1], 64); err == nil {
					cur.Signal = int(v)
				}
			}
		case strings.HasPrefix(t, "SSID:"):
			cur.SSID = unescape(strings.TrimSpace(strings.TrimPrefix(t, "SSID:")))
		case strings.HasPrefix(t, "RSN:"), strings.HasPrefix(t, "WPA:"):
			cur.Security = "wpa_or_wpa2"
		case strings.HasPrefix(t, "capability:") && strings.Contains(t, "Privacy"):
			privacy = true
		}
	}
	flush()
	list := make([]Network, 0, len(best))
	for _, n := range best {
		list = append(list, n)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Signal > list[j].Signal })
	return list
}

// unescape wandelt iw-Escapes (\xNN) zurück.
func unescape(s string) string {
	if !strings.Contains(s, `\x`) {
		return s
	}
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && s[i+1] == 'x' {
			if v, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
				b = append(b, byte(v))
				i += 3
				continue
			}
		}
		b = append(b, s[i])
	}
	return string(b)
}
