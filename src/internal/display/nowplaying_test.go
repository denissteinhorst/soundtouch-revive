package display

import (
	"os"
	"testing"
	"time"
)

func TestNowPlayingView(t *testing.T) {
	fs, err := LoadFonts("/nicht/vorhanden.ttf")
	if err != nil {
		t.Fatal(err)
	}
	v := fs.NewNowPlayingView(128, 100)
	t0 := time.Unix(1000, 0)
	if err := v.Set(NowPlaying{Station: "WDR 2", Artist: "Herbert Grönemeyer", Title: "Männer"}, t0); err != nil {
		t.Fatal(err)
	}
	fr := v.Frames(t0.Add(10 * time.Second))
	if len(fr) != 1 || fr[0].Dur != npStill {
		t.Fatalf("passt: Standbild erwartet, %d Bilder", len(fr))
	}
	if fr2 := v.Frames(t0.Add(11 * time.Second)); fr2[0].Img != fr[0].Img {
		t.Fatal("Standbild muss dasselbe Bild bleiben (kein erneutes Schreiben)")
	}
	if d := os.Getenv("NP_PNG"); d != "" {
		b, _ := PNG(fr[0].Img)
		os.WriteFile(d+"/np-kurz.png", b, 0o644)
	}

	// zu langer Titel: steht 3 s, scrollt, hält am Ende, steht wieder
	v.Set(NowPlaying{Station: "WDR 2", Artist: "Herbert Grönemeyer", Title: "Mensch (Remastered Version 2024)"}, t0)
	if v.maxOv == 0 {
		t.Fatal("Titel sollte überstehen")
	}
	if fr := v.Frames(t0.Add(time.Second)); len(fr) != 1 || fr[0].Img != v.restImg() {
		t.Fatal("erst stehen")
	}
	fr = v.Frames(t0.Add(npFirstWait + 200*time.Millisecond))
	if len(fr) < 2 || fr[0].Dur != time.Second/npFPS {
		t.Fatalf("scrollen erwartet, %d Bilder", len(fr))
	}
	scroll := time.Duration((v.maxOv+npSpeed-1)/npSpeed) * (time.Second / npFPS)
	if fr := v.Frames(t0.Add(npFirstWait + scroll + time.Second)); fr[0].Img != v.end {
		t.Fatal("am Ende halten")
	}
	if fr := v.Frames(t0.Add(npFirstWait + scroll + npEndHold + 5*time.Second)); fr[0].Img != v.restImg() {
		t.Fatal("zurück zum Anfang und warten")
	}
	if fr := v.Frames(t0.Add(npFirstWait + scroll + npEndHold + npRepeat + 100*time.Millisecond)); fr[0].Img == v.restImg() {
		t.Fatal("nach 15 s erneut scrollen")
	}
	if d := os.Getenv("NP_PNG"); d != "" {
		b, _ := PNG(v.compose(v.maxOv / 2))
		os.WriteFile(d+"/np-scroll.png", b, 0o644)
		v.Set(NowPlaying{Station: "WDR 2", Artist: "Herbert Grönemeyer", Title: "Mensch (Remastered Version 2024)", Volume: 35, ShowVolume: true}, t0)
		b, _ = PNG(v.restImg())
		os.WriteFile(d+"/np-vol.png", b, 0o644)
	}
}

func TestNowPlayingSpinner(t *testing.T) {
	fs, _ := LoadFonts("/nicht/vorhanden.ttf")
	v := fs.NewNowPlayingView(128, 100)
	t0 := time.Unix(1000, 0)
	v.Set(NowPlaying{Station: "WDR 2", Loading: true}, t0)
	fr := v.Frames(t0)
	if len(fr) != 3 || fr[0].Img == fr[1].Img || fr[0].Dur != npSpinStep {
		t.Fatal("Ladekreisel muss sich drehen")
	}
	if v.Frames(t0.Add(8 * npSpinStep))[0].Img != fr[0].Img {
		t.Fatal("Drehstellungen werden zwischengespeichert")
	}
	if d := os.Getenv("NP_PNG"); d != "" {
		b, _ := PNG(fr[0].Img)
		os.WriteFile(d+"/np-spin.png", b, 0o644)
	}
	v.Set(NowPlaying{Station: "WDR 2", Title: "Männer"}, t0)
	if len(v.Frames(t0)) != 1 {
		t.Fatal("mit Titel kein Ladekreisel")
	}
}

func TestNowPlayingClock(t *testing.T) {
	fs, _ := LoadFonts("/nicht/vorhanden.ttf")
	v := fs.NewNowPlayingView(128, 100)
	t0 := time.Date(2026, 10, 27, 10, 30, 0, 0, time.Local)
	v.Set(NowPlaying{Station: "WDR 2", Artist: "Herbert Grönemeyer", Title: "Männer"}, t0)
	if v.top != "10:30" {
		t.Fatalf("Uhrzeit erwartet, %q", v.top)
	}
	clock := v.Frames(t0.Add(5 * time.Second))[0].Img
	if v.Frames(t0.Add(10 * time.Second))[0].Img != clock {
		t.Fatal("innerhalb der 15 s kein neues Bild")
	}
	date := v.Frames(t0.Add(16 * time.Second))[0].Img
	if v.top != "Dienstag\n27. Oktober 2026" || date == clock {
		t.Fatalf("Datum erwartet, %q", v.top)
	}
	if d := os.Getenv("NP_PNG"); d != "" {
		b, _ := PNG(clock)
		os.WriteFile(d+"/np-uhr.png", b, 0o644)
		b, _ = PNG(date)
		os.WriteFile(d+"/np-datum.png", b, 0o644)
	}
}

func TestNowPlayingTitleOnly(t *testing.T) {
	fs, _ := LoadFonts("/nicht/vorhanden.ttf")
	v := fs.NewNowPlayingView(128, 100)
	t0 := time.Date(2026, 10, 27, 10, 30, 0, 0, time.Local)
	v.Set(NowPlaying{Station: "WDR 2", Artist: "Herbert Grönemeyer", Title: "Männer"}, t0)
	both := v.lines[1].top
	v.Set(NowPlaying{Station: "WDR 2", Title: "Männer"}, t0)
	if len(v.lines) != 1 || v.lines[0].top >= both {
		t.Fatal("ohne Interpret muss der Titel höher (mittig) stehen")
	}
	if d := os.Getenv("NP_PNG"); d != "" {
		b, _ := PNG(v.restImg())
		os.WriteFile(d+"/np-titel.png", b, 0o644)
	}
}
