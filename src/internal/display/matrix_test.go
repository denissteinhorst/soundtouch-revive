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
