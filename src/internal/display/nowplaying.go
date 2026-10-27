package display

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// NowPlaying ist der Inhalt der Senderanzeige.
type NowPlaying struct {
	Station, Artist, Title string
	Volume                 int // 0–100
	Mute                   bool
	ShowVolume             bool // Lautstärke statt Interpret/Titel zeigen
	Loading                bool // noch keine Metadaten: Ladekreisel statt Interpret/Titel
}

// Maße der Senderanzeige (abgestimmt auf das Vorlagebild des Nutzers, 128 × 100).
const (
	npStationSize = 11
	npStationGray = 150
	npRuleGap     = 4 // Grundlinie Sender → Linie
	npRuleBelow   = 8 // Linie → Oberkante Interpret
	npRuleInset   = 24
	npRuleGray    = 90
	npArtistSize  = 11
	npArtistGray  = 200
	npTitleSize   = 17
	npLineGap     = 8 // Grundlinie Interpret → Oberkante Titel
	npMargin      = 4 // Rand für zu lange Zeilen

	npFPS       = 15
	npSpeed     = 2 // px pro Bild beim Scrollen (30 px/s)
	npFirstWait = 3 * time.Second
	npEndHold   = 2 * time.Second
	npRepeat    = 15 * time.Second
	npStill     = 250 * time.Millisecond // Standbild: so oft auf Änderungen prüfen

	npSpinDots   = 8
	npSpinRadius = 9                      // Radius des Kreises der Punkte
	npSpinDot    = 1.7                    // Radius eines Punkts
	npSpinStep   = 100 * time.Millisecond // 10 Bilder/s

	npClockSize  = 30
	npDateSize   = 13
	npDateGray   = 200
	npDateGap    = 6                // Grundlinie Wochentag → Oberkante Datum
	npTopGap     = 8                // Uhrbereich → Oberkante Sendername
	npClockCycle = 15 * time.Second // Uhrzeit und Datum wechseln sich ab
)

var (
	npWeekdays = [...]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}
	npMonths   = [...]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}
)

// NowPlayingView zeichnet die Senderanzeige, als Block vertikal mittig: oben im Wechsel alle 15 s
// Uhrzeit (HH:MM) bzw. Wochentag mit Datum, darunter Sendername, Linie, Interpret und (groß) Titel,
// alles horizontal zentriert. Zu lange Zeilen stehen zuerst linksbündig, scrollen
// dann einmal bis zum Ende, springen zurück und scrollen nach npRepeat erneut.
type NowPlayingView struct {
	fs    *Fonts
	w, h  int
	np    NowPlaying
	base  *image.Gray // Sender, Linie, ggf. Lautstärke
	lines []npLine
	start time.Time // Beginn des Scroll-Zyklus
	maxOv int       // größter Überstand aller Zeilen
	rest  *image.Gray
	end   *image.Gray
	spin  [npSpinDots]*image.Gray // Bilder des Ladekreisels (je Drehstellung, zwischengespeichert)
	spinY int                     // Mittelpunkt des Ladekreisels
	top   string                  // was oben gerade steht (Uhrzeit bzw. Datum), "" = nichts
}

type npLine struct {
	mask  *image.Alpha
	gray  uint8
	top   int // Oberkante des Streifens im Display
	x     int // Position, wenn die Zeile passt
	over  int // Überstand in px (0 = passt)
	width int
}

// NewNowPlayingView erzeugt die Anzeige für ein Display der Größe w × h.
func (fs *Fonts) NewNowPlayingView(w, h int) *NowPlayingView {
	return &NowPlayingView{fs: fs, w: w, h: h}
}

// Set übernimmt neuen Inhalt. Ändern sich Sender, Interpret oder Titel, beginnt der Scroll-Zyklus neu.
func (v *NowPlayingView) Set(np NowPlaying, now time.Time) error {
	if v.base != nil && np == v.np {
		return nil
	}
	text := np.Station != v.np.Station || np.Artist != v.np.Artist || np.Title != v.np.Title || v.base == nil
	v.np = np
	if text {
		v.start = now
	}
	return v.render(now)
}

