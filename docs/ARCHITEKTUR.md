# Architektur

## Überblick
```
Heimnetz ──HTTPS :443──► strev web  (uid nobody)  ──Loopback + Token──►  strev core (root, nur 127.0.0.1:8181)
Heimnetz ──SSH  :22 ───► sshd (nur mit Wartungs-Stick, ohne Passwort)          ├─ BMX-Registry + Orion (LOCAL_INTERNET_RADIO)
                                                                                 ├─ Cloud-Stubs (marge/stats/updates → 404)
Preset-Taste ─► BoseApp ─► GET …/orion/station?data=… ─► core ─► streamUrl = http://127.0.0.1:8181/stream/<n>
                                                                                 ├─ Stream-Proxy → Sender (Go-TLS, Mozilla-CAs)
                                                                                 ├─ iptables STREV_OUT: genau IP:Port des Senders
                                                                                 └─ Preset-Abgleich (/storePreset), WLAN (/addWirelessProfile, iw)
```

## Warum so
- **Presets:** Ein Preset ist ein `ContentItem` mit `source="LOCAL_INTERNET_RADIO"`, `type="stationurl"` und `location="/station?data=<base64 JSON {name,imageUrl,streamUrl}>"`. Beim Tastendruck löst BoseApp die Location relativ zur Orion-`baseUrl` aus der BMX-Registry auf. Die Registry-Adresse steht in `/mnt/nv/OverrideSdkPrivateCfg.xml` und zeigt auf `core`. Den Display-Text liefert `itemName`. Gespeichert wird über die offizielle lokale API `POST :8090/storePreset`. Das wirkt sofort, ohne Neustart.
- **Kein Eingriff ins Root-FS:** Das Root-FS bleibt read-only und unverändert. Alles liegt auf der beschreibbaren Partition `/mnt/nv`. Der Autostart läuft über `/mnt/nv/rc.local`, das Bose selbst aus `/etc/init.d/shelby_local` (S97) aufruft. Systemdateien (`/etc/hosts`, `/etc/ntpservers.txt`, `update_iptables`) werden nur zur Laufzeit per Bind-Mount überlagert.
- **Nicht als root:** Die Weboberfläche bindet Port 443 als root und gibt die Rechte sofort an `nobody` ab (Go `syscall.Setuid` gilt für alle Threads). Schreibende Aktionen gehen über die interne API an `core` (Loopback, zufälliges Token pro Start in tmpfs).
- **Statische Go-Binary, nur Standardbibliothek:** Auf dem Gerät gibt es weder Python noch Lua, und Perl ist kaputt. BusyBox-httpd kann kein TLS. Die Binary (≈10 MB, ARMv7 hf) belegt im Betrieb zusammen ≈10–13 MB RAM.

## Isolation (keine Verbindungen nach außen)
Drei Schichten:
1. **Egress-Firewall (OUTPUT):** erlaubt sind lo, Antworten (ESTABLISHED/RELATED), private Netze (Heimnetz, DNS zum Router, mDNS, SSDP, USB-Setup-Netz 203.0.113.0/24), NTP (UDP 123) nur zu den drei PTB-Zeitservern und die Kette `STREV_OUT`, die `core` für genau die gerade abgespielte Sender-IP:Port füllt. Alles andere wird verworfen. Weil der Kernel kein `owner`-Match hat, wird nicht nach Prozess gefiltert, sondern nach Ziel. Den Hostnamen des Senders löst der Proxy selbst auf.
2. **`/etc/hosts`** (Bind-Mount): 70+ Cloud-Hostnamen (Bose, AWS-IoT, Alexa, Spotify, Pandora, Deezer, iHeart, SiriusXM, TuneIn, Apple), gewonnen per `strings` aus den Bose-Programmen, zeigen auf 127.0.0.1. NTP-Pool-Namen (auch `*.bose.pool.ntp.org`) zeigen auf die PTB. So entstehen weder DNS-Anfragen noch Verbindungsversuche.
3. **Override der Cloud-URLs** (marge, stats, swUpdate, bmx) auf `core`. BoseApp bekommt schnelle lokale 404 statt Timeouts.

