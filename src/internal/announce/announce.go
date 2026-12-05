// Package announce setzt die Sprachansage für Geräte ohne Display (SoundTouch 10) zusammen:
// Adresse der Weboberfläche und Sitzungspasswort, langsam und zweimal.
//
// Auf dem Gerät läuft keine Sprachsynthese. Die Schnipsel (Ziffern, „Punkt“, „Adresse“ …) sind
// fertige MP3-Dateien im Repo (clips/, erzeugt mit scripts/sprachschnipsel.sh). MP3 besteht aus
// unabhängigen Frames, deshalb ergibt das Aneinanderhängen gleich kodierter Schnipsel wieder eine
// gültige MP3-Datei. strev core spielt sie wie einen Sender ab.
package announce

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"
)

//go:embed clips/*.mp3
var clipsFS embed.FS

// Names sind alle Schnipsel, die eine Ansage braucht.
var Names = []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9",
	"punkt", "adresse", "passwort", "kein-wlan", "noch-einmal", "pause"}

// Voice hält die Schnipsel im Speicher (zusammen etwa 100 KB).
type Voice struct {
	clips map[string][]byte
}

// Load lädt die eingebetteten Schnipsel und prüft, ob alle vorhanden und gleich kodiert sind.
func Load() (*Voice, error) {
	m := map[string][]byte{}
	for _, n := range Names {
		b, err := clipsFS.ReadFile(path.Join("clips", n+".mp3"))
		if err != nil {
			return nil, fmt.Errorf("Schnipsel %s: %w", n, err)
		}
		m[n] = b
	}
	return New(m)
}

// New prüft die Schnipsel (alle vorhanden, gültiges MP3, gleiche Abtastrate und Kanalzahl).
func New(clips map[string][]byte) (*Voice, error) {
	var ref *Info
	out := map[string][]byte{}
	for _, n := range Names {
		b, ok := clips[n]
		if !ok {
			return nil, fmt.Errorf("Schnipsel %s fehlt", n)
		}
		b = StripID3(b)
		in, err := Parse(b)
		if err != nil {
			return nil, fmt.Errorf("Schnipsel %s: %w", n, err)
		}
		if ref == nil {
			ref = &in
		} else if in.SampleRate != ref.SampleRate || in.Channels != ref.Channels {
			return nil, fmt.Errorf("Schnipsel %s: %d Hz/%d Kanäle statt %d Hz/%d", n, in.SampleRate, in.Channels, ref.SampleRate, ref.Channels)
		}
		out[n] = b
	}
	return &Voice{clips: out}, nil
}

// Words liefert die Folge der Schnipsel für eine Ansage. ip leer = kein WLAN verbunden.
// Zwischen den Ziffern liegt eine kurze Pause, zwischen den Blöcken eine längere.
func Words(ip, pw string) []string {
	var w []string
	pause := func(n int) {
		for i := 0; i < n; i++ {
			w = append(w, "pause")
		}
	}
	digits := func(s string, sep rune, sepWord string, sepPause int) {
		for _, r := range s {
			switch {
			case r >= '0' && r <= '9':
				w = append(w, string(r))
				pause(1)
			case r == sep:
				if sepWord != "" {
					w = append(w, sepWord)
				}
				pause(sepPause)
			}
		}
	}
	block := func() {
		if ip == "" {
			w = append(w, "kein-wlan")
			pause(3)
		} else {
			w = append(w, "adresse")
			pause(2)
			digits(ip, '.', "punkt", 1)
			pause(3)
		}
		w = append(w, "passwort")
		pause(2)
		digits(pw, '-', "", 3)
		pause(4)
	}
	pause(3) // Vorlauf: den Anfang eines Streams verschluckt die Wiedergabe gern
	block()
	w = append(w, "noch-einmal")
	pause(2)
	block()
	return w
}

// Build setzt die Ansage zusammen und liefert sie samt Dauer.
func (v *Voice) Build(ip, pw string) ([]byte, time.Duration, error) {
	var buf bytes.Buffer
	for _, n := range Words(ip, pw) {
		b, ok := v.clips[n]
		if !ok {
			return nil, 0, fmt.Errorf("Schnipsel %s fehlt", n)
		}
		buf.Write(b)
	}
	in, err := Parse(buf.Bytes())
	if err != nil {
		return nil, 0, err
	}
	return buf.Bytes(), in.Duration, nil
}

// Info beschreibt eine MP3-Datei.
type Info struct {
	Frames     int
	SampleRate int
	Channels   int
	Duration   time.Duration
}

var (
	// Bitraten (kbit/s) für Layer III: [MPEG-1][index], [MPEG-2/2.5][index]
	bitrates = [2][16]int{
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},
	}
	sampleRates = map[int][3]int{3: {44100, 48000, 32000}, 2: {22050, 24000, 16000}, 0: {11025, 12000, 8000}}
)

// Parse liest alle Frame-Header (nur MPEG Layer III) und prüft, dass die Datei lückenlos aus
// Frames besteht. So fallen kaputte oder falsch kodierte Schnipsel schon im Test auf.
func Parse(b []byte) (Info, error) {
	var in Info
	var samples int64
	for i := 0; i < len(b); {
		if len(b)-i < 4 || b[i] != 0xFF || b[i+1]&0xE0 != 0xE0 {
			return in, fmt.Errorf("kein MP3-Frame an Position %d", i)
		}
		ver := int(b[i+1]>>3) & 3 // 3 = MPEG-1, 2 = MPEG-2, 0 = MPEG-2.5
		layer := int(b[i+1]>>1) & 3
		bri := int(b[i+2] >> 4)
		sri := int(b[i+2]>>2) & 3
		pad := int(b[i+2]>>1) & 1
		mode := int(b[i+3] >> 6)
		if ver == 1 || layer != 1 || bri == 0 || bri == 15 || sri == 3 {
			return in, fmt.Errorf("ungültiger Frame-Header an Position %d", i)
		}
		v := 0
		if ver != 3 {
			v = 1
		}
		sr := sampleRates[ver][sri]
		spf := 1152
		if ver != 3 {
			spf = 576
		}
		size := spf/8*bitrates[v][bri]*1000/sr + pad
		if i+size > len(b) {
			return in, fmt.Errorf("abgeschnittener Frame an Position %d", i)
		}
		ch := 2
		if mode == 3 {
			ch = 1
		}
		if in.Frames == 0 {
			in.SampleRate, in.Channels = sr, ch
		} else if sr != in.SampleRate || ch != in.Channels {
			return in, errors.New("Abtastrate oder Kanalzahl wechselt innerhalb der Datei")
		}
		in.Frames++
		samples += int64(spf)
		i += size
	}
	if in.Frames == 0 {
		return in, errors.New("leere Datei")
	}
	in.Duration = time.Duration(samples) * time.Second / time.Duration(in.SampleRate)
	return in, nil
}

// StripID3 entfernt ein ID3v2-Tag am Anfang (manche Encoder schreiben eines).
func StripID3(b []byte) []byte {
	if len(b) < 10 || !strings.HasPrefix(string(b[:3]), "ID3") {
		return b
	}
	n := int(b[6]&0x7F)<<21 | int(b[7]&0x7F)<<14 | int(b[8]&0x7F)<<7 | int(b[9]&0x7F)
	if b[5]&0x10 != 0 {
		n += 10 // Footer
	}
	if 10+n > len(b) {
		return b
	}
	return b[10+n:]
}