// topText liefert, was zur Zeit now oben steht: im Wechsel alle 15 s Uhrzeit bzw. Wochentag und
// Datum (zwei Zeilen). Vor der Zeitsynchronisation (Geräteuhr auf 2015) nichts.
func topText(now time.Time) string {
	if now.Year() < 2020 {
		return ""
	}
	if now.Unix()/int64(npClockCycle/time.Second)%2 == 0 {
		return now.Format("15:04")
	}
	return npWeekdays[now.Weekday()] + "\n" + strconv.Itoa(now.Day()) + ". " + npMonths[now.Month()-1] + " " + strconv.Itoa(now.Year())
}

// render zeichnet das Grundbild (Uhr/Datum, Sender, Linie, ggf. Lautstärke) und legt die Zeilen an.
// Alle Positionen sind fest vom unteren Rand aus berechnet, unabhängig davon, welche Zeilen es gibt.
func (v *NowPlayingView) render(now time.Time) error {
	np := v.np
	faces := map[float64]font.Face{}
	defer func() {
		for _, f := range faces {
			f.Close()
		}
	}()
	face := func(size float64) font.Face {
		if f, ok := faces[size]; ok {
			return f
		}
		f, err := v.fs.face(size)
		if err != nil {
			return nil
		}
		faces[size] = f
		return f
	}
	sf, af, tf := face(npStationSize), face(npArtistSize), face(npTitleSize)
	if sf == nil || af == nil || tf == nil {
		return errors.New("Schrift nicht verfügbar")
	}
	cf, df := face(npClockSize), face(npDateSize)
	if cf == nil || df == nil {
		return errors.New("Schrift nicht verfügbar")
	}
	// Der ganze Block (Uhr/Datum bis Titel, nach sichtbaren Kanten) steht vertikal mittig. Der
	// Uhrbereich ist so hoch wie das größere von Uhrzeit und Datum, damit beim Wechsel nichts springt.
	topH := max(capHeight(cf), 2*capHeight(df)+npDateGap)
	total := topH + npTopGap + capHeight(sf) + npRuleGap + npRuleBelow + capHeight(af) + npLineGap + capHeight(tf)
	topY := (v.h - total) / 2
	stationBase := topY + topH + npTopGap + capHeight(sf)
	ruleY := stationBase + npRuleGap
	artistBase := ruleY + npRuleBelow + capHeight(af)
	titleBase := artistBase + npLineGap + capHeight(tf)

	base := image.NewGray(image.Rect(0, 0, v.w, v.h))
	v.top = topText(now)
	if clock, date, two := strings.Cut(v.top, "\n"); !two && clock != "" {
		ch := capHeight(cf)
		drawCentered(base, cf, clock, topY+(topH-ch)/2+ch, 255, v.w)
	} else if two {
		ch := capHeight(df)
		y := topY + (topH-(2*ch+npDateGap))/2
		drawCentered(base, df, clock, y+ch, npDateGray, v.w)
		drawCentered(base, df, date, y+2*ch+npDateGap, npDateGray, v.w)
	}
	drawCentered(base, sf, np.Station, stationBase, npStationGray, v.w)
	for x := npRuleInset; x < v.w-npRuleInset; x++ {
		base.Pix[ruleY*base.Stride+x] = npRuleGray
	}
	areaTop := ruleY + 1
	v.lines = v.lines[:0]
	v.maxOv = 0
	v.spinY = areaTop + (titleBase-areaTop)/2
	if np.ShowVolume {
		v.drawVolume(base, areaTop, titleBase)
	} else if !np.Loading {
		// nur eine Zeile (meist: kein Interpret): sie steht vertikal mittig im Bereich von Interpret und Titel
		if (np.Artist == "") != (np.Title == "") {
			blockTop := ruleY + npRuleBelow
			if np.Artist == "" {
				titleBase = blockTop + (titleBase-blockTop-capHeight(tf))/2 + capHeight(tf)
			} else {
				artistBase = blockTop + (titleBase-blockTop-capHeight(af))/2 + capHeight(af)
			}
		}
		for _, s := range []struct {
			text string
			f    font.Face
			gray uint8
			base int
		}{{np.Artist, af, npArtistGray, artistBase}, {np.Title, tf, 255, titleBase}} {
			if s.text == "" {
				continue
			}
			l := renderStrip(s.f, s.text, s.gray)
			l.top = s.base - s.f.Metrics().Ascent.Ceil()
			if l.width > v.w-2*npMargin {
				l.over = l.width - (v.w - 2*npMargin)
				l.x = npMargin
				v.maxOv = max(v.maxOv, l.over)
			} else {
				l.x = (v.w - l.width) / 2
			}
			v.lines = append(v.lines, l)
		}
	}
	v.base = base
	v.rest, v.end = nil, nil
	v.spin = [npSpinDots]*image.Gray{}
	return nil
}

