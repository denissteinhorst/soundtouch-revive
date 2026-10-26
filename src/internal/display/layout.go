package display

import (
	"errors"
	"image"
	"image/color"
	"time"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Element ist ein Baustein eines Layouts (von oben nach unten gestapelt).
type Element struct {
	Kind      string  `json:"kind"`                // text | rule | space
	Text      string  `json:"text,omitempty"`      // text
	Size      float64 `json:"size,omitempty"`      // text: Schriftgröße in px (Standard 15, wird bei Platzmangel verkleinert)
	Align     string  `json:"align,omitempty"`     // text: left | center | right
	Thickness int     `json:"thickness,omitempty"` // rule: Linienstärke in px (Standard 2)
	Inset     int     `json:"inset,omitempty"`     // rule: Abstand links/rechts in px (Standard 0 = volle Breite)
	Height    int     `json:"height,omitempty"`    // space: Höhe in px; text/rule: Abstand nach unten (Standard 2)
}

// Layout ist ein Bildschirm aus Elementen.
type Layout struct {
	Elements  []Element  `json:"elements"`
	Valign    string     `json:"valign,omitempty"` // top | center | bottom (Standard top)
	Top       int        `json:"top,omitempty"`    // Abstand oben in px (Standard 2)
	Invert    bool       `json:"invert,omitempty"`
	Countdown *Countdown `json:"countdown,omitempty"` // Balken am unteren Rand, der bis zum Ende auf null schrumpft
}

// Countdown ist ein schrumpfender Balken am unteren Rand (ein Bild pro Sekunde).
type Countdown struct {
	Seconds   int `json:"seconds"`             // 1–3600
	Thickness int `json:"thickness,omitempty"` // Standard 4
	Inset     int `json:"inset,omitempty"`     // Abstand links/rechts bei voller Länge, Standard 0 = volle Breite
	Bottom    int `json:"bottom,omitempty"`    // Abstand zum unteren Rand, Standard 2
}

// Frames erzeugt die Animation: Basisbild + Balken, der pro Sekunde von beiden Seiten zur Mitte schrumpft.
func (c Countdown) Frames(base *image.Gray, invert bool) []Frame {
	t, inset, bottom := c.Thickness, c.Inset, c.Bottom
	if t == 0 {
		t = 4
	}
	if bottom == 0 {
		bottom = 2
	}
	fg := color.Gray{255}
	if invert {
		fg = color.Gray{0}
	}
	w, h := base.Rect.Dx(), base.Rect.Dy()
	full := w - 2*inset
	frames := make([]Frame, 0, c.Seconds+1)
	for i := 0; i <= c.Seconds; i++ {
		img := Clone(base)
		bw := full * (c.Seconds - i) / c.Seconds
		x0 := (w - bw) / 2
		for y := h - bottom - t; y < h-bottom; y++ {
			for x := x0; x < x0+bw; x++ {
				img.SetGray(x, y, fg)
			}
		}
		frames = append(frames, Frame{Img: img, Dur: time.Second})
	}
	return frames
}

// Validate prüft ein Layout.
func (l Layout) Validate() error {
	if len(l.Elements) == 0 || len(l.Elements) > 16 {
		return errors.New("1 bis 16 Elemente erlaubt")
	}
	for _, e := range l.Elements {
		switch e.Kind {
		case "text":
			if err := (Text{Lines: []Line{{Text: e.Text, Size: e.Size, Align: e.Align}}}).Validate(); err != nil {
				return err
			}
		case "rule":
			if e.Thickness < 0 || e.Thickness > 20 || e.Inset < 0 || e.Inset > 60 {
				return errors.New("Linie: Stärke 0–20, Abstand 0–60")
			}
		case "space":
			if e.Height < 0 || e.Height > 100 {
				return errors.New("Leerraum: Höhe 0–100")
			}
		default:
			return errors.New("Element: text, rule oder space")
		}
		if e.Height < 0 || e.Height > 100 || utf8.RuneCountInString(e.Text) > MaxLineLen {
			return errors.New("Element ungültig")
		}
	}
	switch l.Valign {
	case "", "top", "center", "bottom":
	default:
		return errors.New("vertikale Ausrichtung top|center|bottom")
	}
	if c := l.Countdown; c != nil && (c.Seconds < 1 || c.Seconds > 3600 || c.Thickness < 0 || c.Thickness > 20 || c.Inset < 0 || c.Inset > 60 || c.Bottom < 0 || c.Bottom > 50) {
		return errors.New("Countdown: 1–3600 s, Stärke 0–20, Abstand 0–60, unten 0–50")
	}
	return nil
}

type placed struct {
	e      Element
	face   font.Face
	width  int
	ascent int
	h      int
}

// RenderLayout zeichnet ein Layout.
func (fs *Fonts) RenderLayout(l Layout, w, h int) (*image.Gray, error) {
	if err := l.Validate(); err != nil {
		return nil, err
	}
	fg, bg := color.Gray{255}, color.Gray{0}
	if l.Invert {
		fg, bg = bg, fg
	}
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = bg.Y
	}
	const margin = 2
	var ps []placed
	total := 0
	for _, e := range l.Elements {
		p := placed{e: e}
		gap := 2
		if e.Kind != "space" && e.Height > 0 {
			gap = e.Height
		}
		switch e.Kind {
		case "text":
			size := e.Size
			if size == 0 {
				size = 15
			}
			for {
				f, err := fs.face(size)
				if err != nil {
					return nil, err
				}
				b, advF := font.BoundString(f, e.Text)
				adv := advF.Ceil()
				if adv <= w-2*margin || size <= 6 {
					// sichtbare Kanten statt Zeilenmaße: Abstände gelten zwischen den tatsächlichen Pixeln
					inkTop, inkBottom := b.Min.Y.Floor(), b.Max.Y.Ceil()
					p.face, p.width, p.ascent = f, adv, -inkTop
					p.h = (inkBottom - inkTop) + gap
					break
				}
				f.Close()
				size -= 0.5
			}
		case "rule":
			t := e.Thickness
			if t == 0 {
				t = 2
			}
			p.e.Thickness = t
			p.h = t + gap
		case "space":
			p.h = e.Height
		}
		ps = append(ps, p)
		total += p.h
	}
	top := l.Top
	if top == 0 {
		top = margin
	}
	y := top
	switch l.Valign {
	case "center":
		y = (h - total) / 2
	case "bottom":
		y = h - total - margin
	}
	for _, p := range ps {
		switch p.e.Kind {
		case "text":
			x := (w - p.width) / 2
			switch p.e.Align {
			case "left":
				x = margin
			case "right":
				x = w - p.width - margin
			}
			d := &font.Drawer{Dst: img, Src: image.NewUniform(fg), Face: p.face, Dot: fixed.P(x, y+p.ascent)}
			d.DrawString(p.e.Text)
			p.face.Close()
		case "rule":
			inset := p.e.Inset
			for yy := y; yy < y+p.e.Thickness && yy < h; yy++ {
				for xx := inset; xx < w-inset; xx++ {
					img.SetGray(xx, yy, fg)
				}
			}
		}
		y += p.h
	}
	return img, nil
}
