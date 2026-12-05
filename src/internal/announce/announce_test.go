package announce

import (
	"strings"
	"testing"
	"time"
)

// silent liefert n stille MP3-Frames: MPEG-2 Layer III, 22050 Hz, mono, 32 kbit/s (je 104 Byte, 26,1 ms).
func silent(n int) []byte {
	f := make([]byte, 72*32000/22050) // 104
	copy(f, []byte{0xFF, 0xF3, 0x40, 0xC0})
	var b []byte
	for i := 0; i < n; i++ {
		b = append(b, f...)
	}
	return b
}

func testVoice(t *testing.T) *Voice {
	t.Helper()
	m := map[string][]byte{}
	for _, n := range Names {
		m[n] = silent(10)
	}
	v, err := New(m)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestParse(t *testing.T) {
	in, err := Parse(silent(100))
	if err != nil {
		t.Fatal(err)
	}
	if in.Frames != 100 || in.SampleRate != 22050 || in.Channels != 1 {
		t.Fatalf("Info falsch: %+v", in)
	}
	if want := 100 * 576 * time.Second / 22050; in.Duration != want {
		t.Fatalf("Dauer %v, erwartet %v", in.Duration, want)
	}
	for name, b := range map[string][]byte{
		"leer":           nil,
		"kein Frame":     []byte("hallo welt"),
		"abgeschnitten":  silent(3)[:250],
		"Müll dazwisch.": append(silent(2), 0, 0, 0, 0),
	} {
		if _, err := Parse(b); err == nil {
			t.Errorf("%s: kein Fehler", name)
		}
	}
}

func TestStripID3(t *testing.T) {
	tag := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x05"), "abcde"...)
	b := append(tag, silent(2)...)
	if _, err := Parse(StripID3(b)); err != nil {
		t.Fatal(err)
	}
}

func TestNewPrüftSchnipsel(t *testing.T) {
	m := map[string][]byte{}
	for _, n := range Names {
		m[n] = silent(2)
	}
	delete(m, "7")
	if _, err := New(m); err == nil || !strings.Contains(err.Error(), "7") {
		t.Fatalf("fehlender Schnipsel nicht erkannt: %v", err)
	}
	m["7"] = []byte{0xFF, 0xFB, 0x10, 0xC0} // MPEG-1, 44,1 kHz, aber abgeschnitten
	if _, err := New(m); err == nil {
		t.Fatal("kaputter Schnipsel nicht erkannt")
	}
}

func TestWords(t *testing.T) {
	w := strings.Join(Words("192.168.1.20", "1234-5678"), " ")
	for _, want := range []string{
		"adresse pause pause 1 pause 9 pause 2 pause punkt pause 1 pause 6 pause 8 pause punkt pause 1 pause punkt pause 2 pause 0 pause",
		"passwort pause pause 1 pause 2 pause 3 pause 4 pause pause pause pause 5 pause 6 pause 7 pause 8 pause",
		"noch-einmal",
	} {
		if !strings.Contains(w, want) {
			t.Errorf("Ansage enthält nicht %q:\n%s", want, w)
		}
	}
	if strings.Count(w, "passwort") != 2 || strings.Count(w, "adresse") != 2 {
		t.Errorf("Ansage nicht zweimal: %s", w)
	}
	if k := strings.Join(Words("", "1111-2222"), " "); !strings.Contains(k, "kein-wlan") || strings.Contains(k, "adresse") {
		t.Errorf("ohne WLAN falsch: %s", k)
	}
	// Unerwartete Zeichen werden nicht vorgelesen
	if x := Words("1.2<script>", "12-34"); strings.Contains(strings.Join(x, " "), "<") {
		t.Error("fremde Zeichen in der Ansage")
	}
}

func TestBuild(t *testing.T) {
	v := testVoice(t)
	b, d, err := v.Build("10.0.0.5", "1234-5678")
	if err != nil {
		t.Fatal(err)
	}
	n := len(Words("10.0.0.5", "1234-5678"))
	if len(b) != n*10*104 {
		t.Fatalf("Länge %d, erwartet %d", len(b), n*10*104)
	}
	if want := time.Duration(n*10*576) * time.Second / 22050; d != want {
		t.Fatalf("Dauer %v, erwartet %v", d, want)
	}
}

// TestEingebetteteSchnipsel prüft die Schnipsel im Repo (vollständig, gültig, Ansage unter 90 s).
func TestEingebetteteSchnipsel(t *testing.T) {
	v, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	_, d, err := v.Build("192.168.188.123", "8888-8888")
	if err != nil {
		t.Fatal(err)
	}
	if d < 10*time.Second || d > 90*time.Second {
		t.Fatalf("Ansage dauert %v", d)
	}
	t.Logf("längste Ansage: %v", d.Round(time.Second))
}
