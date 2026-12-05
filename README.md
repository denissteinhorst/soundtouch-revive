# soundtouch-revive

Bringt die **6 Preset-Tasten** eines Bose SoundTouch nach der Abschaltung der Bose-Cloud am 06.05.2026 wieder zum Laufen. Alles läuft lokal auf dem Gerät, ohne Bose-Server und ohne Bose-App.

## Was dieses Repo ist (und was nicht)

**Dieses Repo ist ein Drehbuch für einen KI-Agenten** (getestet mit [Claude Code](https://claude.com/claude-code)). Der Agent liest das Drehbuch, führt die Befehle auf deinem Rechner aus, prüft jedes Ergebnis und leitet dich durch die Handgriffe am Gerät: Stick stecken, Kabel umstecken, Tasten drücken, im Browser etwas eintippen.

**Es gibt kein „magisches Skript“, das das Radio auf Knopfdruck patcht.** Der Umbau ist ein geführter Ablauf mit Backup, Prüfpunkten und Rückweg. Die Skripte unter `scripts/` sind Bausteine, die der Agent Schritt für Schritt nach dem Drehbuch einsetzt. Ein Mensch mit Linux-/Mac-Erfahrung kann das Drehbuch genauso selbst abarbeiten.

| Gerät | Drehbuch | Stand |
|---|---|---|
| **SoundTouch 20** (Serie I/II, mit Display und LAN-Buchse) | [`docs/DREHBUCH-ST20.md`](docs/DREHBUCH-ST20.md) | vollständig getestet (Firmware 27.0.1, Mac) |
| **SoundTouch 10** (ohne Display, ohne LAN, Micro-USB „Service“) | [`docs/DREHBUCH-ST10.md`](docs/DREHBUCH-ST10.md) | getestet (Firmware 27.0.1, Linux) |
| SoundTouch 30/300 | wie ST20, Hinweise in Abschnitt 12 des ST20-Drehbuchs | ungetestet |

### So fängst du an
1. Repo klonen und den Ordner in Claude Code öffnen (Desktop-App oder Terminal).
2. Dem Agenten sagen: *„Ich möchte meinen SoundTouch wiederbeleben.“* Claude Code liest beim Öffnen automatisch [`CLAUDE.md`](CLAUDE.md) (andere Agenten [`AGENTS.md`](AGENTS.md)) und landet beim Einstieg **[`START-HIER.md`](START-HIER.md)**. Der Agent fragt dann, ob es ein SoundTouch 20 oder 10 ist, und liest nur das passende Drehbuch.
3. Den Anweisungen folgen. Der Agent fragt nach jedem Handgriff, was du siehst, und macht erst dann weiter. Rechne mit 1–3 Stunden.

Fragen zum Projekt? Richte deinen KI-Agenten auf dieses Repo und frag ihn, die Antworten stehen in den Dokumenten.

## So sieht es aus
Die Weboberfläche, mit erfundenen Beispieldaten (erzeugt mit `scripts/screenshots.sh`, ohne Gerät):

| Anmelden (SoundTouch 20) | Anmelden (SoundTouch 10) |
|---|---|
| ![Anmeldung SoundTouch 20](docs/screenshots/st20-anmelden.png) | ![Anmeldung SoundTouch 10](docs/screenshots/st10-anmelden.png) |

| Sender und Netzwerk (SoundTouch 20) | Auf dem Handy |
|---|---|
| ![Einstellungen SoundTouch 20](docs/screenshots/st20-einstellungen.png) | ![Einstellungen auf dem Handy](docs/screenshots/st20-handy.png) |

Die Variante für den SoundTouch 10 (USB statt LAN): [`docs/screenshots/st10-einstellungen.png`](docs/screenshots/st10-einstellungen.png).

## Was du brauchst

### Für beide Modelle
- **Rechner:** Linux oder Mac. Windows ist **ungetestet** (die Skripte sind Bash-Skripte, also eher WSL; der Stick lässt sich mit `diskpart` erstellen, siehe [`docs/USB-STICK.md`](docs/USB-STICK.md)).
- **KI-Agent:** [Claude Code](https://claude.com/claude-code) (Desktop-App oder Terminal) mit einem **Claude-Abo** (Pro oder Max) oder API-Zugang. Andere Agenten mit Terminalzugriff sollten funktionieren, sind aber ungetestet.
- **Ein leerer USB-Stick** (1–256 GB, alle Daten darauf gehen verloren). Darauf kommt nur eine **leere Datei `remote_services`**. Die legt `scripts/prepare-usb-stick.sh` an (Mac) bzw. ein paar Befehle aus [`docs/USB-STICK.md`](docs/USB-STICK.md) (Linux/Windows). Für den Notschalter zusätzlich eine leere Datei `strev_aus`. Weitere Dateien für den Stick gibt es nicht, auch nicht im Repo.
- **Software auf dem Rechner:** `git`, `bash`, `ssh`/`scp`, `curl`, `python3`, `xmllint`, `openssl`, `shasum` und **Go ≥ 1.27** (Mac: `brew install go`; Linux ohne Root: Tarball von go.dev nach `~/.local/go`). Der Agent prüft das am Anfang.
- **Root-Rechte** am Rechner nur für die Stick-Erstellung (und ggf. für Pakete).
- **Internetradio-Adressen** deiner Sender (direkte MP3/AAC-Streams). Sechs Beispielsender sind voreingestellt.

### Zusätzlich für den SoundTouch 20 (bzw. 30/300)
- **LAN-Kabel** und ein Rechner mit **Ethernet-Anschluss** (eingebaut oder USB-Ethernet-Adapter). Alternative: das Gerät an den Heimrouter hängen.
- Mac: `brew install nmap mtools`.

### Zusätzlich für den SoundTouch 10
- **Micro-USB-Datenkabel** vom Rechner (USB-A oder USB-C) zur Buchse **„Service“** am Gerät. Wichtig: ein Daten-, kein reines Ladekabel. Darüber laufen Einrichtung und Wartung, das Gerät hat dort immer die Adresse `203.0.113.1`.
- **OTG-Adapter** (Micro-USB-Stecker → USB-A-Buchse), um den Stick einmalig in dieselbe Buchse zu stecken.
- Ein **WLAN** (2,4 oder 5 GHz, WPA/WPA2) für den Betrieb. Der Rechner muss das Gerät dort **nicht** erreichen können, gewartet wird über das USB-Kabel.
- Nur falls du etwas am Quellcode für die LEDs oder die Sprachansage änderst: `gcc-arm-linux-gnueabihf` bzw. `python3-venv` (die fertigen Dateien liegen im Repo).

## Was das Ergebnis kann
- Tasten am Gerät und auf der Fernbedienung spielen je einen frei wählbaren Internetradio-Sender. ST20: Im Display steht der Sendername.
- Eine kleine **HTTPS-Weboberfläche** (Deutsch, Passwort) zum Ändern der Sender und zum Einrichten des WLANs.
- **Vollständig isoliert:** Das Gerät baut keine Verbindung mehr nach außen auf, nur zum gewählten Radiosender und zu den Zeitservern der PTB. Es greift nicht mehr auf Bose-Server zu.
- Bluetooth, AUX, AirPlay (lokal) und die Fernbedienung funktionieren wie vorher. Spotify Connect und Alexa brauchen Internet-Dienste und sind deshalb abgeschaltet.
- **ST10 ohne Display:** Lauter + Leiser im Standby **liest Adresse und Passwort vor** (deutsche Sprachansage). Die LEDs zeigen: links orange = WLAN verbunden (im Standby gedimmt), rechts orange = Radio läuft.
- Das Root-Dateisystem der Firmware wird **nicht verändert**. Alles liegt auf der beschreibbaren Partition `/mnt/nv` und lässt sich per Notschalter-Stick sofort abschalten.

## Was geändert wird und warum
| Änderung | Zweck |
|---|---|
| `/mnt/nv/rc.local` | Offizieller Autostart-Haken der Firmware (wird von `/etc/init.d/shelby_local` aufgerufen) |
| `/mnt/nv/OverrideSdkPrivateCfg.xml` | Leitet die Cloud-Adressen (BMX, marge, stats, updates) auf den lokalen Dienst um |
| `/mnt/nv/strev/` | Programm `strev`, Skripte, Konfiguration, Zertifikat, Passwort-Hash |
| Bind-Mounts über `/etc/hosts`, `/etc/ntpservers.txt`, `/etc/init.d/Firewalls/update_iptables` | Cloud-Hostnamen sperren, PTB-Zeitserver, eigene Firewall-Regeln dauerhaft halten (nur zur Laufzeit, Root-FS unverändert) |
| iptables-Kette OUTPUT/STREV_OUT | Ausgehend ist nur das erlaubt, was die Radiowiedergabe braucht |
| nur ST10: `sshd` dauerhaft, Port 22/23 nur über `usb0` | Wartungszugang über das USB-Kabel (Stick und Kabel teilen sich eine Buchse) |
| nur ST10: NAT-Regel Port 80 → 8088 auf `wlan0` | `http://<IP>/` aus dem WLAN landet auf der Oberfläche statt auf Boses WLAN-Setup-Seite |
| nur ST10: Bind-Mount über `/opt/Bose/Rhino` (Startskript mit `ledfix`) | Sichtbare LEDs (Boses weiße LEDs links/rechts sind kaum zu sehen), mit Schutz vor Startschleifen |

Offene Punkte: [`docs/TODO.md`](docs/TODO.md) · Details: [`docs/ARCHITEKTUR.md`](docs/ARCHITEKTUR.md) · Sender und Tests: [`docs/STREAMS.md`](docs/STREAMS.md) · Testprotokoll: [`docs/TESTPROTOKOLL.md`](docs/TESTPROTOKOLL.md) · ST10-Befunde: [`research/05-soundtouch10.md`](research/05-soundtouch10.md)

## Installation (Kurzfassung SoundTouch 20)
Ausführlich mit allen Prüfpunkten steht es im [Drehbuch](docs/DREHBUCH-ST20.md). Den SoundTouch 10 beschreibt [`docs/DREHBUCH-ST10.md`](docs/DREHBUCH-ST10.md).
1. Wartungs-Stick erstellen: `sudo bash scripts/prepare-usb-stick.sh diskN` (MBR, FAT32, Boot-Flag, leere Datei `remote_services`).
2. Stick in die USB-A-Buchse des SoundTouch, LAN-Kabel an den Mac, macOS-Internetfreigabe einschalten, Gerät stromlos neu starten.
3. IP finden und in `scripts/ssh_config` eintragen (`HostName`). Prüfen mit `ssh -F scripts/ssh_config soundtouch id`.
4. Backup: `scripts/backup.sh` (vor jeder Änderung, mit Prüfsummen).
5. Installieren: `scripts/install.sh`. Nach dem Neustart steht 30 s lang der **Boot-Bildschirm** im Display: Adresse `https://<IP>` und das **Sitzungspasswort** `NNNN-NNNN`. Verpasst? Im Standby **Lauter + Leiser gleichzeitig** drücken, dann erscheint er erneut (gleiches Passwort).
6. Im Browser die angezeigte Adresse öffnen, die Zertifikatswarnung bestätigen (Fingerabdruck vergleichen: `ssh … /mnt/nv/strev/bin/strev fingerprint`) und das Sitzungspasswort in die 8 Ziffernfelder eingeben.

**Neuinstallation nach einem Factory Reset:** Wartungs-Stick stecken, dann Schritte 3 und 5.

Alle Skripte sprechen standardmäßig den SoundTouch 20 an (`soundtouch` in `scripts/ssh_config`). Für den SoundTouch 10: `STREV_HOST=soundtouch10 scripts/<skript>.sh`.

## Bedienung der Weboberfläche
- **Sender:** Für jede Taste Name (Display, max. 32 Zeichen) und Stream-URL (http/https, MP3/AAC) eintragen und auf **Speichern** klicken. Die Belegung wirkt sofort an Gerät und Fernbedienung. **Testen** prüft eine URL vom Gerät aus (Format, Bitrate, TLS, Weiterleitungen), ohne zu speichern.
- **WLAN:** **WLANs suchen** listet die Netze in Reichweite. Netz wählen, Passwort eingeben, **Verbinden & testen** klicken. Der Test dauert etwa 1–2 Minuten. ST20: Weil die Firmware bei gestecktem LAN keine Profile speichert, wird LAN dabei abgeschaltet. Die Seite zeigt solange ein Wartefenster und lädt sich erst neu, wenn das Gerät wieder antwortet. Nur bei Erfolg wird das WLAN gespeichert. **LAN hat immer Vorrang**: Ohne Kabel verbindet sich das Gerät mit einem gespeicherten WLAN. ST10: Über das USB-Kabel bleibt die Oberfläche während des Tests erreichbar.
- **Gespeicherte WLANs** stehen mit Namen in der Liste. **Entfernen** bzw. **Alle entfernen** merkt sie nur vor (rückgängig machbar). Übernommen wird gesammelt über die Leiste unten mit **Übernehmen & neu starten**. Geänderte Sender werden dabei mitgespeichert, danach startet das Gerät einmal neu.
- **Sitzung:** Die Anmeldung gilt für den Browser-Tab, in dem man sich angemeldet hat. Neuladen (F5) und Navigieren behalten sie; wird der Tab bzw. das Fenster geschlossen, ist man abgemeldet (ein neuer Tab verlangt eine neue Anmeldung). Solange der Tab offen ist, hält ein Lebenszeichen die Sitzung (höchstens 8 h). **Abmelden** beendet sie sofort.
- Alle Formulare antworten mit Post/Redirect/Get: F5 schickt nichts erneut ab. Browser bieten nicht an, Passwörter zu speichern (Ziffernfelder bzw. maskiertes Textfeld statt `type=password`).

## Anmeldung: Sitzungspasswort
- Bei **jedem Start** erzeugt das Gerät ein neues Zufallspasswort aus 8 Ziffern (`NNNN-NNNN`). Es gilt bis zum nächsten Neustart. Es gibt keine dauerhaften Passwörter.
- **ST20:** Das Passwort steht nach dem Start 30 s lang im Display (Nullen mit Schrägstrich), zusammen mit der Adresse der Weboberfläche. Verpasst? Im Standby **Lauter + Leiser gleichzeitig** kurz drücken: Der Boot-Bildschirm erscheint erneut mit dem gleichen Passwort.
- **ST10:** Im Standby **Lauter + Leiser gleichzeitig** drücken: Das Gerät liest Adresse und Passwort langsam und zweimal vor (knapp eine Minute) und geht danach wieder in den Standby. Das funktioniert erst, wenn das Gerät im WLAN ist. Über das USB-Kabel ist die Oberfläche immer unter `https://203.0.113.1` erreichbar.
- Login-Seite: 8 Ziffernfelder. Der Cursor steht im ersten Feld, jede Ziffer springt ins nächste, Backspace löscht rückwärts, Einfügen von 8 Ziffern verteilt sie auf die Felder.
- Alternativ Gerät neu starten (Netzstecker) oder `scripts/passwort-neu.sh` ausführen (ST20 mit Wartungs-Stick: neues Passwort im Display; ST10 über USB: wird vorgelesen).
- Gespeichert wird nur ein PBKDF2-Hash, der Klartext existiert nur im Speicher. Schutz gegen Durchprobieren: 5 Fehlversuche pro IP → 5 min Sperre (verdoppelt bis 1 h), global 20 in 15 min → 5 min.

## Display (SoundTouch 20)
Das Display (128 × 100 OLED) lässt sich mit eigenen Inhalten belegen (`scripts/display.sh text|layout|png|snapshot|clear`). Der Boot-Bildschirm ist der erste Anwendungsfall, Idle-Bildschirm und Senderanzeige folgen. Wie die Display-Overwrites funktionieren: [`docs/DISPLAY.md`](docs/DISPLAY.md).

## Wartung über SSH
- **ST20:** SSH ist **nur bei gestecktem Wartungs-Stick** erreichbar und **ohne Passwort** (Entscheidung des Nutzers: physischer Zugang mit Stick ist ohnehin Vollzugriff). Nur aus dem lokalen Netz, nie aus dem Internet. Ohne Stick ist im Heimnetz ausschließlich HTTPS offen.
- **ST10:** SSH läuft dauerhaft, ist aber **nur über das USB-Kabel** erreichbar (`ssh -F scripts/ssh_config soundtouch10`, ohne Passwort). Aus dem WLAN sind Port 22 und 23 gesperrt. Gleiche Logik wie beim ST20: Wer das Kabel einstecken kann, hat ohnehin physischen Zugang.
- Telnet wird immer sofort beendet. Stick erstellen: [`docs/USB-STICK.md`](docs/USB-STICK.md).
- `scripts/status.sh` zeigt den Zustand (Prozesse, Speicher, Firewall, Mounts, Presets, Logs).

## Rollback / Restore
| Stufe | Wann | Wie |
|---|---|---|
| 1 Deinstallation | Normalfall | `scripts/uninstall.sh --dry-run`, danach `scripts/uninstall.sh` |
| 2 Notschalter | ohne Passwort, Gerät verhält sich falsch | Auf den Wartungs-Stick zusätzlich eine leere Datei `strev_aus` legen und einstecken (auch im Betrieb; ST10 per OTG-Adapter). Das Gerät startet nach ≤5 s neu und läuft im Originalzustand. Zurücknehmen: `rm /mnt/nv/strev_aus /media/sda1/strev_aus; reboot` |
| 3 `/mnt/nv` zurückspielen | Bose-Einstellungen beschädigt | `scripts/restore-nv.sh --dry-run`, danach ohne `--dry-run`. Nimmt nur Backups mit der Geräte-ID des angeschlossenen Geräts |
| 4 Factory Reset | letzter Ausweg | Taste 1 + Lautstärke− beim Einstecken halten. Danach ggf. Neuinstallation |

Ausführlich: [`docs/RESTORE.md`](docs/RESTORE.md), Backup: [`docs/BACKUP.md`](docs/BACKUP.md).

## Bekannte Einschränkungen und Risiken
- **Browserwarnung:** Das Zertifikat ist selbstsigniert, beim ersten Aufruf einmal bestätigen. Es läuft nie ab.
- **Login dauert 1–5 s** (PBKDF2 auf einem 600-MHz-ARM, gewollt).
- **ST20, Sitzungspasswort nur 30 s sichtbar:** verpasst → im Standby Lauter + Leiser gleichzeitig drücken.
- **ST20, Display:** Eigene Bildschirme sind nur sichtbar, solange Bose das Panel nicht im Standby abschaltet. Während einer eigenen Anzeige braucht `core` etwa 8 % CPU.
- **ST10, Ansage:** braucht WLAN (ohne Netz lädt die Firmware den lokalen Radiodienst nicht). Vorher über Boses Setup-Seite `http://203.0.113.1/` ins WLAN, siehe ST10-Drehbuch.
- **ST10, LEDs:** Boses weiße LEDs links/rechts sind auf dem Gerät kaum sichtbar, `ledfix` zeigt deshalb Orange. Abschaltbar mit `touch /mnt/nv/strev/etc/ledfix-aus`.
- **WLAN:** WPA/WPA2 (ST20: nur 2,4 GHz, ST10: auch 5 GHz). ST20: Beim Test ist das Gerät etwa 1 Minute nicht über LAN erreichbar, eine laufende Wiedergabe bricht ab. Zum Entfernen gespeicherter WLANs ist ein Neustart nötig (die Firmware liest die Profile nur beim Start).
- **Streams:** kein HLS, keine reinen SHOUTcast-v1-Server.
- **Langes Drücken** einer Preset-Taste speichert den laufenden Sender auf dieser Taste. Beim nächsten Neustart oder Speichern gilt wieder die Belegung aus der Weboberfläche.
- **Spotify Connect und Alexa** sind wegen der Isolation aus.
- **Telnet** startet die Firmware bei gestecktem Stick mit, der Wächter beendet es binnen 30 s. Den Stick nach der Wartung abziehen.
- **Factory Reset:** ob er `/mnt/nv/strev` löscht, ist nicht getestet. Neu installieren lässt sich jederzeit.
- **Firmware-Updates** gibt es nach dem Cloud-Ende ohnehin nicht mehr. Durch die Isolation sind sie zusätzlich blockiert.
- Getestet auf **SoundTouch 20** und **SoundTouch 10** (beide Firmware 27.0.1). SoundTouch 30/300 sind sehr ähnlich aufgebaut, aber ungetestet.

## Projektstruktur
```
START-HIER.md  Einstieg (Gerät wählen); CLAUDE.md/AGENTS.md verweisen KI-Agenten dorthin
src/        Go-Quellcode (strev, strev-demo für Screenshots) und Gerätedateien (src/device, ST10: src/device/ledfix)
scripts/    prepare-usb-stick, backup, build, install, uninstall, restore-nv, passwort-neu, status, display, test-web, capture, askpass, sprachschnipsel
docs/       Drehbücher (ST20, ST10), Screenshots, Architektur, Backup, Restore, Streams, Testprotokoll, Plan
research/   Recherche, Geräteanalyse, Machbarkeitstest, SoundTouch-10-Befunde
backup/     Geräte-Backups (nicht im Git)
```

## Haftungsausschluss
- **Keine Verbindung zu Bose.** Dieses Projekt ist privat und unabhängig. Es steht in keiner Verbindung zur Bose Corporation, wird von ihr weder unterstützt noch geprüft. „Bose“ und „SoundTouch“ sind Marken ihrer Inhaber und werden hier nur verwendet, um die Geräte zu bezeichnen.
- **Keine Bose-Software im Repo.** Das Repo enthält keine Firmware, keine Programme und keine Schlüssel von Bose. Die Firmware auf dem Gerät wird nicht verändert und nicht weitergegeben. soundtouch-revive legt eigene Dateien auf der beschreibbaren Partition des eigenen Geräts ab und nutzt die Zugänge, die die Firmware selbst anbietet. Ziel ist allein, das eigene Gerät nach dem Ende der Cloud-Dienste weiter privat nutzen zu können. Rechte Dritter sollen nicht verletzt und niemandem soll geschadet werden.
- **Nutzung auf eigenes Risiko.** Wer das Drehbuch anwendet, ist für sein Gerät selbst verantwortlich. Ein Eingriff kann das Gerät unbrauchbar machen, Garantie- oder Gewährleistungsansprüche gegenüber Dritten berühren und Daten auf dem Gerät verändern. Das Drehbuch sieht deshalb vor jeder Änderung ein vollständiges Backup und einen Rückweg vor.
- **Keine Gewähr, keine Haftung.** Die Inhalte sind nach bestem Wissen und Gewissen erstellt und an je einem SoundTouch 20 und SoundTouch 10 (Firmware 27.0.1) getestet. Es gibt keine Zusage, dass sie fehlerfrei sind, mit anderen Geräten oder Firmware-Ständen funktionieren oder dass ein umgebautes Gerät dauerhaft funktioniert. Eine Haftung für Schäden, Datenverlust oder Defekte ist ausgeschlossen, soweit das gesetzlich zulässig ist (unberührt bleibt die Haftung für Vorsatz, grobe Fahrlässigkeit und Schäden an Leben, Körper oder Gesundheit).
- **KI-Agenten verhalten sich nicht immer gleich.** Das Drehbuch wurde mit Claude Code und den Modellen Claude Opus 5.5 und Sonnet 5.5 erstellt und durchgespielt (Stand 12/2026). Andere oder spätere Modelle können Schritte anders auslegen. Lies mit, was der Agent vorschlägt, bevor du etwas bestätigst.

## Warum es dieses Projekt gibt
Ich habe für den SoundTouch 20 349 € und für den SoundTouch 10 99 € bezahlt. Technisch funktionieren beide einwandfrei, durch die Abschaltung der Bose-Server im Mai 2026 und das letzte Update waren die Preset-Tasten und die App aber nicht mehr nutzbar. Das fand ich schade, für Geräte in diesem Preisbereich.

Wenn der Hersteller ein Gerät nicht mehr unterstützt, kümmere ich mich eben selbst darum. Mit diesem Repo nutze ich beide Geräte privat weiter, ohne von Servern oder Diensten Dritter abzuhängen. Seit vielen Wochen laufen sie bei mir fast täglich, bisher ohne Fehler oder Ausfälle (Stand 12/2026). Die Software ist bewusst klein gehalten: wenig Speicher und Rechenzeit, keine Verbindungen außer zu den gewählten Radiosendern und den Zeitservern der PTB, und nichts, was sie nicht tun soll.

Ob man so etwas mit seinem Gerät macht, muss jeder selbst entscheiden.

