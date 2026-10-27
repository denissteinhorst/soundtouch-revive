// Package proxy holt Radiostreams vom Sender und reicht sie an den lokalen Player weiter.
// Jeder Verbindungsaufbau löst den Hostnamen selbst auf, gibt genau diese IP:Port in der
// Firewall frei und verbindet sich mit genau dieser IP. TLS prüft gegen das eingebettete
// Mozilla-CA-Bundle (nicht gegen den veralteten CA-Store des Geräts).
package proxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"soundtouch-revive/internal/fw"
)

// Proxy für Radiostreams.
type Proxy struct {
	FW        *fw.FW
	Roots     *x509.CertPool
	UserAgent string
	sem       chan struct{}
}

// New mit höchstens maxStreams gleichzeitigen Upstreams.
func New(f *fw.FW, roots *x509.CertPool, ua string, maxStreams int) *Proxy {
	return &Proxy{FW: f, Roots: roots, UserAgent: ua, sem: make(chan struct{}, maxStreams)}
}

// Playable sind die Content-Types, die der Player abspielt.
var Playable = []string{"audio/mpeg", "audio/mp3", "audio/aac", "audio/aacp", "audio/x-aac", "audio/ogg", "application/ogg", "audio/mp4"}

func isPlayable(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	for _, p := range Playable {
		if ct == p {
			return true
		}
	}
	return false
}

type releaseConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *releaseConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.release)
	return err
}

func (p *Proxy) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, ps, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(ps)
	if err != nil {
		return nil, err
	}
	var ip net.IP
	if parsed := net.ParseIP(host); parsed != nil {
		ip = parsed.To4()
	} else {
		ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
		if err != nil {
			return nil, fmt.Errorf("DNS-Auflösung von %s fehlgeschlagen: %w", host, err)
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("keine IPv4-Adresse für %s", host)
		}
		ip = ips[0].To4()
	}
	if ip == nil {
		return nil, fmt.Errorf("keine IPv4-Adresse für %s", host)
	}
	release, err := p.FW.Allow(ip, port)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	conn, err := d.DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), ps))
	if err != nil {
		release()
		return nil, err
	}
	return &releaseConn{Conn: conn, release: release}, nil
}

// Hop ist ein Schritt der Weiterleitungskette.
type Hop struct {
	URL    string `json:"url"`
	Status int    `json:"status"`
}

func (p *Proxy) client(chain *[]Hop) *http.Client {
	tr := &http.Transport{
		DialContext:           p.dial,
		TLSClientConfig:       &tls.Config{RootCAs: p.Roots, MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2:     false,
		DisableKeepAlives:     true,
		ResponseHeaderTimeout: 15 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		DisableCompression:    true,
		Proxy:                 nil,
	}
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("zu viele Weiterleitungen (mehr als 5)")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("Weiterleitung auf unzulässiges Schema %q", req.URL.Scheme)
			}
			if req.URL.Hostname() == "" {
				return errors.New("Weiterleitung ohne Hostname")
			}
			if req.Response != nil {
				*chain = append(*chain, Hop{URL: via[len(via)-1].URL.String(), Status: req.Response.StatusCode})
			}
			return nil
		},
	}
}

// open ruft rawURL ab, folgt Weiterleitungen und löst eine Ebene Playlist (m3u/pls) auf.
func (p *Proxy) open(ctx context.Context, rawURL string, icy string, chain *[]Hop) (*http.Response, error) {
	for depth := 0; depth < 2; depth++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", p.UserAgent)
		req.Header.Set("Accept", "*/*")
		if icy != "" {
			req.Header.Set("Icy-MetaData", icy)
		}
		resp, err := p.client(chain).Do(req)
		if err != nil {
			return nil, err
		}
		*chain = append(*chain, Hop{URL: resp.Request.URL.String(), Status: resp.StatusCode})
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("Sender antwortet mit HTTP %d", resp.StatusCode)
		}
		ct := strings.ToLower(resp.Header.Get("Content-Type"))
		path := strings.ToLower(resp.Request.URL.Path)
		isList := strings.Contains(ct, "mpegurl") || strings.Contains(ct, "scpls") ||
			strings.HasSuffix(path, ".m3u") || strings.HasSuffix(path, ".m3u8") || strings.HasSuffix(path, ".pls")
		if !isList {
			return resp, nil
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
		if bytes.Contains(body, []byte("#EXT-X-")) {
			return nil, errors.New("HLS-Streams werden nicht unterstützt")
		}
		next := firstURL(body)
		if next == "" {
			return nil, errors.New("Playlist enthält keine Stream-Adresse")
		}
		rawURL = next
	}
	return nil, errors.New("verschachtelte Playlists werden nicht unterstützt")
}

