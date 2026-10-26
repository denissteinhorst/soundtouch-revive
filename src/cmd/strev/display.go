package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"soundtouch-revive/internal/display"
)

// runDisplay steuert das Display über die interne API von strev core.
//
//	strev display text [-s Sekunden] [-size px] [-valign top|center|bottom] [-invert] "Zeile 1" ["Zeile 2" …]
//	strev display png  [-s Sekunden] datei.png
//	strev display snapshot datei.png
//	strev display clear
func runDisplay(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Aufruf: strev display text|png|snapshot|clear …")
		os.Exit(2)
	}
	tok, err := os.ReadFile(tokenPath)
	if err != nil {
		log.Fatalf("strev core läuft nicht (kein Token): %v", err)
	}
	call := func(method, path, ctype string, body io.Reader) []byte {
		req, _ := http.NewRequest(method, "http://"+coreAddr+path, body)
		req.Header.Set("X-Strev-Token", strings.TrimSpace(string(tok)))
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
		if err != nil {
			log.Fatalf("strev core nicht erreichbar: %v", err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			log.Fatalf("Fehler %d: %s", resp.StatusCode, b)
		}
		return b
	}
	switch args[0] {
	case "text":
		fs := flag.NewFlagSet("text", flag.ExitOnError)
		sec := fs.Float64("s", 10, "Anzeigedauer in Sekunden")
		size := fs.Float64("size", 15, "Schriftgröße in Pixel")
		valign := fs.String("valign", "center", "top|center|bottom")
		invert := fs.Bool("invert", false, "dunkle Schrift auf hellem Grund")
		_ = fs.Parse(args[1:])
		t := display.Text{Valign: *valign, Invert: *invert}
		for _, l := range fs.Args() {
			t.Lines = append(t.Lines, display.Line{Text: l, Size: *size})
		}
		b, _ := json.Marshal(map[string]any{"text": t, "seconds": *sec})
		call(http.MethodPost, "/internal/display/text", "application/json", bytes.NewReader(b))
	case "layout":
		fs := flag.NewFlagSet("layout", flag.ExitOnError)
		sec := fs.Float64("s", 10, "Anzeigedauer in Sekunden")
		_ = fs.Parse(args[1:])
		if fs.NArg() != 1 {
			log.Fatal(`Aufruf: strev display layout [-s Sekunden] '{"elements":[…]}'`)
		}
		var l display.Layout
		if err := json.Unmarshal([]byte(fs.Arg(0)), &l); err != nil {
			log.Fatalf("Layout-JSON ungültig: %v", err)
		}
		b, _ := json.Marshal(map[string]any{"layout": l, "seconds": *sec})
		call(http.MethodPost, "/internal/display/layout", "application/json", bytes.NewReader(b))
	case "effect":
		fs := flag.NewFlagSet("effect", flag.ExitOnError)
		sec := fs.Int("s", 15, "Dauer in Sekunden")
		fps := fs.Int("fps", 12, "Bilder pro Sekunde (max. 15)")
		_ = fs.Parse(args[1:])
		if fs.NArg() != 1 {
			log.Fatal("Aufruf: strev display effect [-s Sekunden] [-fps n] matrix|matrix-clock")
		}
		b, _ := json.Marshal(map[string]any{"name": fs.Arg(0), "seconds": *sec, "fps": *fps})
		call(http.MethodPost, "/internal/display/effect", "application/json", bytes.NewReader(b))
	case "png":
		fs := flag.NewFlagSet("png", flag.ExitOnError)
		sec := fs.Float64("s", 10, "Anzeigedauer in Sekunden")
		_ = fs.Parse(args[1:])
		if fs.NArg() != 1 {
			log.Fatal("Aufruf: strev display png [-s Sekunden] datei.png")
		}
		f, err := os.Open(fs.Arg(0))
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		call(http.MethodPost, fmt.Sprintf("/internal/display/png?seconds=%g", *sec), "image/png", f)
	case "snapshot":
		if len(args) != 2 {
			log.Fatal("Aufruf: strev display snapshot datei.png")
		}
		if err := os.WriteFile(args[1], call(http.MethodGet, "/internal/display/snapshot", "", nil), 0o644); err != nil {
			log.Fatal(err)
		}
	case "clear":
		call(http.MethodPost, "/internal/display/clear", "", nil)
	case "renew":
		call(http.MethodPost, "/internal/session/renew", "", nil)
		fmt.Println("Neues Sitzungspasswort gesetzt – es wird jetzt 60 s im Display angezeigt.")
	default:
		log.Fatalf("unbekannt: %s", args[0])
	}
}
