package display

import (
	"testing"
	"time"
)

func TestMatrixFrames(t *testing.T) {
	fs, err := LoadFonts("/nicht/vorhanden.ttf")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	fr, err := fs.MatrixFrames(128, 100, 3, 12)
	if err != nil {
		t.Fatal(err)
	}
	if len(fr) != 36 || fr[0].Dur != time.Second/12 {
		t.Fatalf("%d Frames, Dauer %v", len(fr), fr[0].Dur)
	}
	n := 0
	for _, f := range fr[12:] {
		n += lit(f.Img)
	}
	if n < 200 {
		t.Fatal("kaum Pixel – kein Regen?")
	}
	t.Logf("36 Frames in %v", time.Since(start))
}

func TestMatrixClockFrames(t *testing.T) {
	fs, err := LoadFonts("/nicht/vorhanden.ttf")
	if err != nil {
		t.Fatal(err)
	}
	fr, err := fs.MatrixClockFrames(128, 100, 2, 12)
	if err != nil {
		t.Fatal(err)
	}
	if len(fr) != 24 {
		t.Fatalf("%d Frames", len(fr))
	}
	m := clockMask(time.Date(2026, 1, 1, 23, 34, 0, 0, time.UTC))
	if !m[0][0] || m[1][1] || !m[2][10] || !m[6][20] {
		t.Fatal("Ziffernmaske falsch")
	}
}
