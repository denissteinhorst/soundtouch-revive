// strev – soundtouch-revive: lokaler Ersatz für die Bose-Cloud auf dem SoundTouch.
//
//	strev core          BMX/Orion, Stream-Proxy, Preset-Abgleich (root, 127.0.0.1:8181)
//	strev web           HTTPS-Oberfläche (startet als root, bindet :443, läuft dann als nobody)
//	strev passwd        neues Sitzungspasswort erzeugen und im Display anzeigen bzw. vorlesen (über strev core)
//	strev fingerprint   SHA-256-Fingerabdruck des HTTPS-Zertifikats
//	strev display …     Text/Bild im Display anzeigen, Snapshot, löschen (über strev core)
//	strev version
package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"soundtouch-revive/internal/announce"
	"soundtouch-revive/internal/auth"
	"soundtouch-revive/internal/bose"
	"soundtouch-revive/internal/cacerts"
	"soundtouch-revive/internal/core"
	"soundtouch-revive/internal/display"
	"soundtouch-revive/internal/fw"
	"soundtouch-revive/internal/proxy"
	"soundtouch-revive/internal/web"
	"soundtouch-revive/internal/wifi"
)

var version = "dev"

const (
	baseDir   = "/mnt/nv/strev"
	tokenPath = "/var/volatile/strev/core.token"
	coreAddr  = "127.0.0.1:8181"
	nobodyUID = 65534
	nogroup   = 65534
)

func usage() {
	fmt.Fprintln(os.Stderr, "Aufruf: strev core|web|passwd|fingerprint|display|version")
	os.Exit(2)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	log.SetFlags(0)
	switch os.Args[1] {
	case "core":
		runCore(os.Args[2:])
	case "web":
		runWeb(os.Args[2:])
	case "passwd":
		runDisplay([]string{"renew"})
	case "fingerprint":
		runFingerprint()
	case "display":
		runDisplay(os.Args[2:])
	case "version":
		fmt.Println(version)
	default:
		usage()
	}
}

func runCore(args []string) {
	fs := flag.NewFlagSet("core", flag.ExitOnError)
	cfgPath := fs.String("config", filepath.Join(baseDir, "data/config.json"), "Konfiguration")
	iptables := fs.String("iptables", "/usr/sbin/iptables", "iptables (leer = keine Firewall-Steuerung)")
	hold := fs.Bool("bose-hold", false, "Bose-Zeichen-Thread während aller eigenen Szenen anhalten (blockierte BoseApp nach einiger Zeit, daher aus; der Einrichtungs-Bildschirm hält immer an)")
	bootSec := fs.Int("boot-screen", core.BootSeconds, "Boot-Bildschirm (Adresse + Sitzungspasswort) so viele Sekunden zeigen (0 = aus)")
	_ = fs.Parse(args)

	f := fw.New(*iptables)
	if err := f.Flush(); err != nil {
		log.Printf("fw: %v", err)
	}
	s := &core.Server{
		Base:       "http://" + coreAddr,
		BaseDir:    baseDir,
		ConfigPath: *cfgPath,
		Token:      auth.RandomToken(),
		Bose:       bose.New("http://127.0.0.1:8090"),
		Proxy:      proxy.New(f, cacerts.Pool(), "soundtouch-revive/"+version, 2),
		WiFi:       &wifi.Scanner{IP: "/sbin/ip", IW: "/usr/sbin/iw"},
	}
	if err := s.Load(); err != nil {
		log.Fatalf("config: %v", err)
	}
	if fb, err := display.OpenFB("/dev/fb0", "/sys/class/graphics/fb0"); err == nil {
		if err := fb.Map(); err != nil {
			log.Printf("display: mmap: %v", err)
		}
		// etwas höhere Priorität, damit das Zurückkopieren vor der SPI-Übertragung des Treibers liegt
		_ = syscall.Setpriority(syscall.PRIO_PROCESS, 0, -5)
		// zwei Go-Threads: Wächter (hohe Priorität) und Bildberechnung (niedrige) laufen getrennt,
		// der Kernel teilt die CPU nach Priorität (bei GOMAXPROCS=1 blockierte die Berechnung den Wächter)
		runtime.GOMAXPROCS(2)
		s.Display = display.NewOverlay(fb)
		// angehalten wird nur bei Szenen mit Hold (Einrichtungs-Bildschirm), mit -bose-hold bei allen
		s.Display.Hold = display.NewBoseHold()
		s.Display.HoldAll = *hold
		if s.Fonts, err = display.LoadFonts(display.DeviceFont); err != nil {
			log.Printf("display: Schrift: %v", err)
			s.Display = nil
		}
	} else {
		log.Printf("display: kein Framebuffer: %v", err)
	}
	// SoundTouch 10: kein LAN-Anschluss, Einrichtung und Wartung über das USB-Kabel
	if _, err := net.InterfaceByName("eth0"); err != nil {
		s.USB = true
		log.Printf("Gerät ohne LAN-Anschluss: Wartung über USB (usb0)")
	}
	if s.Display == nil {
		if v, err := announce.Load(); err != nil {
			log.Printf("ansage: %v", err)
		} else {
			s.Voice = v
			log.Printf("ansage: Adresse und Passwort werden auf Lauter + Leiser im Standby vorgelesen")
		}
	}
	if err := core.WriteToken(tokenPath, s.Token); err != nil {
		log.Fatalf("token: %v", err)
	}
	ln, err := net.Listen("tcp4", coreAddr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	go s.StartupSync(context.Background())
	if s.ResumeSession() {
		go s.BootScreen(context.Background(), 0) // nur Uhr-Wiederherstellung, kein erneuter Boot-Bildschirm
	} else {
		if _, err := s.RenewSession(); err != nil {
			log.Printf("session: %v", err)
		}
		go s.BootScreen(context.Background(), *bootSec)
	}
	go s.RadioLoop(context.Background())
	go s.KeyLoop(context.Background())
	go func() {
		for range time.Tick(30 * time.Second) {
			f.Resync()
		}
	}()
	log.Printf("core %s lauscht auf %s", version, coreAddr)
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.Serve(ln))
}

