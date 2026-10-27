package proxy

import (
	"bytes"
	"testing"
)

func icyBlock(s string) []byte {
	m := []byte(s)
	for len(m)%16 != 0 {
		m = append(m, 0)
	}
	return append([]byte{byte(len(m) / 16)}, m...)
}

func TestCopyICY(t *testing.T) {
	audio := bytes.Repeat([]byte("A"), 8)
	var src []byte
	src = append(src, audio...)
	src = append(src, icyBlock("StreamTitle='Herbert Grönemeyer - Männer';StreamUrl='';")...)
	src = append(src, audio...)
	src = append(src, 0) // leerer Block
	src = append(src, audio[:5]...)

	var titles []string
	var out bytes.Buffer
	n, _ := copyICY(&out, bytes.NewReader(src), 8, false, func(s string) { titles = append(titles, s) })
	if out.String() != "AAAAAAAAAAAAAAAAAAAAA" || n != 21 {
		t.Fatalf("Audio ohne Metadaten erwartet, bekam %q (%d)", out.String(), n)
	}
	if len(titles) != 1 || titles[0] != "Herbert Grönemeyer - Männer" {
		t.Fatalf("Titel: %q", titles)
	}
	out.Reset()
	copyICY(&out, bytes.NewReader(src), 8, true, nil)
	if !bytes.Equal(out.Bytes(), src) {
		t.Fatal("mit keep muss der Stream unverändert durchgehen")
	}
}

func TestStreamTitle(t *testing.T) {
	latin1 := []byte("StreamTitle='M\xe4nner';")
	if s, ok := streamTitle(latin1); !ok || s != "Männer" {
		t.Fatalf("Latin-1: %q", s)
	}
	if _, ok := streamTitle([]byte("StreamUrl='x';")); ok {
		t.Fatal("ohne StreamTitle")
	}
	if a, ti := SplitTitle("AC/DC - Back In Black - Live"); a != "AC/DC" || ti != "Back In Black - Live" {
		t.Fatalf("%q %q", a, ti)
	}
	if a, ti := SplitTitle("WDR 2 – Der Sender"); a != "" || ti != "WDR 2 – Der Sender" {
		t.Fatalf("%q %q", a, ti)
	}
}
