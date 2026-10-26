package display

import (
	"context"
	"image"
	"log"
	"sync"
	"time"
)

// Frame ist ein Bild einer Szene.
type Frame struct {
	Img *image.Gray
	Dur time.Duration // Anzeigedauer dieses Bildes; 0 = bis zum Szenenende
}

// Scene ist eine Folge von Bildern (ein Bild = Standbild, mehrere = Animation).
type Scene struct {
	Name    string
	Frames  []Frame
	Loop    bool          // Animation wiederholen, bis Total erreicht ist
	Total   time.Duration // Gesamtdauer; 0 = einmal alle Frames
	Restore bool          // am Ende den Displayinhalt von vorher zurückschreiben
	OnDone  func()        // wird nach dem Ende (auch bei Abbruch) aufgerufen
	// More liefert nach dem letzten Bild die nächsten Bilder (nahtlos, ohne Pause); nil oder leer = Ende.
	More func() []Frame
}

// Overlay zeigt Szenen an. Es schreibt NUR zu den Bildwechseln und liest/überschreibt nicht
// fortlaufend: Schreiben direkt nach Bose-Neuzeichnungen (Polling 10–50 ms) fiel in laufende
// SPI-Übertragungen des Treibers und hat den OLED-Controller abstürzen lassen (schwarz bis stromlos).
// Damit Bose im Standby nicht dazwischen zeichnet, schaltet der Aufrufer die Bose-Uhr ab.
type Overlay struct {
	FB     *FB
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// NewOverlay erzeugt ein Overlay.
func NewOverlay(fb *FB) *Overlay { return &Overlay{FB: fb} }

// Show startet eine Szene (eine laufende wird vorher beendet).
func (o *Overlay) Show(s Scene) {
	o.Stop()
	if len(s.Frames) == 0 {
		if s.OnDone != nil {
			s.OnDone()
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	o.mu.Lock()
	o.cancel, o.done = cancel, done
	o.mu.Unlock()
	go func() {
		defer close(done)
		o.run(ctx, s)
		o.mu.Lock()
		if o.done == done {
			o.cancel, o.done = nil, nil
		}
		o.mu.Unlock()
	}()
}

// Stop beendet die laufende Szene.
func (o *Overlay) Stop() {
	o.mu.Lock()
	cancel, done := o.cancel, o.done
	o.cancel, o.done = nil, nil
	o.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

// Running meldet, ob eine Szene läuft.
func (o *Overlay) Running() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.cancel != nil
}

// WaitBlank wartet (nur lesend, alle 200 ms), bis das Display schwarz ist.
func (o *Overlay) WaitBlank(max time.Duration) bool {
	end := time.Now().Add(max)
	for time.Now().Before(end) {
		if img, err := o.FB.Read(); err == nil {
			blank := true
			for _, v := range img.Pix {
				if v > 30 {
					blank = false
					break
				}
			}
			if blank {
				return true
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}

// guard prüft einmal pro Sekunde (nur lesend), ob Bose über unser Bild gezeichnet hat. Dann wird
// gewartet, bis Bose fertig ist (300 ms unverändert), und unser Bild einmal neu geschrieben –
// nie während einer laufenden Bose-Übertragung und höchstens einmal pro Sekunde.
func (o *Overlay) guard(ctx context.Context, img *image.Gray) {
	if o.FB.mem != nil {
		return // mmap-Modus: siehe watchMem
	}
	same, err := o.FB.Matches(img)
	if err != nil || same {
		return
	}
	a, err := o.FB.Read()
	if err != nil {
		return
	}
	select {
	case <-ctx.Done():
		return
	case <-time.After(300 * time.Millisecond):
	}
	b, err := o.FB.Read()
	if err != nil || !Equal(a, b) {
		return // Bose zeichnet noch – nächste Sekunde erneut prüfen
	}
	log.Printf("display: Bose hat gezeichnet, Bild erneut geschrieben")
	_ = o.FB.Write(img)
}

// watchMem hält im mmap-Modus unser Bild im Framebuffer-Speicher: Zeichnet Bose (ebenfalls per mmap),
// wird binnen ≤4 ms zurückkopiert – vor der verzögerten SPI-Übertragung des Treibers. Es entstehen
// dadurch keine zusätzlichen Übertragungen, nur Speicherzugriffe.
func (o *Overlay) watchMem(ctx context.Context, cur func() *image.Gray) {
	// eigener Thread mit hoher Priorität, damit Bildberechnungen (niedrige Priorität) den Wächter
	// nicht verzögern; endet die Goroutine, beendet Go auch den Thread.
	LockThreadPriority(-15)
	t := time.NewTicker(4 * time.Millisecond)
	defer t.Stop()
	n, k := 0, 0
	defer func() {
		if n > 0 {
			log.Printf("display: %d Bose-Neuzeichnungen überdeckt", n)
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			img := cur()
			if img == nil {
				continue
			}
			k++
			if o.FB.QuickDiffers(img) {
				_ = o.FB.Write(img)
				n++
			} else if k%12 == 0 { // alle ~50 ms vollständig vergleichen
				if same, _ := o.FB.Matches(img); !same {
					_ = o.FB.Write(img)
					n++
				}
			}
		}
	}
}

func (o *Overlay) run(ctx context.Context, s Scene) {
	if s.OnDone != nil {
		defer s.OnDone()
	}
	var before *image.Gray
	if s.Restore {
		if b, err := o.FB.Read(); err == nil {
			before = b
		}
	}
	total := s.Total
	if total == 0 {
		for _, f := range s.Frames {
			total += max(f.Dur, time.Second)
		}
	}
	end := time.Now().Add(total)
	log.Printf("display: Szene %q für %s", s.Name, total.Round(time.Second))
	defer func() {
		if before != nil {
			if err := o.FB.Write(before); err != nil {
				log.Printf("display: wiederherstellen: %v", err)
			}
		}
	}()
	var curMu sync.Mutex
	var curImg *image.Gray
	if o.FB.mem != nil {
		wctx, wcancel := context.WithCancel(ctx)
		defer wcancel()
		go o.watchMem(wctx, func() *image.Gray { curMu.Lock(); defer curMu.Unlock(); return curImg })
	}
	for i := 0; ; {
		f := s.Frames[i]
		curMu.Lock()
		curImg = f.Img
		curMu.Unlock()
		if err := o.FB.Write(f.Img); err != nil {
			log.Printf("display: %v", err)
			return
		}
		until := end
		if f.Dur > 0 && (len(s.Frames) > 1 || s.Loop) {
			if t := time.Now().Add(f.Dur); t.Before(until) {
				until = t
			}
		}
		for time.Now().Before(until) {
			wait := min(time.Second, time.Until(until))
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			if time.Until(until) > 400*time.Millisecond {
				o.guard(ctx, f.Img)
			}
		}
		if !time.Now().Before(end) {
			return
		}
		i++
		if i >= len(s.Frames) && s.More != nil {
			if nf := s.More(); len(nf) > 0 {
				s.Frames, i = nf, 0
				continue
			}
		}
		if i >= len(s.Frames) {
			if !s.Loop {
				// letztes Bild bis zum Ende stehen lassen (mit Wächter)
				for time.Now().Before(end) {
					select {
					case <-ctx.Done():
						return
					case <-time.After(min(time.Second, time.Until(end))):
					}
					o.guard(ctx, f.Img)
				}
				return
			}
			i = 0
		}
	}
}
