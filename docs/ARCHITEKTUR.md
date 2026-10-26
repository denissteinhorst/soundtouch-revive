# Architektur

## Überblick
```
Heimnetz ──HTTPS :443──► strev web  (uid nobody)  ──Loopback + Token──►  strev core (root, nur 127.0.0.1:8181)
Heimnetz ──SSH  :22 ───► sshd (nur mit Wartungs-Stick; Passwort = Web-Passwort)  ├─ BMX-Registry + Orion (LOCAL_INTERNET_RADIO)
                                                                                 ├─ Cloud-Stubs (marge/stats/updates → 404)
Preset-Taste ─► BoseApp ─► GET …/orion/station?data=… ─► core ─► streamUrl = http://127.0.0.1:8181/stream/<n>
                                                                                 ├─ Stream-Proxy → Sender (Go-TLS, Mozilla-CAs)
                                                                                 ├─ iptables STREV_OUT: genau IP:Port des Senders
                                                                                 └─ Preset-Abgleich (/storePreset), WLAN (/addWirelessProfile, iw)
```

## Warum so
- **Presets:** Ein Preset ist ein `ContentItem` mit `source="LOCAL_INTERNET_RADIO"`, `type="stationurl"` und `location="/station?data=<base64 JSON {name,imageUrl,streamUrl}>"`. Beim Tastendruck löst BoseApp die Location relativ zur Orion-`baseUrl` aus der BMX-Registry auf. Die Registry-Adresse steht in `/mnt/nv/OverrideSdkPrivateCfg.xml` und zeigt auf `core`. Den Display-Text liefert `itemName`. Gespeichert wird über die offizielle lokale API `POST :8090/storePreset`. Das wirkt sofort, ohne Neustart.
- **Kein Eingriff ins Root-FS:** Das Root-FS bleibt read-only und unverändert. Alles liegt auf der beschreibbaren Partition `/mnt/nv`. Der Autostart läuft über `/mnt/nv/rc.local`, das Bose selbst aus `/etc/init.d/shelby_local` (S97) aufruft. Systemdateien werden nur zur Laufzeit per Bind-Mount überlagert.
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
| USB-Stick mit `remote_services` startet sshd **und** telnetd | Telnet ohne Verschlüsselung | Wächter beendet telnetd sofort und sshd, sobald der Stick fehlt. SSH verlangt das Passwort (shadow per Bind-Mount) |
| Firmware-Update | würde das Root-FS ersetzen | `swUpdateUrl` lokal, Cloud-Hosts gesperrt, Egress-DROP, Port 17008 eingehend gesperrt (Bose) |
| Langes Drücken einer Preset-Taste | speichert den laufenden Inhalt auf der Taste | erlaubt. Beim nächsten Start oder Speichern setzt `core` die Web-Belegung wieder (die Weboberfläche ist Master) |
| Factory Reset | Bose-Konfiguration weg | `scripts/install.sh` erneut ausführen |

## WLAN
- Liste: `iw dev wlan0 scan`. Bei gestecktem LAN schaltet die Firmware wlan0 ab und verweigert den eigenen Scan (`error="ethernetConnected"`), deshalb wird wlan0 für den Scan kurz eingeschaltet.
- Hinzufügen: `POST :8090/addWirelessProfile` mit `<AddWirelessProfile timeout="30"><profile ssid password securityType/></AddWirelessProfile>`. Die Firmware testet die Verbindung wirklich. Bei gestecktem LAN lehnt sie das Speichern ab (`ADD_PROFILE_ETHERNET_PLUGGED_IN`), und NetManager schaltet ein abgeschaltetes eth0 nach ≈2 s selbst wieder ein. `core` hält eth0 deshalb während des Tests (≈1 min) im 300-ms-Takt aus und schaltet es danach garantiert wieder ein (Timer, Marker-Datei, zusätzlich der Wächter).
- Das Gerät unterstützt nur 2,4 GHz und WPA/WPA2 (kein WPA3).

## Dateien auf dem Gerät
```
/mnt/nv/rc.local                          Notschalter + Wächter für den Stick, ruft strev-boot.sh
/mnt/nv/strev_aus                         (nur wenn Notschalter aktiv)
/mnt/nv/OverrideSdkPrivateCfg.xml         Cloud-URLs → core (bei jedem Boot neu)
/mnt/nv/strev/bin/strev                   Go-Binary
/mnt/nv/strev/bin/strev-boot.sh           Bind-Mounts, Firewall, Dienste, Wächter
/mnt/nv/strev/bin/strev-fw.sh             Egress-Regeln
/mnt/nv/strev/etc/{hosts,shadow,ntpservers.txt,update_iptables,OverrideSdkPrivateCfg.xml}
/mnt/nv/strev/etc/orig/                   Originale aus dem Root-FS
/mnt/nv/strev/data/config.json            Belegung (600 root)
/mnt/nv/strev/data/auth.json              PBKDF2-Hash (640 root:nogroup)
/mnt/nv/strev/web/tls/                    Zertifikat + Schlüssel (läuft nie ab)
/var/volatile/strev/                      Token, Logs (RAM, begrenzt auf 1 MB je Datei)
```

## Sicherheit der Weboberfläche
- **TLS:** TLS 1.2/1.3, selbstsigniertes ECDSA-P-256-Zertifikat, auf dem Gerät erzeugt, `notAfter` 9999-12-31. Es gibt keinen HTTP-Listener (Port 80 gehört Bose).
- **Passwort:** Format `XXXXX-XXXX-XXXXX` aus `crypto/rand` (≈81 Bit), als PBKDF2-HMAC-SHA256 gespeichert (≥100 000 Iterationen, auf ≈1 s Rechenzeit kalibriert). Für SSH zusätzlich SHA-512-crypt mit 100 000 Runden (eigene, gegen die Spezifikation getestete Implementierung). Es gibt kein Default-Passwort.
- **Brute-Force:** pro IP nach 5 Fehlversuchen 5 min Sperre (Verdopplung bis 1 h), global 20 Fehlversuche in 15 min → 5 min Sperre. Logins laufen nacheinander, eine Fehlantwort kommt frühestens nach 1 s. Der Vergleich erfolgt in konstanter Zeit.
- **Sessions und Formulare:**
  - Session-ID mit 32 Byte Zufall, Cookie `__Host-` mit `HttpOnly; Secure; SameSite=Strict`, 15 min Leerlauf, 8 h absolut.
  - Logout löscht die Sitzung serverseitig.
  - CSRF-Token pro Sitzung und Pre-Session-Token für den Login, zusätzlich Prüfung des `Origin`.
  - Post/Redirect/Get.
- **Eingaben:**
  - Allowlist für Namen, strenger Parser für URLs (nur `http`/`https`, kein Userinfo, keine Steuerzeichen, max. 512).
  - Werte gelangen nie in eine Shell (`exec` mit Argumentliste, Passwörter über stdin).
  - XML/JSON/HTML entsteht nur über die Encoder der Standardbibliothek.
- **Header:** CSP `default-src 'none'; style-src 'self'; …; frame-ancestors 'none'` (kein JavaScript), `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy: same-origin`, `no-store`.