Eingehend lässt die Bose-eigene Firewall nur das **eigene Subnetz** zu. IPv6 gibt es im Kernel nicht. Spotify Connect und Alexa funktionieren dadurch nicht mehr (gewollt). Bluetooth, AUX, AirPlay (lokal) und die Fernbedienung bleiben unberührt.

## Persistenz: was Bose überschreiben würde und was dagegen hilft
| Bose-Mechanismus | Wirkung ohne Gegenmaßnahme | Gegenmaßnahme |
|---|---|---|
| Prozess `Firewall` → `update_iptables` bei jedem Netzwechsel | ersetzt die ganze Filtertabelle, Egress-Regeln weg | eigene Fassung per Bind-Mount: Original + eine Zeile, die `strev-fw.sh print` einfügt. Bose setzt unsere Regeln damit selbst mit. Zusätzlich prüft der Wächter alle 30 s |
| BoseApp liest SdkPrivateCfg | Cloud-URLs | Override in `/mnt/nv`, bei jedem Boot aus `/mnt/nv/strev/etc` neu geschrieben, Wächter |
| ClockSync NTP | Bose-NTP-Pool | Bind-Mount `ntpservers.txt` (PTB), `hosts`, Firewall |
| NetManager-Auto-Umschaltung | – | LAN hat Vorrang, ohne Kabel wird ein gespeichertes WLAN genutzt (Bose-Verhalten, unverändert) |
| USB-Stick mit `remote_services` startet sshd **und** telnetd | Telnet ohne Verschlüsselung | Wächter beendet telnetd sofort und sshd, sobald der Stick fehlt. SSH ohne Passwort (nur mit Stick, nur LAN) |
| Firmware-Update | würde das Root-FS ersetzen | `swUpdateUrl` lokal, Cloud-Hosts gesperrt, Egress-DROP, Port 17008 eingehend gesperrt (Bose) |
| Langes Drücken einer Preset-Taste | speichert den laufenden Inhalt auf der Taste | erlaubt. Beim nächsten Start oder Speichern setzt `core` die Web-Belegung wieder (die Weboberfläche ist Master) |
| Factory Reset | Bose-Konfiguration weg | `scripts/install.sh` erneut ausführen |

## WLAN
- Liste: `iw dev wlan0 scan`. Bei gestecktem LAN schaltet die Firmware wlan0 ab und verweigert den eigenen Scan (`error="ethernetConnected"`), deshalb wird wlan0 für den Scan kurz eingeschaltet.
- Hinzufügen: `POST :8090/addWirelessProfile` mit `<AddWirelessProfile timeout="30"><profile ssid password securityType/></AddWirelessProfile>`. Die Firmware testet die Verbindung wirklich. Bei gestecktem LAN lehnt sie das Speichern ab (`ADD_PROFILE_ETHERNET_PLUGGED_IN`), und NetManager schaltet ein abgeschaltetes eth0 nach ≈2 s selbst wieder ein. `core` hält eth0 deshalb während des Tests (≈1 min) im 300-ms-Takt aus und schaltet es danach garantiert wieder ein (Timer, Marker-Datei, zusätzlich der Wächter).
- Nach dem Test wartet `core`, bis eth0 wieder eine IP hat und die Firmware LAN meldet (nach 30 s wird eth0 einmal neu eingeschaltet), und prüft dann mit `strev-fw.sh input` die INPUT-Regeln der Bose-Firewall. Fehlt die ACCEPT-Regel für das Subnetz, wird `update_iptables eth0 wlan0` ausgeführt. Ohne diese Regel ist die Oberfläche aus dem Heimnetz nicht erreichbar, Radio läuft aber weiter. Der Wächter in `strev-boot.sh` macht dieselbe Prüfung alle 30 s. Ablauf und Ergebnis stehen in `/mnt/nv/strev/wifitest.log` (übersteht einen Neustart, höchstens 32 KB, ohne Passwörter und SSIDs).
- Oberfläche: `app.js` schickt den Test per `fetch` (`X-Strev-Async: 1`, Antwort JSON statt Redirect) und lädt erst neu, wenn `GET /wlan/status` zweimal hintereinander antwortet und kein Test mehr läuft, danach folgen 3 s Puffer.
- Gespeicherte WLANs: `core` liest die SSIDs aus `/mnt/nv/BoseApp-Persistence/1/NetworkProfiles.xml` (nie die Passwörter). Entfernen: Die Firmware hat dafür keine API. „Entfernen“/„Alle entfernen“ merkt die SSIDs in `core` vor (`POST /internal/wifi/forget`, nur im RAM). „Übernehmen & neu starten“ in der Leiste unten speichert zuerst die Sender (`presetsSave`) und ruft dann `POST /internal/wifi/apply` auf: `core` entfernt alle vorgemerkten `<profile …/>`-Zeilen in einem Schritt (übrige Bytes unverändert, Sicherung in `/mnt/nv/strev/backup/`) und startet das Gerät neu, weil NetManager die Datei nur beim Start liest und nur bei Änderungen schreibt (getestet).
- Das Gerät unterstützt nur 2,4 GHz und WPA/WPA2 (kein WPA3).

