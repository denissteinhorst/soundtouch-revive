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
	for i := 0; ; {
		f := s.Frames[i]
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
		timer := time.NewTimer(time.Until(until))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if !time.Now().Before(end) {
			return
		}
		i++
		if i >= len(s.Frames) {
			if !s.Loop {
				// letztes Bild stehen lassen, ohne erneut zu schreiben
				select {
				case <-ctx.Done():
				case <-time.After(time.Until(end)):
				}
				return
			}
			i = 0
		}
	}
}
