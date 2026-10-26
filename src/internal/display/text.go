package display

import (
	"errors"
	"image"
	"image/color"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// DeviceFont ist die TrueType-Schrift der Bose-Firmware (Arial WGL, Monotype-Lizenz:
// wird nur zur Laufzeit vom Gerät gelesen, nie mitgeliefert). Fallback: Go Regular (BSD).
const DeviceFont = "/opt/Bose/Ar_WGL__.ttf"

// Line ist eine Textzeile.
type Line struct {
	Text  string  `json:"text"`
	Size  float64 `json:"size"`  // Pixel; 0 = 15
	Align string  `json:"align"` // left|center|right; leer = center
}

// Text beschreibt ein Textbild.
type Text struct {
	Lines  []Line `json:"lines"`
	Valign string `json:"valign"` // top|center|bottom; leer = center
	Invert bool   `json:"invert"` // dunkle Schrift auf hellem Grund
}

// Fonts hält die geladene Schrift.
type Fonts struct{ f *opentype.Font }

// LoadFonts lädt die Geräteschrift, sonst den eingebetteten Fallback.
func LoadFonts(path string) (*Fonts, error) {
	if b, err := os.ReadFile(path); err == nil {
		if f, err := opentype.Parse(b); err == nil {
			return &Fonts{f}, nil
		}
	}
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, err
	}
	return &Fonts{f}, nil
}

func (fs *Fonts) face(size float64) (font.Face, error) {
	return opentype.NewFace(fs.f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

// MaxLines und MaxLineLen begrenzen Eingaben.
const (
	MaxLines   = 6
	MaxLineLen = 64
)

// Validate prüft einen Text.
func (t Text) Validate() error {
	if len(t.Lines) == 0 || len(t.Lines) > MaxLines {
		return errors.New("1 bis 6 Zeilen erlaubt")
	}
	for _, l := range t.Lines {
		if !utf8.ValidString(l.Text) || utf8.RuneCountInString(l.Text) > MaxLineLen {
			return errors.New("Zeile ungültig oder länger als 64 Zeichen")
		}
		for _, r := range l.Text {
			if r < 0x20 || (r >= 0x7f && r < 0xa0) {
				return errors.New("Steuerzeichen sind nicht erlaubt")
			}
		}
		if l.Size != 0 && (l.Size < 6 || l.Size > 80) {
			return errors.New("Schriftgröße 6 bis 80")
		}
		switch l.Align {
		case "", "left", "center", "right":
		default:
			return errors.New("Ausrichtung left|center|right")
		}
	}
	switch t.Valign {
	case "", "top", "center", "bottom":
	default:
		return errors.New("vertikale Ausrichtung top|center|bottom")
	}
	return nil
}

// Render zeichnet den Text. Zu breite Zeilen werden verkleinert (bis 6 px), bis sie passen.
func (fs *Fonts) Render(t Text, w, h int) (*image.Gray, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	fg, bg := color.Gray{255}, color.Gray{0}
	if t.Invert {
		fg, bg = bg, fg
	}
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = bg.Y
	}
	const margin = 2
	type laid struct {
		face   font.Face
		width  int
		ascent int
		height int
		align  string
		text   string
	}
	var ls []laid
	total := 0
	for _, l := range t.Lines {
		size := l.Size
		if size == 0 {
			size = 15
		}
		var face font.Face
		var adv fixed.Int26_6
		for {
			f, err := fs.face(size)
			if err != nil {
				return nil, err
			}
			adv = font.MeasureString(f, l.Text)
			if adv.Ceil() <= w-2*margin || size <= 6 {
				face = f
				break
			}
			f.Close()
			size -= 0.5
		}
		m := face.Metrics()
		lh := (m.Ascent + m.Descent).Ceil()
		ls = append(ls, laid{face, adv.Ceil(), m.Ascent.Ceil(), lh, l.Align, l.Text})
		total += lh
	}
	gap := 2
	total += gap * (len(ls) - 1)
	y := (h - total) / 2
	switch t.Valign {
	case "top":
		y = margin
	case "bottom":
		y = h - total - margin
	}
	for _, l := range ls {
		x := (w - l.width) / 2
		switch l.align {
		case "left":
			x = margin
		case "right":
			x = w - l.width - margin
		}
		d := &font.Drawer{Dst: img, Src: image.NewUniform(fg), Face: l.face, Dot: fixed.P(x, y+l.ascent)}
		d.DrawString(strings.TrimRight(l.text, " "))
		y += l.height + gap
		l.face.Close()
	}
	return img, nil
}
