# SoundTouch 10: Befunde und Machbarkeit

Stand: 05.12.2026. Gerät am Linux-NUC über das Micro-USB-Kabel (Buchse „Service“), ohne Stick, ohne Root. Alle Abfragen nur lesend, bis auf einen `/speaker`-Versuch, bei dem nichts passierte.

## Gerät
| Feld | Wert |
|---|---|
| Modell | SoundTouch 10, `variant=rhino`, `moduleType=sm2` |
| Firmware | 27.0.1.46282.4378406 (gleich wie das Referenzgerät ST20) |
| Anschlüsse | Micro-USB „Service“, AUX, Strom. **Kein** Ethernet, **keine** USB-A-Buchse, **kein** Display |
| WLAN | `wlan0` und `wlan1`, ein altes Profil gespeichert (nicht verbunden) |

## USB-Service-Port = Netzwerk
Das Gerät meldet sich als USB-Gadget `05a7:0921 Bose SoundTouch System` (RNDIS/CDC-Ethernet). Linux richtet ohne Zutun eine Schnittstelle ein:
- PC: `203.0.113.2/30`, Gerät: **`203.0.113.1`** (immer gleich, kein DHCP-Raten).
- Offen: 80 (Bose „Access Point Setup“), 8080 (libwebsockets), 8090 (Web-API), 8091, 17000 (TAP, nicht benutzen), 17008, 30030.
- Zu: 22, 23, 443 (ohne Stick kein SSH, wie beim ST20).

## WLAN ohne App
`http://203.0.113.1/` ist Boses eigene Setup-Seite. Sie ruft `POST :8090/performWirelessSiteSurvey` und `POST :8090/addWirelessProfile` auf. Damit lässt sich das Gerät über das USB-Kabel ins Heim-WLAN bringen, ganz ohne Bose-App und Cloud.

## Root-Zugang (getestet)
Der PC erreicht das Gerät nur über USB (Gastnetz ohne Client-zu-Client, Heimnetz nicht erreichbar). Ablauf, der funktioniert hat:
1. USB-Kabel ab, Wartungs-Stick per **Micro-USB-OTG-Adapter** in die Service-Buchse (Gerät bleibt am Strom).
2. 60 s warten: `mount.sh` erkennt `remote_services` und startet `sshd` und `telnetd`.
3. Stick ab, USB-Kabel wieder an. `sshd` läuft weiter, das USB-Netz kommt zurück.
4. `ssh -o HostKeyAlgorithms=+ssh-rsa root@203.0.113.1` → `uid=0(root)`, ohne Passwort.

Hinweis Linux: OpenSSH 10.0 (Debian) kennt `WarnWeakCrypto` aus `scripts/ssh_config` nicht (Mac: 10.3).

## Gerät mit Root (Stand 05.12.2026)
- Kernel 3.14.43, armv7l, **122 MB RAM** (20 MB frei). Kein Platz, um ein Backup auf dem Gerät zwischenzulagern → Backup per SSH-Stream, Prüfsummen auf dem Gerät gegen lokal. Ergebnis: alle 13 MTD, `/mnt/nv`, `/etc`, `/opt/Bose/etc` OK.
- MTD-Layout wie ST20 (13 Partitionen), 0 Bad Blocks, 0 ECC-Fehler.
- `/mnt/nv`: 31,6 MB, 29,8 MB frei. `shelby_local` enthält den `rc.local`-Haken.
- **Kein `/dev/fb0`** → `strev` läuft ohne Display. `KeyLoop` hängt heute am Display und würde nicht starten.
- Netz: `usb0` 203.0.113.1/30 (`udhcpd` verteilt .2), `wlan0`, `wlan1`. Kein `eth0`.
- Firewall ab Werk: `INPUT -i wlan0 -j DROP` (außer ESTABLISHED), `usb0` komplett offen.
- Gespeichertes WLAN-Profil „Heim-WLAN“ mit veraltetem Passwort (`WRONG_KEY`, > 300 Versuche).
- Kein `aplay`/`mpg123`/GStreamer-CLI. ALSA-Treiber `snd_aic3256`, `snd_shelby`, Audio gehört BoseApp.

## Tasten (getestet)
Beim ST10 verarbeitet der Prozess `Rhino` die Tasten und setzt die Lautstärke über die lokale Web-API. Es gibt **kein** `EVT_VOLUME_UP/DOWN` wie beim ST20. Im Standby:
```
Rhino[…]: SendGroupUINotificationMsg:
WebServer[…]: HandleMessage: prop=0 url=[volume] body=[<volume>39</volume>]
```
Lauter + Leiser gleichzeitig ergibt zwei solche Zeilen in derselben Sekunde (39, dann 38). Die Lautstärke ändert sich unterm Strich nicht. Erkennung: Lautstärke +1 und −1 innerhalb von 600 ms, Quelle `STANDBY`.

