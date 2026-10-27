# soundtouch-revive

Bringt die **6 Preset-Tasten** eines Bose SoundTouch (getestet: SoundTouch 20, Firmware 27.0.1) nach der Abschaltung der Bose-Cloud am 06.05.2026 wieder zum Laufen. Alles läuft lokal auf dem Gerät:

- Tasten am Gerät und auf der Fernbedienung spielen je einen frei wählbaren Internetradio-Sender. Im Display steht der Sendername.
- Eine kleine **HTTPS-Weboberfläche** (Deutsch, Passwort) zum Ändern der Sender und zum Einrichten des WLANs.
- **Vollständig isoliert:** Das Gerät baut keine Verbindung mehr nach außen auf, nur zum gewählten Radiosender und zu den Zeitservern der PTB. Es greift nicht mehr auf Bose-Server zu.
- Bluetooth, AUX, AirPlay (lokal) und die Fernbedienung funktionieren wie vorher. Spotify Connect und Alexa brauchen Internet-Dienste und sind deshalb abgeschaltet.
- Das Root-Dateisystem der Firmware wird **nicht verändert**. Alles liegt auf der beschreibbaren Partition `/mnt/nv` und lässt sich per Notschalter-Stick sofort abschalten.

> **Schritt-für-Schritt-Anleitung für Menschen und LLM-Assistenten:** [`docs/DREHBUCH-LLM.md`](docs/DREHBUCH-LLM.md)

## Was geändert wird und warum
| Änderung | Zweck |
|---|---|
| `/mnt/nv/rc.local` | Offizieller Autostart-Haken der Firmware (wird von `/etc/init.d/shelby_local` aufgerufen) |
| `/mnt/nv/OverrideSdkPrivateCfg.xml` | Leitet die Cloud-Adressen (BMX, marge, stats, updates) auf den lokalen Dienst um |
| `/mnt/nv/strev/` | Programm `strev`, Skripte, Konfiguration, Zertifikat, Passwort-Hash |
| Bind-Mounts über `/etc/hosts`, `/etc/ntpservers.txt`, `/etc/init.d/Firewalls/update_iptables` | Cloud-Hostnamen sperren, PTB-Zeitserver, eigene Firewall-Regeln dauerhaft halten (nur zur Laufzeit, Root-FS unverändert) |
| iptables-Kette OUTPUT/STREV_OUT | Ausgehend ist nur das erlaubt, was die Radiowiedergabe braucht |

Offene Punkte: [`docs/TODO.md`](docs/TODO.md) · Details: [`docs/ARCHITEKTUR.md`](docs/ARCHITEKTUR.md) · Sender und Tests: [`docs/STREAMS.md`](docs/STREAMS.md) · Testprotokoll: [`docs/TESTPROTOKOLL.md`](docs/TESTPROTOKOLL.md)

## Installation (Kurzfassung)
Voraussetzungen: Mac mit Go (`brew install go`), `nmap`, `mtools`, USB-Stick, LAN-Kabel. Ausführlich mit allen Prüfpunkten steht es im [Drehbuch](docs/DREHBUCH-LLM.md).
1. Wartungs-Stick erstellen: `sudo bash scripts/prepare-usb-stick.sh diskN` (MBR, FAT32, Boot-Flag, leere Datei `remote_services`).
2. Stick in die USB-A-Buchse des SoundTouch, LAN-Kabel an den Mac, macOS-Internetfreigabe einschalten, Gerät stromlos neu starten.
3. IP finden und in `scripts/ssh_config` eintragen (`HostName`). Prüfen mit `ssh -F scripts/ssh_config soundtouch id`.
4. Backup: `scripts/backup.sh` (vor jeder Änderung, mit Prüfsummen).
5. Installieren: `scripts/install.sh`. Nach dem Neustart steht 30 s lang der **Boot-Bildschirm** im Display: Adresse `https://<IP>` und das **Sitzungspasswort** `NNNN-NNNN`. Verpasst? Im Standby **Lauter + Leiser gleichzeitig** drücken, dann erscheint er erneut (gleiches Passwort).
6. Im Browser die angezeigte Adresse öffnen, die Zertifikatswarnung bestätigen (Fingerabdruck vergleichen: `ssh … /mnt/nv/strev/bin/strev fingerprint`) und das Sitzungspasswort in die 8 Ziffernfelder eingeben.