func firstURL(body []byte) string {
	sc := bufio.NewScanner(bytes.NewReader(body))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if i := strings.Index(line, "="); i > 0 && strings.HasPrefix(strings.ToLower(line), "file") {
			line = strings.TrimSpace(line[i+1:])
		}
		if u, err := url.Parse(line); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			return line
		}
	}
	return ""
}

// Serve streamt rawURL an den Player. Metadaten (ICY) werden beim Sender immer angefordert; onMeta
// erhält jeden neuen StreamTitle (z. B. „Interpret - Titel“). Der Player bekommt sie nur, wenn er
// sie selbst angefordert hat.
func (p *Proxy) Serve(w http.ResponseWriter, r *http.Request, rawURL string, onMeta func(string)) {
	select {
	case p.sem <- struct{}{}:
		defer func() { <-p.sem }()
	default:
		http.Error(w, "zu viele gleichzeitige Streams", http.StatusServiceUnavailable)
		return
	}
	var chain []Hop
	resp, err := p.open(r.Context(), rawURL, "1", &chain)
	if err != nil {
		log.Printf("stream %s: %v", hostOf(rawURL), err)
		http.Error(w, "Sender nicht erreichbar", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	metaint, _ := strconv.Atoi(resp.Header.Get("icy-metaint"))
	keep := r.Header.Get("Icy-MetaData") == "1"
	for k, v := range resp.Header {
		lk := strings.ToLower(k)
		if lk == "icy-metaint" && !keep {
			continue
		}
		if lk == "content-type" || strings.HasPrefix(lk, "icy-") || strings.HasPrefix(lk, "ice-") {
			w.Header()[k] = v
		}
	}
	w.WriteHeader(http.StatusOK)
	start := time.Now()
	var n int64
	if metaint > 0 && metaint <= 1<<20 {
		n, err = copyICY(flushWriter{w}, resp.Body, metaint, keep, onMeta)
	} else {
		n, err = io.Copy(flushWriter{w}, resp.Body)
	}
	log.Printf("stream %s beendet nach %s, %d KB (%v)", hostOf(rawURL), time.Since(start).Round(time.Second), n/1024, err)
}

type flushWriter struct{ w http.ResponseWriter }

func (f flushWriter) Write(b []byte) (int, error) {
	n, err := f.w.Write(b)
	if fl, ok := f.w.(http.Flusher); ok {
		fl.Flush()
	}
	return n, err
}

func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Host
	}
	return "?"
}

// Result ist das Ergebnis eines Stream-Tests.
type Result struct {
	OK          bool   `json:"ok"`
	Message     string `json:"message"`
	ContentType string `json:"contentType"`
	Bitrate     string `json:"bitrate"`
	IcyName     string `json:"icyName"`
	TLS         string `json:"tls"`
	Chain       []Hop  `json:"chain"`
	Bytes       int    `json:"bytes"`
	Millis      int64  `json:"millis"`
}

// Test ruft rawURL ab und liest die ersten 32 KB.
func (p *Proxy) Test(ctx context.Context, rawURL string) Result {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	start := time.Now()
	var res Result
	resp, err := p.open(ctx, rawURL, "", &res.Chain)
	res.Millis = time.Since(start).Milliseconds()
	if err != nil {
		res.Message = "Nicht abspielbar: " + err.Error()
		return res
	}
	defer resp.Body.Close()
	res.ContentType = resp.Header.Get("Content-Type")
	res.Bitrate = resp.Header.Get("icy-br")
	res.IcyName = resp.Header.Get("icy-name")
	if resp.TLS != nil {
		res.TLS = tls.VersionName(resp.TLS.Version) + ", " + tls.CipherSuiteName(resp.TLS.CipherSuite)
	}
	n, _ := io.ReadFull(resp.Body, make([]byte, 32<<10))
	res.Bytes = n
	res.Millis = time.Since(start).Milliseconds()
	switch {
	case !isPlayable(res.ContentType):
		res.Message = "Nicht abspielbar: unbekanntes Format (" + res.ContentType + ")."
	case n < 4096:
		res.Message = "Nicht abspielbar: der Sender liefert keine Audiodaten."
	default:
		res.OK = true
		res.Message = "Stream ist abspielbar."
	}
	return res
}
