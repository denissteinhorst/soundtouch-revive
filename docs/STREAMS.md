# Standard-Sender und Stream-Tests

Die Standardbelegung (Vorgabe des Nutzers, 26.10.2026) besteht aus den offiziellen Stream-Adressen der Sender bzw. ihrer Stream-Dienstleister, ohne TuneIn oder andere Verzeichnisse.

| Taste | Sender | URL |
|---|---|---|
| 1 | Radio Duisburg | `https://stream.lokalradio.nrw/444zbw3` |
| 2 | Radio Oberhausen | `https://stream.lokalradio.nrw/444zcvj` |
| 3 | Radio Hamburg | `https://stream.radiohamburg.de/live/mp3-192/linkradiohamburg/` |
| 4 | 1LIVE | `https://wdr-1live-live.icecastssl.wdr.de/wdr/1live/live/mp3/128/stream.mp3` |
| 5 | 1LIVE DIGGI | `https://wdr-1live-diggi.icecastssl.wdr.de/wdr/1live/diggi/mp3/128/stream.mp3` |
| 6 | Simulator Radio | `https://simulatorradio.stream/stream.mp3` |

## Testergebnis vom Gerät (Button „Testen“, 26.10.2026)
Getestet hat der Stream-Proxy auf dem Gerät (`strev core`), also über denselben Weg, den auch die Wiedergabe nimmt. Tokens in Weiterleitungs-URLs sind gekürzt.

| Taste | HTTP-Weg | Format | Bitrate | TLS | Dauer bis Audio |
|---|---|---|---|---|---|
| 1 | 302 lokalradio.nrw → 302 frontend.streamonkey.net → 200 edgeNN.streamonkey.net | audio/mpeg | 128 | TLS 1.3, CHACHA20-POLY1305 | 1,8 s |
| 2 | 302 lokalradio.nrw → 302 frontend.streamonkey.net → 200 edgeNN.streamonkey.net | audio/mpeg | 128 | TLS 1.3, CHACHA20-POLY1305 | 1,1 s |
| 3 | 302 stream.radiohamburg.de → 200 rhh.streamabc.net | audio/mpeg | (192, kein icy-br) | TLS 1.3, CHACHA20-POLY1305 | 1,0 s |
| 4 | 302 icecastssl.wdr.de → 200 dNNN.rndfnk.com | audio/mpeg | 128 | TLS 1.3, CHACHA20-POLY1305 | 0,6 s |
| 5 | 302 icecastssl.wdr.de → 200 dNNN.rndfnk.com | audio/mpeg | 128 | TLS 1.3, CHACHA20-POLY1305 | 0,4 s |
| 6 | 200 simulatorradio.stream | audio/mpeg | 320 | TLS 1.3, AES-256-GCM | 1,2 s |

Alle Sender erreichen den Lautsprecher (über den Proxy) als MP3.

## HTTPS-Entscheidung
- **Befund:** Der CA-Store des Geräts stammt von 2021 und enthält weder ISRG Root X1 (Let's Encrypt) noch USERTrust RSA. Im Machbarkeitstest hat der Bose-Player einen HTTPS-Stream (1LIVE) zwar direkt abgespielt. Für andere Zertifikatsketten ist das aber nicht gesichert (siehe `research/MACHBARKEIT.md`).
- **Entscheidung:** Kein HTTP-Fallback und kein „Unsicher“-Modus. Der Player holt **jeden** Stream über den lokalen Proxy (`http://127.0.0.1:8181/stream/<n>`). Der Proxy spricht mit dem Sender per Go-TLS (TLS 1.2/1.3) und prüft gegen das eingebettete, aktuelle Mozilla-CA-Bundle (`src/internal/cacerts/cacert.pem`). Damit spielen HTTPS-Streams unabhängig vom Alter der Firmware. Den Proxy braucht es ohnehin, damit die Egress-Firewall nur genau die Sender-IP freigeben kann.
- **Weiterleitungen:** Die Sender leiten auf wechselnde Edge-Server mit Session-Tokens weiter (bis zu 2 Hops). Der Proxy folgt höchstens 5 Weiterleitungen und gibt jede Ziel-IP einzeln in der Firewall frei.
- **Nicht unterstützt:** HLS (`.m3u8` mit `#EXT-X-`), verschachtelte Playlists und Server, die nicht mit HTTP antworten (alte SHOUTcast-Server mit `ICY 200 OK`). `.m3u`/`.pls` mit einer direkten Adresse werden aufgelöst.

## CA-Bundle aktualisieren
```
curl -o src/internal/cacerts/cacert.pem https://curl.se/ca/cacert.pem
curl -s https://curl.se/ca/cacert.pem.sha256          # muss zu shasum -a 256 src/internal/cacerts/cacert.pem passen
scripts/build.sh && scripts/install.sh --keep-password
```
