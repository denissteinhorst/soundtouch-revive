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
	if fps <= 0 || fps > 15 {
		fps = 12
	}
	if seconds <= 0 || seconds > 600 {
		seconds = 15
	}
	const cw, ch = 8, 9 // Zelle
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
	gs, err := renderGlyphs(f, 8.5, chars, cw, ch)
	if err != nil || len(gs) < 10 {
		gs, err = renderGlyphs(fs.f, 8.5, []rune("0123456789ABCDEFXYZ:.=*+-<>"), cw, ch)
		if err != nil {
			return nil, err
		}
	}
	cols, rows := w/cw, h/ch+1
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
	for i := 0; i < n; i++ {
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
				dst := image.Rect(xoff+c*cw, r*ch, xoff+(c+1)*cw, (r+1)*ch)
				draw.DrawMask(img, dst, grayOf(lum), image.Point{}, g.mask, image.Point{}, draw.Over)
			}
			d.y += d.speed
			if int(d.y)-d.tail > rows {
				*d = newDrop(false)
			}
		}
		frames = append(frames, Frame{Img: img, Dur: dur})
	}
	return frames, nil
}