func runWeb(args []string) {
	fs := flag.NewFlagSet("web", flag.ExitOnError)
	addr := fs.String("listen", "0.0.0.0:443", "Adresse")
	redir := fs.String("http-redirect", "auto", "HTTP-Umleitung auf https (auto = 0.0.0.0:8088 bei Geräten ohne LAN, leer = aus)")
	idle := fs.Duration("idle", 15*time.Minute, "Sitzungs-Leerlauf (nur für Tests ändern)")
	_ = fs.Parse(args)

	cert, err := web.LoadOrCreateCert(filepath.Join(baseDir, "web/tls"), web.LocalNames())
	if err != nil {
		log.Fatalf("Zertifikat: %v", err)
	}
	ln, err := net.Listen("tcp4", *addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	// SoundTouch 10: Port 80 aus dem WLAN wird auf 8088 umgeleitet (strev-fw.sh), dort geht es weiter zu https
	if *redir == "auto" {
		*redir = ""
		if _, err := net.InterfaceByName("eth0"); err != nil {
			*redir = "0.0.0.0:8088"
		}
	}
	var rln net.Listener
	if *redir != "" {
		if rln, err = net.Listen("tcp4", *redir); err != nil {
			log.Printf("http-redirect: %v", err)
		}
	}
	// Rechte abgeben: ab hier als nobody (Go setzt die IDs für alle Threads)
	if os.Getuid() == 0 {
		if err := syscall.Setgroups([]int{}); err != nil {
			log.Fatalf("setgroups: %v", err)
		}
		if err := syscall.Setgid(nogroup); err != nil {
			log.Fatalf("setgid: %v", err)
		}
		if err := syscall.Setuid(nobodyUID); err != nil {
			log.Fatalf("setuid: %v", err)
		}
		if os.Getuid() != nobodyUID || os.Geteuid() != nobodyUID {
			log.Fatalf("Rechte konnten nicht abgegeben werden")
		}
	}
	s, err := web.New(filepath.Join(baseDir, "data/auth.json"), "http://"+coreAddr, tokenPath, version)
	if err != nil {
		log.Fatalf("web: %v", err)
	}
	s.Sessions.Idle = *idle
	if _, err := net.InterfaceByName("eth0"); err != nil {
		s.USB = true // SoundTouch 10: Login-Seite erklärt die Sprachansage statt des Displays
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		ErrorLog:          log.New(discard{}, "", 0), // TLS-Handshake-Fehler (Browserwarnungen) nicht loggen
	}
	if rln != nil {
		rs := &http.Server{Handler: web.RedirectHTTPS(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10,
			ErrorLog: log.New(discard{}, "", 0)}
		go func() { log.Printf("http-redirect: %v", rs.Serve(rln)) }()
		log.Printf("web: Umleitung http → https auf %s", rln.Addr())
	}
	log.Printf("web %s lauscht auf %s als uid %d, Zertifikat %s", version, *addr, os.Getuid(), web.Fingerprint(cert))
	log.Fatal(srv.ServeTLS(ln, "", ""))
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

func runFingerprint() {
	cert, err := tls.LoadX509KeyPair(filepath.Join(baseDir, "web/tls/cert.pem"), filepath.Join(baseDir, "web/tls/key.pem"))
	if err != nil {
		log.Fatalf("Zertifikat: %v", err)
	}
	fmt.Println(web.Fingerprint(cert))
}
