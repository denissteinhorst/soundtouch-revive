package display

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// BoseHold hält den Zeichen-Thread der Bose-Oberfläche (BoseApp, Thread „ViewManagerTask“) an,
// solange eine eigene Szene läuft. Dann zeichnet Bose nicht mehr ins Display, und es gibt kein
// Rennen mit der verzögerten SPI-Übertragung mehr (der Wächter verlor es in ~20 % der Fälle:
// Kernel ohne Preemption, Lücken bis 46 ms – sichtbar als Flackern).
//
// Gemessen: 300 s angehalten im Standby und 40 s während der Wiedergabe – BoseApp bleibt stabil,
// API, Tasten, Lautstärke und Senderwechsel funktionieren, nur die Anzeige steht. Danach zeichnet
// Bose sofort weiter.
//
// Technik: ptrace (PTRACE_SEIZE + PTRACE_INTERRUPT) hält nur diesen einen Thread an, nicht den
// Prozess. Endet strev (auch durch Absturz oder SIGKILL), gibt der Kernel den Thread automatisch
// frei. Alle ptrace-Aufrufe laufen auf einem festen Betriebssystem-Thread (Vorgabe des Kernels).
type BoseHold struct {
	ch     chan holdReq
	frozen atomic.Bool
}

// Frozen meldet, ob der Bose-Zeichen-Thread gerade angehalten ist.
func (h *BoseHold) Frozen() bool { return h != nil && h.frozen.Load() }

type holdReq struct {
	delta int
	done  chan struct{}
}

// holdGrace: so lange bleibt der Thread nach dem Ende einer Szene noch angehalten, damit beim
// Wechsel zur nächsten Szene keine Lücke entsteht, in der Bose zeichnet.
const holdGrace = 400 * time.Millisecond

// NewBoseHold startet den Halter. Auf Systemen ohne BoseApp bleibt er wirkungslos.
func NewBoseHold() *BoseHold {
	h := &BoseHold{ch: make(chan holdReq)}
	go h.loop()
	return h
}

// Acquire hält Bose an (zählend) und kehrt zurück, wenn der Thread steht.
func (h *BoseHold) Acquire() {
	if h == nil {
		return
	}
	d := make(chan struct{})
	h.ch <- holdReq{1, d}
	<-d
}

// Release gibt eine Anforderung zurück; nach der letzten läuft Bose nach holdGrace weiter.
func (h *BoseHold) Release() {
	if h == nil {
		return
	}
	d := make(chan struct{})
	h.ch <- holdReq{-1, d}
	<-d
}

func (h *BoseHold) loop() {
	runtime.LockOSThread() // ptrace: alle Aufrufe vom selben Thread; der Thread endet nie
	n, tid := 0, 0
	var thaw <-chan time.Time
	check := time.NewTicker(5 * time.Second)
	defer check.Stop()
	freeze := func() {
		t := findThread("BoseApp", "ViewManagerTask")
		if t == 0 {
			log.Printf("display: Bose-Zeichen-Thread nicht gefunden, nur Wächter")
			return
		}
		if err := ptraceStop(t); err != nil {
			log.Printf("display: Bose anhalten: %v", err)
			return
		}
		tid = t
		h.frozen.Store(true)
	}
	for {
		select {
		case r := <-h.ch:
			n += r.delta
			if n > 0 {
				thaw = nil
				if tid == 0 {
					freeze()
				}
			} else {
				n = 0
				thaw = time.After(holdGrace)
			}
			close(r.done)
		case <-thaw:
			thaw = nil
			if tid != 0 {
				h.frozen.Store(false)
				if err := ptraceRelease(tid); err != nil {
					log.Printf("display: Bose freigeben: %v", err)
				}
				tid = 0
			}
		case <-check.C:
			// BoseApp neu gestartet → der neue Thread ist nicht angehalten
			if n > 0 && tid != 0 {
				if _, err := os.Stat("/proc/" + strconv.Itoa(tid)); err != nil {
					h.frozen.Store(false)
					tid = 0
					freeze()
				}
			}
		}
	}
}

// findThread sucht im Prozess proc den Thread mit dem Namen thread; 0 = nicht gefunden.
func findThread(proc, thread string) int {
	dirs, _ := filepath.Glob("/proc/[0-9]*/comm")
	for _, c := range dirs {
		b, err := os.ReadFile(c)
		if err != nil || strings.TrimSpace(string(b)) != proc {
			continue
		}
		tasks, _ := filepath.Glob(filepath.Join(filepath.Dir(c), "task/[0-9]*/comm"))
		for _, t := range tasks {
			if b, err := os.ReadFile(t); err == nil && strings.TrimSpace(string(b)) == thread {
				id, _ := strconv.Atoi(filepath.Base(filepath.Dir(t)))
				return id
			}
		}
	}
	return 0
}
