package display

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testFB(t *testing.T) *FB {
	p := filepath.Join(t.TempDir(), "fb")
	os.WriteFile(p, make([]byte, 128*100), 0o600)
	return &FB{Path: p, W: 128, H: 100}
}

func lit(img *image.Gray) int {
	n := 0
	for _, v := range img.Pix {
		if v > 128 {
			n++
		}
	}
	return n
}

func TestRenderFitsLongestIP(t *testing.T) {
	fs, err := LoadFonts("/nicht/vorhanden.ttf") // Fallback-Schrift
	if err != nil {
		t.Fatal(err)
	}
	img, err := fs.Render(Text{Lines: []Line{{Text: "IP-Adresse"}, {Text: "255.255.255.255"}}}, 128, 100)
	if err != nil {
		t.Fatal(err)
	}
	if lit(img) < 100 {
		t.Fatal("kaum Pixel gezeichnet")
	}
	for y := 0; y < 100; y++ { // linke und rechte Randspalte frei → nichts abgeschnitten
		if img.GrayAt(0, y).Y > 64 || img.GrayAt(127, y).Y > 64 {
			t.Fatalf("Text berührt den Rand (Zeile %d)", y)
		}
	}
	if _, err := fs.Render(Text{Lines: []Line{{Text: "a\nb"}}}, 128, 100); err == nil {
		t.Error("Steuerzeichen akzeptiert")
	}
	if _, err := fs.Render(Text{Lines: make([]Line, 7)}, 128, 100); err == nil {
		t.Error("zu viele Zeilen akzeptiert")
	}
}

func TestOverlayWritesOnlyOnFrameChange(t *testing.T) {
	fb := testFB(t)
	bose := fb.Blank()
	bose.Pix[0] = 7
	fb.Write(bose)
	o := NewOverlay(fb)
	ov := fb.Blank()
	for i := range ov.Pix {
		ov.Pix[i] = 200
	}
	done := make(chan struct{})
	o.Show(Scene{Name: "t", Frames: []Frame{{Img: ov}}, Total: 2500 * time.Millisecond, Restore: true, OnDone: func() { close(done) }})
	time.Sleep(50 * time.Millisecond)
	cur, _ := fb.Read()
	if !Equal(cur, ov) {
		t.Fatal("Overlay nicht angezeigt")
	}
	// Bose zeichnet neu → nicht sofort überschrieben (frühestens nach Ruhe und höchstens 1×/s)
	bose2 := fb.Blank()
	bose2.Pix[1] = 9
	fb.Write(bose2)
	time.Sleep(100 * time.Millisecond)
	cur, _ = fb.Read()
	if !Equal(cur, bose2) {
		t.Fatal("Overlay hat sofort gegen die Bose-Neuzeichnung angeschrieben")
	}
	time.Sleep(1500 * time.Millisecond) // Wächter (1 s + 300 ms Ruhe) schreibt unser Bild wieder
	cur, _ = fb.Read()
	if !Equal(cur, ov) {
		t.Fatal("Wächter hat das Bild nach Bose-Ruhe nicht wiederhergestellt")
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("OnDone nicht aufgerufen")
	}
	cur, _ = fb.Read()
	if !Equal(cur, bose) {
		t.Fatal("Restore hat nicht den Inhalt von vorher zurückgeschrieben")
	}
	if o.Running() {
		t.Fatal("Szene läuft noch")
	}
}

func TestFromPNG(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 256, 100))
	for x := 0; x < 256; x++ {
		for y := 0; y < 100; y++ {
			src.Set(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, src)
	img, err := FromPNG(&buf, 128, 100)
	if err != nil {
		t.Fatal(err)
	}
	if img.Rect.Dx() != 128 || img.GrayAt(64, 50).Y < 250 || img.GrayAt(64, 10).Y != 0 {
		t.Errorf("Skalierung falsch: %v %v", img.GrayAt(64, 50), img.GrayAt(64, 10))
	}
	if _, err := FromPNG(bytes.NewReader([]byte("kein png")), 128, 100); err == nil {
		t.Error("ungültiges PNG akzeptiert")
	}
}

func TestCountdownShrinks(t *testing.T) {
	base := image.NewGray(image.Rect(0, 0, 128, 100))
	fr := Countdown{Seconds: 60}.Frames(base, false)
	if len(fr) != 61 {
		t.Fatalf("%d Frames", len(fr))
	}
	prev := 1 << 30
	for i, f := range fr {
		n := lit(f.Img)
		if n > prev {
			t.Fatalf("Frame %d breiter als der vorige", i)
		}
		prev = n
	}
	if lit(fr[0].Img) != 128*4 || lit(fr[60].Img) != 0 {
		t.Fatalf("Start %d, Ende %d", lit(fr[0].Img), lit(fr[60].Img))
	}
}