**Neuinstallation nach einem Factory Reset:** Wartungs-Stick stecken, dann Schritte 3 und 5.

## Bedienung der Weboberfläche
- **Sender:** Für jede Taste Name (Display, max. 32 Zeichen) und Stream-URL (http/https, MP3/AAC) eintragen und auf **Speichern** klicken. Die Belegung wirkt sofort an Gerät und Fernbedienung. **Testen** prüft eine URL vom Gerät aus (Format, Bitrate, TLS, Weiterleitungen), ohne zu speichern.
- **WLAN:** **WLANs suchen** listet die Netze in Reichweite (2,4 GHz). Netz wählen, Passwort eingeben, **Verbinden & testen** klicken. Der Test dauert etwa 1–2 Minuten. Weil die Firmware bei gestecktem LAN keine Profile speichert, wird LAN dabei abgeschaltet. Die Seite zeigt solange ein Wartefenster und lädt sich erst neu, wenn das Gerät wieder antwortet. Nur bei Erfolg wird das WLAN gespeichert. **LAN hat immer Vorrang**: Ohne Kabel verbindet sich das Gerät mit einem gespeicherten WLAN.
- **Gespeicherte WLANs** stehen mit Namen in der Liste. **Entfernen** bzw. **Alle entfernen** merkt sie nur vor (rückgängig machbar). Übernommen wird gesammelt über die Leiste unten mit **Übernehmen & neu starten**. Geänderte Sender werden dabei mitgespeichert, danach startet das Gerät einmal neu.
- **Sitzung:** Die Anmeldung gilt für den Browser-Tab, in dem man sich angemeldet hat. Neuladen (F5) und Navigieren behalten sie; wird der Tab bzw. das Fenster geschlossen, ist man abgemeldet (ein neuer Tab verlangt eine neue Anmeldung). Solange der Tab offen ist, hält ein Lebenszeichen die Sitzung (höchstens 8 h). **Abmelden** beendet sie sofort.
- Alle Formulare antworten mit Post/Redirect/Get: F5 schickt nichts erneut ab. Browser bieten nicht an, Passwörter zu speichern (Ziffernfelder bzw. maskiertes Textfeld statt `type=password`).

## Anmeldung: Sitzungspasswort
- Bei **jedem Start** erzeugt das Gerät ein neues Zufallspasswort aus 8 Ziffern (`NNNN-NNNN`, Nullen mit Schrägstrich) und zeigt es 30 s lang im Display an, zusammen mit der Adresse der Weboberfläche. Es gilt bis zum nächsten Neustart. Es gibt keine dauerhaften Passwörter.
- Login-Seite: 8 Ziffernfelder. Der Cursor steht im ersten Feld, jede Ziffer springt ins nächste, Backspace löscht rückwärts, Einfügen von 8 Ziffern verteilt sie auf die Felder.
- **Passwort verpasst?** Im Standby **Lauter + Leiser gleichzeitig** kurz drücken: Der Boot-Bildschirm erscheint erneut mit dem gleichen Passwort. Alternativ Gerät neu starten (Netzstecker) oder mit Wartungs-Stick `scripts/passwort-neu.sh` ausführen (zeigt ein neues Passwort im Display).
- Gespeichert wird nur ein PBKDF2-Hash, der Klartext existiert nur im Speicher. Schutz gegen Durchprobieren: 5 Fehlversuche pro IP → 5 min Sperre (verdoppelt bis 1 h), global 20 in 15 min → 5 min.

## Display
Das Display (128 × 100 OLED) lässt sich mit eigenen Inhalten belegen (`scripts/display.sh text|layout|png|snapshot|clear`). Der Boot-Bildschirm ist der erste Anwendungsfall, Idle-Bildschirm und Senderanzeige folgen. Wie die Display-Overwrites funktionieren: [`docs/DISPLAY.md`](docs/DISPLAY.md).