## Dateien auf dem Gerät
```
/mnt/nv/rc.local                          Notschalter + Wächter für den Stick, ruft strev-boot.sh
/mnt/nv/strev_aus                         (nur wenn Notschalter aktiv)
/mnt/nv/OverrideSdkPrivateCfg.xml         Cloud-URLs → core (bei jedem Boot neu)
/mnt/nv/strev/bin/strev                   Go-Binary
/mnt/nv/strev/bin/strev-boot.sh           Bind-Mounts, Firewall, Dienste, Wächter
/mnt/nv/strev/bin/strev-fw.sh             Egress-Regeln
/mnt/nv/strev/etc/{hosts,ntpservers.txt,update_iptables,OverrideSdkPrivateCfg.xml}
/mnt/nv/strev/etc/orig/                   Originale aus dem Root-FS
/mnt/nv/strev/data/config.json            Belegung (600 root)
/mnt/nv/strev/data/auth.json              PBKDF2-Hash (640 root:nogroup)
/mnt/nv/strev/web/tls/                    Zertifikat + Schlüssel (läuft nie ab)
/var/volatile/strev/                      Token, Logs (RAM, begrenzt auf 1 MB je Datei)
```

## Sicherheit der Weboberfläche
- **TLS:** TLS 1.2/1.3, selbstsigniertes ECDSA-P-256-Zertifikat, auf dem Gerät erzeugt, `notAfter` 9999-12-31. Es gibt keinen HTTP-Listener (Port 80 gehört Bose).
- **Passwort:** Sitzungspasswort `NNNN-NNNN` aus `crypto/rand`, bei jedem Start neu, 30 s im Display angezeigt (nur wer vor dem Gerät steht, kann es lesen). Gespeichert als PBKDF2-HMAC-SHA256 (100 000 Iterationen), Klartext nur im Speicher von `core`. 10⁸ Möglichkeiten; mit der Sperre unten dauert Durchprobieren im Mittel Jahre. SSH (nur mit Stick) ist bewusst ohne Passwort.
- **Brute-Force:** pro IP nach 5 Fehlversuchen 5 min Sperre (Verdopplung bis 1 h), global 20 Fehlversuche in 15 min → 5 min Sperre. Logins laufen nacheinander, eine Fehlantwort kommt frühestens nach 1 s. Der Vergleich erfolgt in konstanter Zeit.
- **Sessions und Formulare:**
  - Session-ID mit 32 Byte Zufall, Cookie `__Host-` mit `HttpOnly; Secure; SameSite=Strict`, 15 min Leerlauf, 8 h absolut.
  - Sitzung pro Tab: `login.js` markiert beim Anmelden den Tab im `sessionStorage` (übersteht Neuladen, endet mit dem Tab). Fehlt die Markierung, meldet `app.js` ab. Solange der Tab offen ist, hält `GET /ping` alle 2 min den Leerlauf-Timer frisch.
  - Logout löscht die Sitzung serverseitig.
  - CSRF-Token pro Sitzung und Pre-Session-Token für den Login, zusätzlich Prüfung des `Origin`.
  - Post/Redirect/Get für alle Formulare, auch Login-Fehler, Eingabefehler und Stream-Tests: Meldung, Eingaben und Testergebnis liegen bis zur nächsten Seite in der Sitzung (Login-Fehler als kurzes Cookie).
