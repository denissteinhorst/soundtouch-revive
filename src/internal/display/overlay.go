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
	Name   string
	Frames []Frame
	Loop   bool          // Animation wiederholen, bis Total erreicht ist
	Total  time.Duration // Gesamtdauer; 0 = einmal alle Frames
}

// Overlay zeigt Szenen über der Bose-Oberfläche an.
type Overlay struct {
	FB     *FB
	Tick   time.Duration // Prüfintervall für Bose-Neuzeichnungen
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// MinTick begrenzt Prüf- und Schreibrate auf höchstens 20 pro Sekunde. Ein 10-ms-Intervall hat das
// OLED-Panel (SPI) bei gleichzeitigen Bose-Neuzeichnungen zum Absturz gebracht (schwarz bis zum Neustart).
const MinTick = 50 * time.Millisecond

// NewOverlay mit 50-ms-Prüfintervall (20/s).
func NewOverlay(fb *FB) *Overlay { return &Overlay{FB: fb, Tick: MinTick} }

// Show startet eine Szene (eine laufende wird beendet und ihr Ausgangsbild wiederhergestellt).
func (o *Overlay) Show(s Scene) {
	o.Stop()
	if len(s.Frames) == 0 {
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
	}()
}

// Stop beendet die laufende Szene und stellt den Bose-Inhalt wieder her.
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
	bose, err := o.FB.Read()
	if err != nil {
		log.Printf("display: %v", err)
		return
	}
	bose = Clone(bose)
	total := s.Total
	if total == 0 {
		for _, f := range s.Frames {
			total += max(f.Dur, o.Tick)
		}
	}
	end := time.Now().Add(total)
	log.Printf("display: Szene %q für %s", s.Name, total.Round(time.Second))
	tick := o.Tick
	if tick < MinTick && o.FB.Path == "/dev/fb0" {
		tick = MinTick
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	defer func() {
		if err := o.FB.Write(bose); err != nil {
			log.Printf("display: wiederherstellen: %v", err)
		}
	}()
	i := 0
	for {
		f := s.Frames[i]
		if err := o.FB.Write(f.Img); err != nil {
			log.Printf("display: %v", err)
			return
		}
		frameEnd := end
		if f.Dur > 0 && len(s.Frames) > 1 {
			frameEnd = time.Now().Add(f.Dur)
		}
		for time.Now().Before(frameEnd) && time.Now().Before(end) {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if same, err := o.FB.Matches(f.Img); err == nil && !same {
					if cur, err := o.FB.Read(); err == nil {
						bose = cur // Bose hat neu gezeichnet: merken und sofort wieder überdecken
					}
					_ = o.FB.Write(f.Img)
				}
			}
		}
		if !time.Now().Before(end) {
			return
		}
		i++
		if i >= len(s.Frames) {
			if !s.Loop {
				// letztes Bild bis zum Ende stehen lassen
				i = len(s.Frames) - 1
				s.Frames[i].Dur = 0
				continue
			}
			i = 0
		}
	}
}
