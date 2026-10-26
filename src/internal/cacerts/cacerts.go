// Package cacerts bettet das Mozilla-CA-Bundle (https://curl.se/ca/cacert.pem) ein.
// Der CA-Store des Geräts ist von 2021 und kennt z. B. ISRG Root X1 nicht.
// Aktualisieren: cacert.pem neu herunterladen, gegen cacert.pem.sha256 prüfen, neu bauen.
package cacerts

import (
	"crypto/x509"
	_ "embed"
)

//go:embed cacert.pem
var bundle []byte

// Pool liefert einen CertPool mit allen Zertifikaten des Bundles.
func Pool() *x509.CertPool {
	p := x509.NewCertPool()
	p.AppendCertsFromPEM(bundle)
	return p
}