## Wartung über SSH
SSH ist **nur bei gestecktem Wartungs-Stick** erreichbar und **ohne Passwort** (Entscheidung des Nutzers: physischer Zugang mit Stick ist ohnehin Vollzugriff). Nur aus dem lokalen Netz, nie aus dem Internet. Ohne Stick ist im Heimnetz ausschließlich HTTPS offen. Telnet wird immer sofort beendet. Stick erstellen: [`docs/USB-STICK.md`](docs/USB-STICK.md).
`scripts/status.sh` zeigt den Zustand (Prozesse, Speicher, Firewall, Mounts, Presets, Logs).

## Rollback / Restore
| Stufe | Wann | Wie |
|---|---|---|
| 1 Deinstallation | Normalfall | `scripts/uninstall.sh --dry-run`, danach `scripts/uninstall.sh` |
| 2 Notschalter | ohne Passwort, Gerät verhält sich falsch | Auf den Wartungs-Stick zusätzlich eine leere Datei `strev_aus` legen und einstecken (auch im Betrieb). Das Gerät startet nach ≤5 s neu und läuft im Originalzustand. Zurücknehmen: `rm /mnt/nv/strev_aus /media/sda1/strev_aus; reboot` |
| 3 `/mnt/nv` zurückspielen | Bose-Einstellungen beschädigt | `scripts/restore-nv.sh --dry-run`, danach ohne `--dry-run` |
| 4 Factory Reset | letzter Ausweg | Taste 1 + Lautstärke− beim Einstecken halten. Danach ggf. Neuinstallation |

Ausführlich: [`docs/RESTORE.md`](docs/RESTORE.md), Backup: [`docs/BACKUP.md`](docs/BACKUP.md).

## Bekannte Einschränkungen und Risiken
- **Browserwarnung:** Das Zertifikat ist selbstsigniert, beim ersten Aufruf einmal bestätigen. Es läuft nie ab.
- **Login dauert 1–5 s** (PBKDF2 auf einem 600-MHz-ARM, gewollt).
- **Sitzungspasswort nur 30 s sichtbar:** verpasst → im Standby Lauter + Leiser gleichzeitig drücken.
- **Display:** Eigene Bildschirme sind nur sichtbar, solange Bose das Panel nicht im Standby abschaltet. Während einer eigenen Anzeige braucht `core` etwa 8 % CPU.
- **WLAN:** nur 2,4 GHz und WPA/WPA2. Beim Test ist das Gerät etwa 1 Minute nicht über LAN erreichbar, eine laufende Wiedergabe bricht ab. Zum Entfernen gespeicherter WLANs ist ein Neustart nötig (die Firmware liest die Profile nur beim Start).
- **Streams:** kein HLS, keine reinen SHOUTcast-v1-Server.
- **Langes Drücken** einer Preset-Taste speichert den laufenden Sender auf dieser Taste. Beim nächsten Neustart oder Speichern gilt wieder die Belegung aus der Weboberfläche.
- **Spotify Connect und Alexa** sind wegen der Isolation aus.
- **Telnet** startet die Firmware bei gestecktem Stick mit, der Wächter beendet es binnen 30 s. Den Stick nach der Wartung abziehen.
- **Factory Reset:** ob er `/mnt/nv/strev` löscht, ist nicht getestet. Neu installieren lässt sich jederzeit.
- **Firmware-Updates** gibt es nach dem Cloud-Ende ohnehin nicht mehr. Durch die Isolation sind sie zusätzlich blockiert.
- Getestet auf **SoundTouch 20 (Firmware 27.0.1)**. SoundTouch 10/30/300 sind sehr ähnlich aufgebaut, aber ungetestet. Hinweise dazu stehen im Drehbuch.

## Projektstruktur
```
src/        Go-Quellcode (strev) und Gerätedateien (src/device)
scripts/    prepare-usb-stick, backup, build, install, uninstall, restore-nv, passwort-neu, status, display, test-web, capture, askpass
docs/       Drehbuch, Architektur, Backup, Restore, Streams, Testprotokoll, Plan
research/   Recherche, Geräteanalyse, Machbarkeitstest
backup/     Geräte-Backups (nicht im Git)
```
