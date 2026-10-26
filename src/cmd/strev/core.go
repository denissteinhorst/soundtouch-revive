package main

import (
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"soundtouch-revive/internal/bmx"
)

func runCore(args []string) {
	fs := flag.NewFlagSet("core", flag.ExitOnError)
	listen := fs.String("listen", "127.0.0.1:8181", "Adresse (nur Loopback)")
	spike := fs.Bool("spike", false, "Machbarkeitstest: Station liefert die rohe streamUrl, /teststream leitet weiter")
	spikeStream := fs.String("spike-stream", "http://wdr-1live-live.icecast.wdr.de/wdr/1live/live/mp3/128/stream.mp3", "Ziel für /teststream")
	_ = fs.Parse(args)

	log.SetFlags(0)
	log.SetOutput(os.Stderr)
	base := "http://" + *listen

	mux := http.NewServeMux()
	mux.HandleFunc("GET /bmx/registry/v1/services", func(w http.ResponseWriter, r *http.Request) {
		bmx.WriteJSON(w, bmx.Registry(base))
	})
	mux.HandleFunc("GET /bmx/registry/v1/servicesAvailability", func(w http.ResponseWriter, r *http.Request) {
		bmx.WriteJSON(w, map[string]any{"services": []any{}})
	})
	mux.HandleFunc(bmx.OrionPath+"/token", func(w http.ResponseWriter, r *http.Request) {
		bmx.WriteJSON(w, bmx.Token())
	})
	mux.HandleFunc("GET "+bmx.OrionPath+"/station", func(w http.ResponseWriter, r *http.Request) {
		st, err := bmx.DecodeStation(r.URL.Query().Get("data"))
		if err != nil {
			log.Printf("station: %v", err)
			http.NotFound(w, r)
			return
		}
		if !*spike {
			http.NotFound(w, r)
			return
		}
		bmx.WriteJSON(w, bmx.NewPlayback(st.Name, st.StreamURL))
	})
	mux.HandleFunc("GET "+bmx.OrionPath, func(w http.ResponseWriter, r *http.Request) {
		bmx.WriteJSON(w, bmx.Service(base))
	})
	if *spike {
		mux.HandleFunc("GET /teststream", func(w http.ResponseWriter, r *http.Request) {
			spikeProxy(w, r, *spikeStream)
		})
	}

	ln, err := net.Listen("tcp4", *listen)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	log.Printf("core %s lauscht auf %s (spike=%v)", version, *listen, *spike)
	srv := &http.Server{Handler: logRequests(mux), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.Serve(ln))
}

// logRequests protokolliert jede Anfrage (ohne Header-Werte außer User-Agent).
func logRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.RawQuery
		if len(q) > 200 {
			q = q[:200] + "…"
		}
		log.Printf("req %s %s ?%s ua=%q", r.Method, r.URL.Path, q, r.UserAgent())
		h.ServeHTTP(w, r)
	})
}

// spikeProxy leitet einen Stream roh weiter (nur Machbarkeitstest).
func spikeProxy(w http.ResponseWriter, r *http.Request, target string) {
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	if v := r.Header.Get("Icy-MetaData"); v != "" {
		req.Header.Set("Icy-MetaData", v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("teststream: %v", err)
		http.Error(w, "upstream", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for k, v := range resp.Header {
		if strings.EqualFold(k, "Content-Type") || strings.HasPrefix(strings.ToLower(k), "icy-") {
			w.Header()[k] = v
		}
	}
	w.WriteHeader(resp.StatusCode)
	n, err := io.Copy(w, resp.Body)
	log.Printf("teststream beendet nach %d Byte: %v", n, err)
}
