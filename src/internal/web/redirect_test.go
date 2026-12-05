package web

import (
	"net/http/httptest"
	"testing"
)

func TestRedirectHTTPS(t *testing.T) {
	h := RedirectHTTPS()
	for host, want := range map[string]string{
		"192.168.0.42":        "https://192.168.0.42/",
		"192.168.0.42:8088":   "https://192.168.0.42/",
		"soundtouch-10.local": "https://soundtouch-10.local/",
		"[fe80::1]:80":        "https://[fe80::1]/",
		"evil.example/x?y=1":  "",
		"a b":                 "",
		"<script>":            "",
		"":                    "",
	} {
		r := httptest.NewRequest("GET", "/presets?x=1", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		got := w.Header().Get("Location")
		if want == "" {
			if w.Code != 400 || got != "" {
				t.Errorf("%q: %d %q, erwartet 400", host, w.Code, got)
			}
			continue
		}
		if w.Code != 301 || got != want {
			t.Errorf("%q: %d %q, erwartet 301 %q", host, w.Code, got, want)
		}
	}
}