// drawVolume zeigt „Lautstärke N“ (bzw. „Stumm“) und einen Balken im Bereich von Interpret und Titel.
func (v *NowPlayingView) drawVolume(img *image.Gray, areaTop, areaBottom int) {
	f, err := v.fs.face(npArtistSize)
	if err != nil {
		return
	}
	defer f.Close()
	label := "Lautstärke " + strconv.Itoa(v.np.Volume)
	if v.np.Mute {
		label = "Stumm"
	}
	const barH, gap = 6, 8
	ch := capHeight(f)
	y := areaTop + (areaBottom-areaTop-(ch+gap+barH))/2
	drawCentered(img, f, label, y+ch, npArtistGray, v.w)
	by := y + ch + gap
	x0, x1 := npRuleInset, v.w-npRuleInset
	fill := x0 + (x1-x0)*min(max(v.np.Volume, 0), 100)/100
	for yy := by; yy < by+barH; yy++ {
		for x := x0; x < x1; x++ {
			c := uint8(npRuleGray / 2)
			switch {
			case yy == by || yy == by+barH-1 || x == x0 || x == x1-1:
				c = npRuleGray // Rahmen
			case x < fill && !v.np.Mute:
				c = 255
			}
			img.Pix[yy*img.Stride+x] = c
		}
	}
}

// Frames liefert die nächsten Bilder ab now (Standbild: ein Bild bis zur nächsten Prüfung).
func (v *NowPlayingView) Frames(now time.Time) []Frame {
	if topText(now) != v.top { // Uhr weiter bzw. Wechsel Uhrzeit ↔ Datum
		_ = v.render(now)
	}
	if v.np.Loading && !v.np.ShowVolume {
		p := int(now.Sub(v.start) / npSpinStep)
		fr := make([]Frame, 3)
		for i := range fr {
			fr[i] = Frame{Img: v.spinImg((p + i) % npSpinDots), Dur: npSpinStep}
		}
		return fr
	}
	if v.maxOv == 0 {
		return []Frame{{Img: v.restImg(), Dur: npStill}}
	}
	frame := time.Second / npFPS
	scroll := time.Duration((v.maxOv+npSpeed-1)/npSpeed) * frame
	t := now.Sub(v.start)
	// Zyklus: npFirstWait stehen, scrollen, npEndHold am Ende, dann je npRepeat stehen, scrollen, halten
	wait := npFirstWait
	if t >= npFirstWait+scroll+npEndHold {
		t -= npFirstWait + scroll + npEndHold
		t %= npRepeat + scroll + npEndHold
		wait = npRepeat
	}
	switch {
	case t < wait:
		return []Frame{{Img: v.restImg(), Dur: min(npStill, wait-t)}}
	case t < wait+scroll:
		k := int((t - wait) / frame)
		n := min(4, int((scroll-(t-wait)+frame-1)/frame))
		fr := make([]Frame, 0, n)
		for i := 0; i < n; i++ {
			fr = append(fr, Frame{Img: v.compose((k + i + 1) * npSpeed), Dur: frame})
		}
		return fr
	default:
		if v.end == nil {
			v.end = v.compose(v.maxOv)
		}
		return []Frame{{Img: v.end, Dur: min(npStill, wait+scroll+npEndHold-t)}}
	}
}

