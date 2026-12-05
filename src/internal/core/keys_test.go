package core

import (
	"testing"
	"time"
)

func TestComboDetector(t *testing.T) {
	const (
		up     = "Oct 27 12:05:58 spotty local0.info BoseApp[1899]: [(002390):HSM:INFO]SysCtlr: HandleMessage(EVT_VOLUME_UP) >> Standby > StdOp > Top"
		down   = "Oct 27 12:05:58 spotty local0.info BoseApp[1899]: [(002390):HSM:INFO]SysCtlr: HandleMessage(EVT_VOLUME_DOWN) >> Standby > StdOp > Top"
		unh    = "Oct 27 12:05:58 spotty local0.info BoseApp[1899]: [(002390):SYSCTRL-TOP-STATE:INFO]HandleMessage :UnHandled Msg: EVT_VOLUME_DOWN"
		upOn   = "Oct 27 12:02:36 spotty local0.info BoseApp[1899]: [(002390):HSM:INFO]SysCtlr: HandleMessage(EVT_VOLUME_UP) >> On > StdOpOn"
		downOn = "Oct 27 12:02:36 spotty local0.info BoseApp[1899]: [(002390):HSM:INFO]SysCtlr: HandleMessage(EVT_VOLUME_DOWN) >> On > StdOpOn"
		ms     = time.Millisecond
	)
	t0 := time.Unix(1000, 0)
	cases := []struct {
		name  string
		lines []string
		gaps  []time.Duration // Abstand vor jeder Zeile
		want  bool
	}{
		{"Lauter dann Leiser", []string{up, unh, down}, []time.Duration{0, 5 * ms, 10 * ms}, true},
		{"Leiser dann Lauter", []string{down, up}, []time.Duration{0, 50 * ms}, true},
		{"zu langsam", []string{up, down}, []time.Duration{0, time.Second}, false},
		{"zweimal Lauter", []string{up, up}, []time.Duration{0, 10 * ms}, false},
		{"eingeschaltet", []string{upOn, downOn}, []time.Duration{0, 10 * ms}, false},
	}
	for _, c := range cases {
		var d comboDetector
		now, got := t0, false
		for i, l := range c.lines {
			now = now.Add(c.gaps[i])
			got = d.Feed(l, now) || got
		}
		if got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	// nach einer erkannten Kombination löst ein einzelnes weiteres Leiser nicht erneut aus
	var d comboDetector
	d.Feed(up, t0)
	d.Feed(down, t0.Add(10*ms))
	if d.Feed(down, t0.Add(20*ms)) {
		t.Error("Folge-Leiser löste erneut aus")
	}
}

// SoundTouch 10: Rhino setzt die Lautstärke über die Web-API (echte Zeilen vom 05.12.2026).
func TestComboDetectorST10(t *testing.T) {
	vol := func(v string) string {
		return "Jul  6 22:48:36 rhino local0.info WebServer[1718]: [(001875):WebServer:INFO]HandleMessage: prop=0 url=[volume] body=[<volume>" + v + "</volume>]"
	}
	const (
		rhino = "Jul  6 22:48:36 rhino local0.info Rhino[1713]: [(001878):RhinoGroupServiceTask:INFO]SendGroupUINotificationMsg: "
		req   = `Jul  6 22:48:30 rhino local0.info WebServer[1718]: [(001875):WebServer:INFO]CheckAndSendMsgToIPCClient: {REQ} <?xml version="1.0" encoding="UTF-8" ?><msg><header deviceID="" url="volume" method="POST"><request requestID="0" /></header><body><volume>39</volume>`
		ms    = time.Millisecond
	)
	t0 := time.Unix(1000, 0)
	cases := []struct {
		name  string
		start int // bekannte Lautstärke vorher (-1 = unbekannt)
		lines []string
		gaps  []time.Duration
		want  bool
	}{
		{"Lauter + Leiser (39, 38)", 38, []string{rhino, vol("39"), req, rhino, vol("38")}, []time.Duration{0, 5 * ms, 1 * ms, 100 * ms, 5 * ms}, true},
		{"Leiser + Lauter (37, 38)", 38, []string{vol("37"), vol("38")}, []time.Duration{0, 80 * ms}, true},
		{"einzeln Lauter, dann Leiser (4 s)", 38, []string{vol("39"), vol("38")}, []time.Duration{0, 4 * time.Second}, false},
		{"zweimal Lauter", 38, []string{vol("39"), vol("40")}, []time.Duration{0, 100 * ms}, false},
		{"Startwert unbekannt", -1, []string{vol("39"), vol("38")}, []time.Duration{0, 100 * ms}, false},
		{"gleicher Wert (Anschlag)", 100, []string{vol("100"), vol("100")}, []time.Duration{0, 100 * ms}, false},
		{"Anfrage-Zeile zählt nicht", 38, []string{req, vol("38")}, []time.Duration{0, 100 * ms}, false},
	}
	for _, c := range cases {
		var d comboDetector
		if c.start >= 0 {
			d.SetVolume(c.start)
		}
		now, got := t0, false
		for i, l := range c.lines {
			now = now.Add(c.gaps[i])
			got = d.Feed(l, now) || got
		}
		if got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	for _, l := range []string{vol("abc"), vol("101"), vol("-1"), vol("12345"), "url=[volume] body=[<volume>39</volume>]"} {
		if _, ok := volumeLine(l); ok {
			t.Errorf("volumeLine akzeptiert %q", l)
		}
	}
}