## Sprachausgabe statt Display
- `POST :8090/speaker` (Bose-Benachrichtigung) hängt ohne Antwort, die Quelle `NOTIFICATION` ist `UNAVAILABLE` (braucht die Cloud). Diesen Weg nicht nutzen.
- Machbarer Weg: `strev` spielt Audio bereits als `LOCAL_INTERNET_RADIO` über den eigenen Proxy. Eine Ansage („Adresse 192 Punkt 168 … Passwort 1 2 3 4 – 5 6 7 8“) wird aus vorab erzeugten MP3-Schnipseln (Ziffern 0–9, „Punkt“, „Adresse“, „Passwort“, Pausen) zusammengesetzt und wie ein Sender abgespielt. Die Schnipsel entstehen beim Build auf dem PC (z. B. Piper oder espeak-ng), auf dem Gerät läuft keine TTS-Engine.

## Unterschiede zum ST20 mit Folgen für Code und Skripte
Diese Punkte gelten **nur für das ST10**. Der ST20-Weg (Drehbuch, `docs/*`) bleibt unverändert und darf nicht angepasst werden, nur ergänzt (Unterscheidung zur Laufzeit, z. B. „`eth0` fehlt“).

| Thema | ST20 | ST10 | Workaround / Umsetzung |
|---|---|---|---|
| Wartungszugang | Stick an USB-A, SSH über LAN | Stick nur per OTG, danach kein USB-Netz | Stick einmal stecken, abziehen, Kabel wieder an: `sshd` läuft weiter. Danach startet `strev-boot.sh` `sshd` selbst, Port 22/23 nur auf `usb0` erlaubt |
| `sshd`-Start | `mount.sh` bei Stick | dasselbe; `/etc/init.d/sshd start` prüft `remote_services_enabled` (`/tmp/remote_services`) | für Dauerbetrieb `/usr/sbin/sshd` direkt starten. Host-Keys liegen im Root-FS (`/etc/ssh`), bleiben also gleich |
| Wächter in `strev-boot.sh` | beendet `sshd` ohne Stick | würde den Wartungszugang abschießen | Regel modellabhängig machen (ohne `eth0`: `sshd` behalten, nur auf `usb0` erreichbar) |
| Bose-Firewall | `update_iptables eth0 wlan0` | Prozess läuft als `Firewall -4i wlan0`, kein `eth0` | `strev-fw.sh input` darf nur vorhandene Schnittstellen übergeben (sonst bricht `ip link show eth0` das Bose-Skript ab) |
| WLAN-Test | schaltet `eth0` ab | kein `eth0`, `usb0` blockiert das Speichern nicht | Code überspringt den LAN-Teil automatisch (`ethDown=false`); Hinweistext „über LAN nicht erreichbar“ passt nicht, eigener Text |
| Anzeige Adresse/Passwort | Display (`/dev/fb0`) | kein Framebuffer | Sprachansage über `LOCAL_INTERNET_RADIO` (s. o.) |
| Tastenkombination | `EVT_VOLUME_UP/DOWN >> Standby` | `Rhino` + `url=[volume]` (+1/−1 binnen 600 ms) | `KeyLoop` darf nicht mehr von `Display != nil` abhängen; zweiter Detektor |
| Backup | Zwischenablage auf dem Stick | kein Stick im Betrieb, nur 20 MB RAM frei | Streaming per SSH, Prüfsummen vom Gerät gegen lokal (Skript-Vorlage im Sitzungsverlauf, kommt als Modus in `scripts/backup.sh`) |
| Adresse | per DHCP, in `scripts/ssh_config` eintragen | immer `203.0.113.1` über USB | eigener `Host soundtouch10` in `scripts/ssh_config` |

## Arbeitsplatz Linux statt Mac
- OpenSSH 10.0 kennt `WarnWeakCrypto` nicht → in `scripts/ssh_config` `IgnoreUnknown WarnWeakCrypto` voranstellen (auf dem Mac harmlos).
- `shasum` fehlt unter Debian ggf. → `sha256sum` verwenden oder beides unterstützen; `sed -i ''` ist Mac-Syntax.
- Go war auf dem Linux-NUC nicht installiert: Go 1.27.3 (laut `src/go.mod`) nach `~/.local/go` entpackt (Prüfsumme von go.dev geprüft), Aufruf mit `PATH=$HOME/.local/go/bin:$PATH`.
- Kein TTS/MP3-Werkzeug installiert (kein `espeak-ng`-CLI, `ffmpeg`, `lame`). Die Sprachschnipsel einmal erzeugen und als MP3 ins Repo legen, dann braucht der Build kein TTS.
- Stick-Prüfung ohne `sudo`: `udisksctl info -b /dev/sda1` (Flags 128 = Boot-Flag), `udisksctl mount`/`unmount`. Am Stick lagen `.fseventsd` und `.Spotlight-V100` vom Mac, entfernt.

