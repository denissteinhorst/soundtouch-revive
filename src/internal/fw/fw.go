// Package fw öffnet in der iptables-Kette STREV_OUT gezielt einzelne Ziele (IP:Port)
// für den Stream-Proxy. Alle anderen ausgehenden Verbindungen verwirft die OUTPUT-Kette.
// iptables wird nur mit Argumentlisten aufgerufen, nie über eine Shell.
package fw

import (
	"fmt"
	"log"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const Chain = "STREV_OUT"

// FW verwaltet die Freigaben mit Referenzzählung.
type FW struct {
	Bin    string        // Pfad zu iptables; leer = deaktiviert (Tests)
	Linger time.Duration // wie lange eine Freigabe nach dem Schließen bestehen bleibt
	mu     sync.Mutex
	active map[string]int
}

// New mit /usr/sbin/iptables.
func New(bin string) *FW {
	return &FW{Bin: bin, Linger: 30 * time.Second, active: map[string]int{}}
}

func ruleArgs(op string, ip net.IP, port int) []string {
	return []string{op, Chain, "-d", ip.String() + "/32", "-p", "tcp", "--dport", strconv.Itoa(port), "-j", "ACCEPT"}
}

func (f *FW) run(args ...string) error {
	if f.Bin == "" {
		return nil
	}
	out, err := exec.Command(f.Bin, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("iptables %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Flush leert die Kette (beim Start).
func (f *FW) Flush() error { return f.run("-F", Chain) }

// Allow gibt ip:port frei und liefert eine Funktion zum Zurücknehmen.
func (f *FW) Allow(ip net.IP, port int) (func(), error) {
	ip = ip.To4()
	if ip == nil {
		return nil, fmt.Errorf("nur IPv4 unterstützt")
	}
	key := net.JoinHostPort(ip.String(), strconv.Itoa(port))
	f.mu.Lock()
	if f.active[key] == 0 {
		if err := f.run(ruleArgs("-I", ip, port)...); err != nil {
			f.mu.Unlock()
			return nil, err
		}
	}
	f.active[key]++
	f.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			time.AfterFunc(f.Linger, func() { f.release(key, ip, port) })
		})
	}, nil
}

func (f *FW) release(key string, ip net.IP, port int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.active[key]--
	if f.active[key] <= 0 {
		delete(f.active, key)
		if err := f.run(ruleArgs("-D", ip, port)...); err != nil {
			log.Printf("fw: %v", err)
		}
	}
}

// Resync stellt aktive Freigaben wieder her, falls die Kette neu angelegt wurde
// (die Bose-Firewall schreibt bei Netzwechseln die ganze Filtertabelle neu).
func (f *FW) Resync() {
	if f.Bin == "" {
		return
	}
	out, err := exec.Command(f.Bin, "-S", Chain).CombinedOutput()
	if err != nil {
		return // Kette fehlt gerade, der Wächter in strev-boot.sh stellt sie her
	}
	have := string(out)
	f.mu.Lock()
	defer f.mu.Unlock()
	for key := range f.active {
		h, p, _ := net.SplitHostPort(key)
		port, _ := strconv.Atoi(p)
		if !strings.Contains(have, "-d "+h+"/32 -p tcp -m tcp --dport "+p+" ") {
			if err := f.run(ruleArgs("-I", net.ParseIP(h), port)...); err != nil {
				log.Printf("fw resync: %v", err)
			} else {
				log.Printf("fw resync: %s wiederhergestellt", key)
			}
		}
	}
}
