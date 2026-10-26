// Package display schreibt eigene Inhalte (Text, Bilder, Animationen) in das Display
// des SoundTouch. Das Display ist der Linux-Framebuffer /dev/fb0 (ssdspi, 128×100, 8 bit Graustufen,
// 0 = schwarz, 255 = hell). Die Bose-Oberfläche zeichnet nur bei eigenen Ereignissen neu;
// ein Overlay überdeckt solche Neuzeichnungen und stellt danach den letzten Bose-Inhalt wieder her.
package display

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"
	"strconv"
	"strings"
)

// FB ist der Framebuffer.
type FB struct {
	Path string
	W, H int
}

// OpenFB liest die Geometrie aus /sys/class/graphics/<name>.
func OpenFB(dev, sys string) (*FB, error) {
	vs, err := os.ReadFile(sys + "/virtual_size")
	if err != nil {
		return nil, err
	}
	bpp, err := os.ReadFile(sys + "/bits_per_pixel")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(bpp)) != "8" {
		return nil, fmt.Errorf("nur 8 bit Graustufen unterstützt (%s)", strings.TrimSpace(string(bpp)))
	}
	w, h, ok := strings.Cut(strings.TrimSpace(string(vs)), ",")
	if !ok {
		return nil, errors.New("virtual_size unlesbar")
	}
	W, err1 := strconv.Atoi(w)
	H, err2 := strconv.Atoi(h)
	if err1 != nil || err2 != nil || W <= 0 || H <= 0 || W*H > 1<<20 {
		return nil, errors.New("Framebuffer-Größe ungültig")
	}
	return &FB{Path: dev, W: W, H: H}, nil
}

// Read liefert den aktuellen Inhalt.
func (f *FB) Read() (*image.Gray, error) {
	b, err := os.ReadFile(f.Path)
	if err != nil {
		return nil, err
	}
	if len(b) < f.W*f.H {
		return nil, errors.New("Framebuffer zu kurz")
	}
	return &image.Gray{Pix: b[:f.W*f.H], Stride: f.W, Rect: image.Rect(0, 0, f.W, f.H)}, nil
}

// Write schreibt ein Bild in Displaygröße.
func (f *FB) Write(img *image.Gray) error {
	if img.Rect.Dx() != f.W || img.Rect.Dy() != f.H || img.Stride != f.W {
		return errors.New("Bildgröße passt nicht zum Display")
	}
	fd, err := os.OpenFile(f.Path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer fd.Close()
	_, err = fd.WriteAt(img.Pix, 0)
	return err
}

// Blank liefert ein schwarzes Bild in Displaygröße.
func (f *FB) Blank() *image.Gray { return image.NewGray(image.Rect(0, 0, f.W, f.H)) }

// FromPNG liest ein PNG (beliebige Größe/Farbe) und bringt es auf Displaygröße:
// proportional eingepasst, zentriert, Graustufen, schwarzer Rand.
func FromPNG(r io.Reader, w, h int) (*image.Gray, error) {
	src, err := png.Decode(io.LimitReader(r, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("kein gültiges PNG: %w", err)
	}
	sb := src.Bounds()
	if sb.Dx() <= 0 || sb.Dy() <= 0 || sb.Dx() > 4096 || sb.Dy() > 4096 {
		return nil, errors.New("Bildgröße ungültig")
	}
	scale := min(float64(w)/float64(sb.Dx()), float64(h)/float64(sb.Dy()))
	if scale > 1 && sb.Dx() <= w && sb.Dy() <= h {
		scale = 1 // kleine Bilder nicht vergrößern
	}
	dw, dh := max(1, int(float64(sb.Dx())*scale)), max(1, int(float64(sb.Dy())*scale))
	dst := image.NewGray(image.Rect(0, 0, w, h))
	ox, oy := (w-dw)/2, (h-dh)/2
	// Flächenmittel (Box-Filter) für saubere Verkleinerung
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			x0, x1 := sb.Min.X+x*sb.Dx()/dw, sb.Min.X+(x+1)*sb.Dx()/dw
			y0, y1 := sb.Min.Y+y*sb.Dy()/dh, sb.Min.Y+(y+1)*sb.Dy()/dh
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if y1 <= y0 {
				y1 = y0 + 1
			}
			var sum, n uint32
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					c := color.GrayModel.Convert(src.At(sx, sy)).(color.Gray)
					_, _, _, a := src.At(sx, sy).RGBA()
					sum += uint32(c.Y) * (a >> 8) / 255
					n++
				}
			}
			dst.SetGray(ox+x, oy+y, color.Gray{Y: uint8(sum / n)})
		}
	}
	return dst, nil
}

// PNG kodiert ein Bild (z. B. für Snapshots).
func PNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	err := png.Encode(&buf, img)
	return buf.Bytes(), err
}

// Equal vergleicht zwei Bilder gleicher Größe.
func Equal(a, b *image.Gray) bool { return bytes.Equal(a.Pix, b.Pix) }

// Clone kopiert ein Bild.
func Clone(a *image.Gray) *image.Gray {
	c := image.NewGray(a.Rect)
	draw.Draw(c, a.Rect, a, a.Rect.Min, draw.Src)
	return c
}