// spinImg zeichnet den Ladekreisel in Drehstellung p: 8 Punkte im Kreis, der vorderste hell,
// dahinter ausblendend (kantengeglättet).
func (v *NowPlayingView) spinImg(p int) *image.Gray {
	if v.spin[p] != nil {
		return v.spin[p]
	}
	img := Clone(v.base)
	cx, cy := float64(v.w)/2, float64(v.spinY)
	for i := 0; i < npSpinDots; i++ {
		age := (p - i + npSpinDots) % npSpinDots // 0 = vorderster Punkt
		level := 255 - age*215/(npSpinDots-1)
		a := 2*math.Pi*float64(i)/npSpinDots - math.Pi/2
		dx, dy := cx+npSpinRadius*math.Cos(a), cy+npSpinRadius*math.Sin(a)
		for y := int(dy - 3); y <= int(dy+3); y++ {
			for x := int(dx - 3); x <= int(dx+3); x++ {
				if !image.Pt(x, y).In(img.Rect) {
					continue
				}
				d := math.Hypot(float64(x)+0.5-dx, float64(y)+0.5-dy)
				cov := math.Min(1, math.Max(0, npSpinDot+0.5-d))
				if c := uint8(float64(level) * cov); c > img.Pix[y*img.Stride+x] {
					img.Pix[y*img.Stride+x] = c
				}
			}
		}
	}
	v.spin[p] = img
	return img
}

func (v *NowPlayingView) restImg() *image.Gray {
	if v.rest == nil {
		v.rest = v.compose(0)
	}
	return v.rest
}

// compose zeichnet das Bild mit Scroll-Versatz off (je Zeile höchstens bis zu ihrem Überstand).
func (v *NowPlayingView) compose(off int) *image.Gray {
	img := Clone(v.base)
	for _, l := range v.lines {
		x := l.x - min(off, l.over)
		r := image.Rect(x, l.top, x+l.mask.Rect.Dx(), l.top+l.mask.Rect.Dy())
		draw.DrawMask(img, r, image.NewUniform(color.Gray{l.gray}), image.Point{}, l.mask, image.Point{}, draw.Over)
	}
	return img
}

// renderStrip rastert text einmal als Maske (Höhe = Ober- + Unterlänge der Schrift).
func renderStrip(f font.Face, text string, gray uint8) npLine {
	m := f.Metrics()
	adv := font.MeasureString(f, text).Ceil()
	mask := image.NewAlpha(image.Rect(0, 0, adv+2, (m.Ascent + m.Descent).Ceil()))
	d := &font.Drawer{Dst: mask, Src: image.Opaque, Face: f, Dot: fixed.P(0, m.Ascent.Ceil())}
	d.DrawString(text)
	return npLine{mask: mask, gray: gray, width: adv}
}

// capHeight ist die Höhe der Großbuchstaben in px (für Abstände nach sichtbaren Kanten, unabhängig
// davon, ob der Text Umlaute oder Unterlängen enthält).
func capHeight(f font.Face) int {
	b, _ := font.BoundString(f, "H")
	return -b.Min.Y.Floor()
}

func drawCentered(img *image.Gray, f font.Face, text string, baseline int, gray uint8, w int) {
	adv := font.MeasureString(f, text).Ceil()
	x := (w - adv) / 2
	if adv > w-2*npMargin {
		x = npMargin
	}
	d := &font.Drawer{Dst: img, Src: image.NewUniform(color.Gray{gray}), Face: f, Dot: fixed.P(x, baseline)}
	d.DrawString(text)
}