## Noch offen
- WLAN-Test von `strev` ohne `eth0` (die Bose-Setup-Seite speichert Profile über USB, `usb0` gilt nicht als „wired“: `primaryIsWired="false"`).
- Sperrliste (`src/device/hosts`) für die ST10-Programme neu ableiten (Drehbuch Abschnitt 12).
- Sprachansage am Gerät hören (Lautstärke, Tempo).

## Ergebnisse nach der Installation (05.12.2026)
- **Ansage braucht WLAN:** Ohne Netz (`primaryIsUp="false"`, `usb0` zählt nicht) fragt BoseApp die BMX-Registry nicht ab, `LOCAL_INTERNET_RADIO` fehlt in `/sources`, `/select` liefert `UNKNOWN_SOURCE_ERROR (1005)`. Ablauf deshalb: erst über Boses Setup-Seite `http://203.0.113.1/` (USB, ohne Login) ins WLAN, danach Lauter + Leiser → Ansage.
- **Zustand nach dem WLAN-Verbinden:** BoseApp schaltet ein, ohne Quelle (`source="INVALID_SOURCE"`, rechte LED orange). Die Tastenkombination gilt deshalb bei `STANDBY` und `INVALID_SOURCE`. Am Ende der Ansage springt BoseApp selbst auf `INVALID_SOURCE`, das gilt als „fertig“, danach `POWER` → Standby. Getestet: Ansage verständlich, Gerät danach im Standby.
- **Port 80 im WLAN:** `http://<WLAN-IP>/` zeigte Boses Setup-Seite statt der Oberfläche. Lösung: `iptables -t nat PREROUTING -i wlan0 --dport 80 → REDIRECT 8088`, dort leitet `strev web` auf `https://<IP>/` um. `REDIRECT` ist im Kernel vorhanden (`/proc/net/ip_tables_targets`). Die Bose-Firewall setzt beim ST10 nur die `filter`-Tabelle neu (`Firewall -4i wlan0`, ohne `-n`), die NAT-Regel bleibt stehen. Getestet.
- **Presets, Tasten, Fernbedienung:** Tasten 1–6 spielen über `strev` (Log `station: Taste N`), Ein/Aus, Lauter/Leiser, Bluetooth, AUX wie vorher.
- **WLAN:** Das ST10 verbindet sich auch mit 5 GHz (Heim-WLAN auf 5180 MHz).
- **Sperrliste:** Alle 18 Cloud-Hostnamen aus `/opt/Bose/*`, `/usr/bin/*`, `/usr/sbin/*` des ST10 stehen bereits in `src/device/hosts`.
- **LEDs (offen, kosmetisch):** Bei Radio über `strev` sind alle LEDs aus, auch die WLAN-LED, obwohl verbunden. Bluetooth/AUX leuchten normal. `Rhino` steuert vier LEDs (`wifi`, `bt`, `aux`, `shelby` = rechts; je weiß/orange, dim/blink), Logik in `LedManager::RefreshNetworkLed`/`HandleNetworkEvent`. Vermutung: Die WLAN-LED hängt am Cloud-Status (Marge-Sync schlägt fehl), dann wäre sie auch im Originalzustand nach dem Cloud-Ende aus. Nicht geprüft. Der Diagnosebefehl `rhinoled` läuft nur über die TAP-Konsole (Port 17000) und ist deshalb tabu.

