package proxy

import (
	"bytes"
	"io"
	"strings"
	"unicode/utf8"
)

// copyICY kopiert einen Stream mit eingebetteten ICY-Metadaten (alle metaint Audio-Bytes ein
// Längenbyte ×16, danach der Metadatenblock). keep = Metadaten an den Player weiterreichen (er hat
// sie selbst angefordert), sonst werden sie entfernt. onMeta erhält jeden StreamTitle.
func copyICY(dst io.Writer, src io.Reader, metaint int, keep bool, onMeta func(string)) (int64, error) {
	buf := make([]byte, 32<<10)
	meta := make([]byte, 255*16)
	var n int64
	audio := metaint // Audio-Bytes bis zum nächsten Metadatenblock
	for {
		if audio == 0 {
			var l [1]byte
			if _, err := io.ReadFull(src, l[:]); err != nil {
				return n, err
			}
			m := meta[:int(l[0])*16]
			if _, err := io.ReadFull(src, m); err != nil {
				return n, err
			}
			if keep {
				if _, err := dst.Write(append(l[:], m...)); err != nil {
					return n, err
				}
				n += int64(1 + len(m))
			}
			if len(m) > 0 && onMeta != nil {
				if t, ok := streamTitle(m); ok {
					onMeta(t)
				}
			}
			audio = metaint
			continue
		}
		r, err := src.Read(buf[:min(len(buf), audio)])
		if r > 0 {
			if _, werr := dst.Write(buf[:r]); werr != nil {
				return n, werr
			}
			n += int64(r)
			audio -= r
		}
		if err != nil {
			return n, err
		}
	}
}

// streamTitle liest StreamTitle='…'; aus einem Metadatenblock. Nicht-UTF-8 gilt als Latin-1.
func streamTitle(m []byte) (string, bool) {
	m = bytes.TrimRight(m, "\x00")
	const key = "StreamTitle='"
	i := bytes.Index(m, []byte(key))
	if i < 0 {
		return "", false
	}
	v := m[i+len(key):]
	if j := bytes.Index(v, []byte("';")); j >= 0 {
		v = v[:j]
	} else {
		v = bytes.TrimSuffix(v, []byte("'"))
	}
	s := string(v)
	if !utf8.Valid(v) {
		r := make([]rune, len(v))
		for k, b := range v {
			r[k] = rune(b)
		}
		s = string(r)
	}
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s), true
}

// SplitTitle teilt „Interpret - Titel“ auf; ohne Trenner ist alles Titel.
func SplitTitle(s string) (artist, title string) {
	if a, t, ok := strings.Cut(s, " - "); ok {
		return strings.TrimSpace(a), strings.TrimSpace(t)
	}
	return "", strings.TrimSpace(s)
}
