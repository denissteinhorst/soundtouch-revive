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