## LEDs (Analyse 05.12.2026)
- `Rhino` steuert die LEDs über den PRU-Hilfsprozessor: `/dev/rpmsg_pru31` (exklusiv geöffnet, ein zweites Öffnen liefert auch für root `Permission denied`), Firmware `/lib/firmware/RhinoLed.out`. `/dev/shelby-leds/*` (GPIO `rled2…8`, `uledw`, `uledy`) benutzt auf dem ST10 niemand.
- Protokoll (mit `strace -e write=<fd>` mitgelesen, nur lesend): 88-Byte-Nachrichten aus 22 × int32 LE: `[LED, Modus, 1, Helligkeit, Musterdaten …]`, PRU antwortet mit `x`. Modus 0 aus, 1 an, 2 blinken/pulsieren (z. B. `2,1,63,2,1,0,250,255,250` = 2 Stufen, Pegel 0/255, je 250 ms), 3 Muster. Nach jedem Ereignis schickt `Rhino` alle 8 Kanäle neu.
- Namensliste im Programm: `WIFI_WHITE[0] WIFI_AMBER[1] BT_WHITE[2] BT_BLUE[3] AUX_WHITE[4] SHELBY_WHITE[5] SHELBY_AMBER[6]`. Die PRU-Kanäle passen nicht 1:1 zu den sichtbaren LEDs (Kanal 7 existiert, Radio „an“ schaltet Kanal 0 und 3).
- Gemessen mit Beobachtung: Standby → Kanal 0 auf Helligkeit 5 (unsichtbar), sonst aus. Radio → Kanal 0 und 3 dauerhaft mit 63: WLAN-LED und rechte LED weiß, **sehr schwach**. Bluetooth → Muster mit Pegeln bis 255: hell. Die Logik stimmt also (WLAN verbunden = an, eingeschaltet = rechts weiß), nur Dauerlicht ist sehr dunkel. Das ist Boses `Rhino`-Logik und nicht durch soundtouch-revive verursacht.
- Log-Stufen per `/mnt/nv/dprint.conf` (`loglevel <Facility> on 4`, Facilities z. B. `RhinoLedManager`, `RhinoLedViewLayers`, `PruLedDev`) brachten keine zusätzlichen LED-Zeilen; Datei wieder entfernt.
- Möglicher Eingriff (nicht umgesetzt): LD_PRELOAD-Bibliothek in `Rhino` (Start über Bind-Mount einer geänderten `/opt/Bose/etc/Shepherd-rhino.xml` aus `/mnt/nv/strev`), die `write()` auf den PRU-Kanal abfängt und Helligkeit/Farben umschreibt. Braucht einen ARM-C-Compiler; Risiko: `Rhino` startet nicht → Shepherd startet neu, Notschalter greift.

## LEDs: Zuordnung und Lösung (05.12.2026, ersetzt die Vermutungen oben)
- **Kanalzuordnung am Gerät** (einzeln erzwungen über `ledfix.conf` mit `!`): 0 links weiß, 1 links orange, 2/5/7 Bluetooth (weiß/blau), 3 rechts weiß, 4 rechts orange, 6 AUX weiß. Die Namensliste in `Rhino` (`BT_BLUE[3]` usw.) entspricht **nicht** den PRU-Kanälen.
- **Helligkeit:** Die weißen LEDs links und rechts bleiben bei etwa 5 % der anderen, egal ob Modus 1 mit 63 bzw. 252, Muster mit Pegel 252 oder Modus 3. Die orangen LEDs (Kanal 1, 4) sind hell. Die GPIO-PWM-Geräte `/dev/shelby-leds/*` (1 Byte = Helligkeit, von `led-splash-write` benutzt) wirken auf dem ST10 nicht sichtbar.
- **Lösung (`ledfix`):** WLAN-Anzeige von Kanal 0 → Kanal 1 (orange; „gedimmt“ ≤ 10 wird 12, sonst 63), „Gerät läuft“ von Kanal 3 → Kanal 4, aber nur ohne aktives Bluetooth/AUX. Eigene Orange-Meldungen von `Rhino` haben Vorrang. Vom Nutzer abgenommen.
- **Einhängen:** `strev-boot.sh` (S97) hängt `/opt/Bose/Rhino` an `/var/volatile/strev/orig/Rhino` ein und legt `rhino-ledfix.sh` (setzt `LD_PRELOAD`) per Bind-Mount darüber; Shepherd startet `Rhino` danach normal. Der Wächter bestätigt nach 60 s Laufzeit (Markierung `etc/ledfix-probe`), sonst bleibt `ledfix` beim nächsten Start aus.
- **Fallstricke:** `Rhino` einzeln beenden (Shepherd startet ihn neu) → „Preset invalid“, Tasten spielen nicht mehr bis zum Geräteneustart. Die geladene `libledfix.so` nie überschreiben, nur per `mv` ersetzen. `/dev/rpmsg_pru31` ist exklusiv (zweites Öffnen: `Permission denied`).
- **Ansage nach Ein/Aus:** Bose setzt nach Ein/Aus die zuletzt gespielte Quelle fort; war das die Ansage, kam `BAD_URL` (still). `strev` liefert dann den zuletzt gespielten Sender.

