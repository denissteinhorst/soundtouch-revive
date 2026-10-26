package display

import (
	"image"
	"image/draw"
	"math/rand/v2"
	"os"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// KatakanaFont ist eine Bose-Schrift mit Katakana (nur zur Laufzeit vom Gerät gelesen).
const KatakanaFont = "/opt/Bose/Japanese_SC0_TC0_JP1_KR0_BOSE_053013.ttf"

// glyph ist eine vorberechnete Zeichenmaske.
type glyph struct{ mask *image.Alpha }

func renderGlyphs(f *opentype.Font, size float64, chars []rune, cw, ch int) ([]glyph, error) {
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	defer face.Close()
	asc := face.Metrics().Ascent.Ceil()
	var gs []glyph
	for _, r := range chars {
		if _, ok := face.GlyphAdvance(r); !ok {
			continue
		}
		m := image.NewAlpha(image.Rect(0, 0, cw, ch))
		adv, _ := face.GlyphAdvance(r)
		x := (cw - adv.Ceil()) / 2
		d := &font.Drawer{Dst: m, Src: image.Opaque, Face: face, Dot: fixed.P(x, asc-1)}
		d.DrawString(string(r))
		gs = append(gs, glyph{m})
	}
	return gs, nil
}

// MatrixFrames erzeugt den „Matrix-Regen“: Spalten mit fallendem hellem Kopf und ausblendendem
// Schweif, Zeichen wechseln zufällig. fps ≤ 15 (Panel schonen), Dauer in Sekunden.
func (fs *Fonts) MatrixFrames(w, h, seconds, fps int) ([]Frame, error) {
	return fs.matrix(w, h, seconds, fps, false, time.Time{})
}

// MatrixClockFrames ist der Matrix-Regen mit Uhr: Zellen 5 × 6 px, die Ziffern von HH:MM
// bestehen aus immer hellen Zellen mit schnell wechselnden Zeichen, der Regen läuft außen herum
// und hindurch. Jedes Bild zeigt die echte Uhrzeit seines Zeitpunkts (Minutenwechsel mitten in
// der Animation).
func (fs *Fonts) MatrixClockFrames(w, h, seconds, fps int) ([]Frame, error) {
	return fs.matrix(w, h, seconds, fps, true, time.Now())
}

// MatrixClockFramesFrom wie MatrixClockFrames, aber das erste Bild zeigt die Uhrzeit t0
// (für nahtlos aneinandergereihte Abschnitte).
func (fs *Fonts) MatrixClockFramesFrom(w, h, seconds, fps int, t0 time.Time) ([]Frame, error) {
	return fs.matrix(w, h, seconds, fps, true, t0)
}

// digits sind die Ziffern als 4 × 7 Zellen (Spalte 0 = links).
var digits = [10][7]string{
	{"1111", "1001", "1001", "1001", "1001", "1001", "1111"},
	{"0110", "1110", "0110", "0110", "0110", "0110", "1111"},
	{"1111", "0001", "0001", "1111", "1000", "1000", "1111"},
	{"1111", "0001", "0001", "0111", "0001", "0001", "1111"},
	{"1001", "1001", "1001", "1111", "0001", "0001", "0001"},
	{"1111", "1000", "1000", "1111", "0001", "0001", "1111"},
	{"1111", "1000", "1000", "1111", "1001", "1001", "1111"},
	{"1111", "0001", "0001", "0010", "0100", "0100", "0100"},
	{"1111", "1001", "1001", "1111", "1001", "1001", "1111"},
	{"1111", "1001", "1001", "1111", "0001", "0001", "1111"},
}

// clockMask liefert für HH:MM eine Zellenmaske [Zeile][Spalte] mit 21 × 7 Zellen.
func clockMask(t time.Time) [7][21]bool {
	var m [7][21]bool
	put := func(x, d int) {
		for r := 0; r < 7; r++ {
			for c := 0; c < 4; c++ {
				m[r][x+c] = digits[d][r][c] == '1'
			}
		}
	}
	put(0, t.Hour()/10)
	put(5, t.Hour()%10)
	for _, r := range []int{2, 4} { // Doppelpunkt, 1 Zelle breit
		m[r][10] = true
	}
	put(12, t.Minute()/10)
	put(17, t.Minute()%10)
	return m
}

func (fs *Fonts) matrix(w, h, seconds, fps int, clock bool, t0 time.Time) ([]Frame, error) {
	if fps <= 0 || fps > 15 {
		fps = 12
	}
	if seconds <= 0 || seconds > 600 {
		seconds = 15
	}
	cw, ch, size := 8, 9, 8.5 // Zelle
	if clock {
		cw, ch, size = 5, 6, 6
	}
	var chars []rune
	for r := rune(0x30A1); r <= 0x30F6; r++ {
		chars = append(chars, r)
	}
	chars = append(chars, []rune("0123456789Z:.=*+-<>¦")...)
	f := fs.f
	if b, err := os.ReadFile(KatakanaFont); err == nil {
		if kf, err := opentype.Parse(b); err == nil {
			f = kf
		}
	}
	gs, err := renderGlyphs(f, size, chars, cw, ch)
	if err != nil || len(gs) < 10 {
		gs, err = renderGlyphs(fs.f, size, []rune("0123456789ABCDEFXYZ:.=*+-<>"), cw, ch)
		if err != nil {
			return nil, err
		}
	}
	const clockCols, clockRows = 21, 7
	cols, rows := w/cw, h/ch+1
	yoff, cy := 0, 0
	if clock {
		// Raster so verschieben, dass die Uhr (ab Zeile 5) pixelgenau mittig sitzt: oben und unten
		// je (100 − 7·6) / 2 = 29 px. Die oberste Rasterzeile ragt dafür 1 px über den Rand.
		cy = 5
		yoff = (h-clockRows*ch)/2 - cy*ch
		rows = (h - yoff + ch - 1) / ch
	}
	type drop struct {
		y     float64 // Position des Kopfes (in Zellen)
		speed float64 // Zellen pro Bild
		tail  int
	}
	rng := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 7))
	drops := make([]drop, cols)
	newDrop := func(start bool) drop {
		d := drop{speed: 0.25 + rng.Float64()*0.55, tail: 5 + rng.IntN(9)}
		if start {
			d.y = -rng.Float64() * float64(rows) * 1.5
		} else {
			d.y = -float64(rng.IntN(rows))
		}
		return d
	}
	for i := range drops {
		drops[i] = newDrop(true)
	}
	grid := make([][]int, cols)
	for c := range grid {
		grid[c] = make([]int, rows)
		for r := range grid[c] {
			grid[c][r] = rng.IntN(len(gs))
		}
	}
	xoff := (w - cols*cw) / 2
	n := seconds * fps
	frames := make([]Frame, 0, n)
	dur := time.Second / time.Duration(fps)
	cx := (cols - clockCols) / 2 // 25 − 21 → je 2 Spalten Rand
	for i := 0; i < n; i++ {
		var mask [clockRows][clockCols]bool
		if clock {
			mask = clockMask(t0.Add(time.Duration(i) * dur))
		}
		img := image.NewGray(image.Rect(0, 0, w, h))
		for c := 0; c < cols; c++ {
			d := &drops[c]
			head := int(d.y)
			for r := 0; r < rows; r++ {
				dist := head - r
				if dist < 0 || dist > d.tail {
					continue
				}
				var lum uint8
				if dist == 0 {
					lum = 255
				} else {
					lum = uint8(200 * (d.tail - dist + 1) / (d.tail + 1))
					if lum < 25 {
						continue
					}
				}
				if rng.IntN(12) == 0 {
					grid[c][r] = rng.IntN(len(gs)) // Zeichen flackern
				}
				g := gs[grid[c][r]]
				dst := image.Rect(xoff+c*cw, yoff+r*ch, xoff+(c+1)*cw, yoff+(r+1)*ch)
				draw.DrawMask(img, dst, grayOf(lum), image.Point{}, g.mask, image.Point{}, draw.Over)
			}
			d.y += d.speed
			if int(d.y)-d.tail > rows {
				*d = newDrop(false)
			}
		}
		if clock {
			for r := 0; r < clockRows; r++ {
				for c := 0; c < clockCols; c++ {
					if !mask[r][c] {
						continue
					}
					gc, gr := cx+c, cy+r
					if rng.IntN(3) == 0 {
						grid[gc][gr] = rng.IntN(len(gs))
					}
					dst := image.Rect(xoff+gc*cw, yoff+gr*ch, xoff+(gc+1)*cw, yoff+(gr+1)*ch)
					draw.Draw(img, dst, image.Black, image.Point{}, draw.Src) // Regen darunter löschen
					// zweimal übereinander: kantengeglättete Randpixel werden heller, die Ziffern kräftiger
					for k := 0; k < 2; k++ {
						draw.DrawMask(img, dst, grayOf(255), image.Point{}, gs[grid[gc][gr]].mask, image.Point{}, draw.Over)
					}
				}
			}
		}
		frames = append(frames, Frame{Img: img, Dur: dur})
	}
	return frames, nil
}
