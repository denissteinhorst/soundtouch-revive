package auth

import (
	"strings"
	"testing"
	"time"
)

func TestSHA512CryptSpecVectors(t *testing.T) {
	// Testvektoren aus https://www.akkadia.org/drepper/SHA-crypt.txt
	cases := []struct {
		salt   string
		rounds int
		pw     string
		want   string
	}{
		{"saltstring", 0, "Hello world!", "$6$saltstring$svn8UoSVapNtMuq1ukKS4tPQd8iKwSMHWjl/O817G3uBnIFNjnQJuesI68u4OTLiBFdcbYEdFCoEOfaS35inz1"},
		{"saltstringsaltstring", 10000, "Hello world!", "$6$rounds=10000$saltstringsaltst$OW1/O6BYHV6BcXZu8QVeXbDWra3Oeqh0sbHbbMCVNSnCM/UrjmM0Dp8vOuZeHBy/YTBmSK6H9qs/y3RnOaw5v."},
		{"toolongsaltstring", 5000, "This is just a test", "$6$rounds=5000$toolongsaltstrin$lQ8jolhgVRVhY4b5pZKaysCLi0QBxGoNeKQzQ3glMhwllF7oGDZxUhx1yxdYcz/e1JSbq3y6JMxxl8audkUEm0"},
		{"roundstoolow", 10, "the minimum number is still observed", "$6$rounds=1000$roundstoolow$kUMsbe306n21p9R.FRkW3IGn.S9NPN0x50YhH1xhLsPuWGsUSklZt58jaTfF4ZEQpyUNGc0dqbpBYYBaHHrsX."},
		// Gegenprobe mit BusyBox cryptpw auf dem Gerät: echo -n test | cryptpw -m sha512 -S abcdefgh
		{"abcdefgh", 0, "test", "$6$abcdefgh$3rj1vTLX64btReFsM4MQ22otcD40l7vbtw7qCyr0dxc4kxNmgx53xVM8gWiLYbCqTHTbXFaVFU7ZT28pnvdyu0"},
	}
	for _, c := range cases {
		if got := SHA512Crypt(c.pw, c.salt, c.rounds); got != c.want {
			t.Errorf("SHA512Crypt(%q,%q,%d)\n got %s\nwant %s", c.pw, c.salt, c.rounds, got, c.want)
		}
	}
}

func TestGenerateFormatAndDistribution(t *testing.T) {
	counts := map[byte]int{}
	const n = 3000
	for i := 0; i < n; i++ {
		pw, err := Generate()
		if err != nil {
			t.Fatal(err)
		}
		if !FormatRe.MatchString(pw) {
			t.Fatalf("Format falsch: %q", pw)
		}
		for j := 0; j < len(pw); j++ {
			if pw[j] != '-' {
				if !strings.ContainsRune(Alphabet, rune(pw[j])) {
					t.Fatalf("Zeichen außerhalb des Alphabets: %q", pw)
				}
				counts[pw[j]]++
			}
		}
	}
	// grober Chi-Quadrat-Test: 56 Freiheitsgrade, Grenze großzügig (p << 0.001)
	exp := float64(n*14) / float64(len(Alphabet))
	chi := 0.0
	for i := 0; i < len(Alphabet); i++ {
		d := float64(counts[Alphabet[i]]) - exp
		chi += d * d / exp
	}
	if chi > 110 {
		t.Errorf("Verteilung auffällig: chi²=%.1f", chi)
	}
}

func TestRecordVerify(t *testing.T) {
	r, err := NewRecord("AbCde-FgHj-KmNpQ", MinIter)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Verify("AbCde-FgHj-KmNpQ") {
		t.Error("richtiges Passwort abgelehnt")
	}
	for _, bad := range []string{"", "AbCde-FgHj-KmNpq", "AbCde-FgHj-KmNpQ ", "x"} {
		if r.Verify(bad) {
			t.Errorf("falsches Passwort %q akzeptiert", bad)
		}
	}
	r2 := r
	r2.Iter = 10
	if r2.Verify("AbCde-FgHj-KmNpQ") {
		t.Error("zu kleine Iterationszahl akzeptiert")
	}
}

func TestSessions(t *testing.T) {
	s := NewSessions()
	now := time.Unix(1000, 0)
	s.now = func() time.Time { return now }
	a := s.Create()
	if s.Get(a.ID) == nil {
		t.Fatal("neue Sitzung nicht gefunden")
	}
	if s.Get("falsch") != nil || s.Get("") != nil {
		t.Fatal("unbekannte Sitzung gefunden")
	}
	now = now.Add(14 * time.Minute)
	if s.Get(a.ID) == nil {
		t.Fatal("Sitzung zu früh abgelaufen")
	}
	now = now.Add(16 * time.Minute)
	if s.Get(a.ID) != nil {
		t.Fatal("Leerlauf-Timeout greift nicht")
	}
	b := s.Create()
	for i := 0; i < 8*4; i++ { // regelmäßig benutzt, aber absolut > 8 h
		now = now.Add(15 * time.Minute)
		s.Get(b.ID)
	}
	now = now.Add(time.Minute)
	if s.Get(b.ID) != nil {
		t.Fatal("absolutes Timeout greift nicht")
	}
	c := s.Create()
	s.Delete(c.ID)
	if s.Get(c.ID) != nil {
		t.Fatal("Logout wirkt nicht")
	}
	for i := 0; i < 7; i++ {
		s.Create()
	}
	if len(s.m) > s.Max {
		t.Fatalf("mehr als %d Sitzungen", s.Max)
	}
	if TokenEqual("", "") || TokenEqual("a", "b") || !TokenEqual("abc", "abc") {
		t.Fatal("TokenEqual falsch")
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter()
	now := time.Unix(1000, 0)
	l.now = func() time.Time { return now }
	for i := 0; i < 4; i++ {
		l.Fail("1.2.3.4")
	}
	if b, _ := l.Blocked("1.2.3.4"); b {
		t.Fatal("nach 4 Fehlern schon gesperrt")
	}
	l.Fail("1.2.3.4")
	if b, d := l.Blocked("1.2.3.4"); !b || d != 15*time.Minute {
		t.Fatalf("nach 5 Fehlern nicht 15 min gesperrt: %v %v", b, d)
	}
	if b, _ := l.Blocked("5.6.7.8"); b {
		t.Fatal("andere IP gesperrt")
	}
	now = now.Add(16 * time.Minute)
	if b, _ := l.Blocked("1.2.3.4"); b {
		t.Fatal("Sperre nicht abgelaufen")
	}
	for i := 0; i < 5; i++ {
		l.Fail("1.2.3.4")
	}
	if _, d := l.Blocked("1.2.3.4"); d != 30*time.Minute {
		t.Fatalf("Eskalation falsch: %v", d)
	}
	// global: 20 Fehler von verschiedenen IPs
	l2 := NewLimiter()
	l2.now = l.now
	for i := 0; i < 20; i++ {
		l2.Fail(string(rune('a' + i)))
	}
	if b, _ := l2.Blocked("neu"); !b {
		t.Fatal("globale Sperre greift nicht")
	}
}

func TestCalibrateBounds(t *testing.T) {
	n := Calibrate(10 * time.Millisecond)
	if n < MinIter || n > MaxIter {
		t.Fatalf("Calibrate außerhalb der Grenzen: %d", n)
	}
}