- **Eingaben:**
  - Allowlist für Namen, strenger Parser für URLs (nur `http`/`https`, kein Userinfo, keine Steuerzeichen, max. 512).
  - Werte gelangen nie in eine Shell (`exec` mit Argumentliste, Passwörter über stdin).
  - XML/JSON/HTML entsteht nur über die Encoder der Standardbibliothek.
- **Header:** CSP `default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; …; frame-ancestors 'none'` (nur eigene Skriptdateien, kein Inline-JS/-CSS; ohne JavaScript funktioniert alles), `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy: same-origin`, `no-store`.

## Display
Ausführlich (Funktionsweise, Layout-Format, API, Sicherheitsregeln): [`DISPLAY.md`](DISPLAY.md).

- Hardware: OLED 128 × 100, 8 bit Graustufen, Treiber `ssdspi` (SPI, deferred I/O), Framebuffer `/dev/fb0`. BoseApp zeichnet über DirectFB 1.6 per **mmap** in denselben Speicher.
- **Lektion:** Schreibt man per `write()` in `/dev/fb0` und korrigiert dabei Bose-Neuzeichnungen sehr schnell (10–50 ms), löst jedes `write()` eine eigene SPI-Übertragung aus. Kollidiert sie mit denen von Bose, hängt der OLED-Controller. Er bleibt schwarz bis zum **Stromlos-Schalten**, ein Software-Neustart reicht nicht.
- **Lösung:** `strev` bildet den Framebuffer ebenfalls per mmap ab und schreibt nur in den Speicher. Ein Wächter prüft alle 4 ms eine Stichprobe (jedes 16. Byte, alle 50 ms vollständig). Hat Bose gezeichnet, wird unser Bild sofort zurückkopiert, also vor der verzögerten SPI-Übertragung des Treibers. Ergebnis: flackerfrei, keine zusätzlichen Übertragungen, ≈8 % CPU während einer Anzeige.
- Bose zeichnet im Standby alle paar 100 ms neu, die Uhr verschiebt sich alle 2–5 s (Einbrennschutz). Ohne Uhr (`/clockDisplay userEnable=false`) zeigt Bose einen schwarzen „Off screen“ und zeichnet ebenfalls laufend neu. Die Bose-Uhr bleibt deshalb an. Bose schaltet das Panel im Standby nach einiger Zeit ab, ein Tastendruck weckt es.
- Szenen (`display.Scene`): Einzelbild oder Animation (Countdown-Balken = ein Bild pro Sekunde). Sie laufen nur im Standby. Wird das Gerät eingeschaltet, endet die Szene sofort, und Bose übernimmt.
- Renderer: Geräteschrift Arial WGL (Monotype-Lizenz, wird nur zur Laufzeit von `/opt/Bose` gelesen, **nicht** mitgeliefert), Ersatz: Go-Schrift (BSD). Layout-Elemente: Text (Größe, Ausrichtung, Helligkeit, Null mit Schrägstrich), Linie, Leerraum. Abstände zählen ab den sichtbaren Kanten.
- Werkzeug: `strev display text|layout|png|snapshot|clear|renew` am Gerät, `scripts/display.sh` am Mac. Die interne API dazu (`/internal/display/*`) erreicht nur `core` über Loopback mit Token.
