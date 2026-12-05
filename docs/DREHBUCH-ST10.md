# Drehbuch: Bose SoundTouch 10 lokal wiederbeleben

Dieses Drehbuch ist für einen **LLM-Assistenten mit Terminalzugriff** (z. B. Claude Code) gedacht, der einen Menschen durch den Umbau eines **SoundTouch 10** führt. Ein Mensch kann es genauso gut selbst abarbeiten. Es ergänzt das Drehbuch für den SoundTouch 20 ([`DREHBUCH-ST20.md`](DREHBUCH-ST20.md)) und verweist dorthin, wo der Ablauf gleich ist. Befunde und Hintergründe zum ST10: [`research/05-soundtouch10.md`](../research/05-soundtouch10.md).

**Ergebnis:** Die 6 Preset-Tasten (Gerät und Fernbedienung) spielen frei wählbare Internetradio-Sender. Eine HTTPS-Oberfläche (Deutsch) für Sender und WLAN, erreichbar über WLAN und über das USB-Kabel. Lauter + Leiser im Standby liest Adresse und Passwort vor. LEDs: links orange = WLAN verbunden (Standby gedimmt), rechts orange = Radio läuft. Bluetooth, AUX, Fernbedienung bleiben erhalten. Das Gerät ist vom Internet isoliert, bis auf die Radiosender und die PTB-Zeitserver.

**Unterschiede zum SoundTouch 20, auf einen Blick:**
| | SoundTouch 20 | SoundTouch 10 |
|---|---|---|
| Verbindung Rechner ↔ Gerät | LAN-Kabel, IP per DHCP suchen | **Micro-USB-Kabel an „Service“**, Gerät immer `203.0.113.1` |
| Wartungs-Stick | USB-A-Buchse, bleibt für SSH stecken | per **OTG-Adapter** in dieselbe Micro-USB-Buchse, nur **einmal kurz** |
| SSH | nur mit Stick | dauerhaft, aber **nur über das USB-Kabel** |
| Adresse und Passwort | 30 s im Display | **Sprachansage** auf Lauter + Leiser (braucht WLAN) |
| Skripte | `scripts/…` | `STREV_HOST=soundtouch10 scripts/…` |

---

## 0. Regeln für den Assistenten (verbindlich)

Es gelten alle Regeln aus Abschnitt 0 von [`DREHBUCH-ST20.md`](DREHBUCH-ST20.md) (Deutsch, ein physischer Schritt pro Nachricht, erst prüfen dann weiter, hartes Backup-Gate, nie Port 17000/TAP-Konsole, nie `rw`-Remount, `nandwrite`, `flash_erase`, Factory Reset, keine Dateien in `/mnt/nv` außerhalb von `strev` löschen). Zusätzlich:

1. **Alle Skripte mit `STREV_HOST=soundtouch10`** aufrufen (`export STREV_HOST=soundtouch10` zu Beginn). Ohne die Variable sprechen sie den ST20-Eintrag in `scripts/ssh_config` an.
2. **Nie zweimal kurz hintereinander neu starten**, während `ledfix` aktiv ist: Nach jedem Start erst die Zeile `Wächter: ledfix aktiv und bestätigt` in `/var/volatile/strev/boot.log` abwarten (etwa 90 s). Sonst greift der Schutz vor Startschleifen und `ledfix` bleibt beim nächsten Start aus (Fall F10).
3. **`Rhino` nie einzeln beenden** (`kill`): Er kennt danach die Presets nicht mehr („Preset invalid“), bis das Gerät neu startet.
4. **Sitzungspasswort:** Der Assistent darf es über das USB-Kabel lesen (`ssh -F scripts/ssh_config soundtouch10 cat /var/volatile/strev/session`) und dem Nutzer bei jeder Testanleitung nennen. USB-Zugang ist physischer Zugang. Nie ins Repo, nie in Commits.
5. Den Syslog (`logread`) rund um eine WLAN-Einrichtung nicht lesen, die Firmware kann dort die Passphrase protokollieren. Zum Prüfen `curl -s http://127.0.0.1:8090/networkInfo` nutzen.

---

## 1. Voraussetzungen

**Hardware**
- SoundTouch 10, am Strom. Ist es Teil eines **Stereopaars**, das Paar vorher auflösen (es gibt einen Bricking-Bericht).
- **Micro-USB-Datenkabel** (nicht nur Laden) vom Rechner zur Buchse **„Service“** auf der Rückseite.
- **OTG-Adapter** Micro-USB-Stecker → USB-A-Buchse.
- **USB-Stick** 1–256 GB (alle Daten darauf gehen verloren).
- Ein **WLAN** (2,4 oder 5 GHz, WPA/WPA2). Der Rechner muss dort nicht drin sein.

**Rechner:** Linux (getestet: Debian 13) oder Mac (für den ST10 ungetestet, der USB-Netzwerkanschluss ist CDC-ECM/RNDIS und sollte auch dort erscheinen). Windows ungetestet.

**Software** (der Assistent prüft und installiert, `sudo`-Befehle führt der Nutzer mit `!` aus):
```
git --version; ssh -V; curl --version | head -1; python3 --version; xmllint --version 2>&1 | head -1; openssl version; shasum -v
go version     # erwartet go1.27 oder neuer
```
- Go fehlt (Linux, ohne Root): `curl -fsSLO https://go.dev/dl/go1.27.3.linux-amd64.tar.gz`, Prüfsumme gegen `https://go.dev/dl/?mode=json&include=all` vergleichen, nach `~/.local` entpacken, dann `export PATH=$HOME/.local/go/bin:$PATH`. Mac: `brew install go`.
- Mac zusätzlich: `brew install mtools` (Stick).
- Nur zum Neubauen der LED-Bibliothek: `gcc-arm-linux-gnueabihf` (Debian). Nur zum Neuerzeugen der Sprachschnipsel: `python3-venv`. Beides ist für den normalen Umbau **nicht** nötig, die fertigen Dateien liegen im Repo.
- Eine Firewall auf dem Rechner (z. B. OpenSnitch) kann Downloads von `go`, `pip` und `curl` blockieren. Dann den Nutzer bitten, sie freizugeben.

---

## 2. Wartungs-Stick erstellen
Wie Abschnitt 2 im ST20-Drehbuch. Auf den Stick kommt nur eine **leere Datei `remote_services`**.
- **Mac:** `! sudo bash scripts/prepare-usb-stick.sh diskN`
- **Linux:** Befehle aus [`USB-STICK.md`](USB-STICK.md), Abschnitt „Erstellen unter Linux“ (vom Nutzer mit `!` ausgeführt).

**Prüfkriterium** (Linux, ohne Root; `sdX` ist der Stick):
```
udisksctl info -b /dev/sdX1 | grep -E "Flags|IdType"     # erwartet: Flags 128 (Boot-Flag), vfat
udisksctl mount -b /dev/sdX1 -o ro && ls -la /media/$USER/*/ && udisksctl unmount -b /dev/sdX1
```
Auf dem Stick liegt nur `remote_services` (0 Byte). Liegen dort `.fseventsd` oder `.Spotlight-V100` (Stick war an einem Mac), diese beiden Ordner löschen (rw einhängen, `rm -rf`, aushängen).

---

## 3. USB-Verbindung Rechner ↔ SoundTouch 10

**3.1** Der Nutzer steckt das Micro-USB-Datenkabel in die Buchse **„Service“** und in den Rechner. Das Gerät bleibt am Strom.

**3.2** Assistent:
```
ip -br addr | grep 203.0.113          # Linux, erwartet: enx… 203.0.113.2/30
ifconfig | grep -B3 203.0.113         # Mac
curl -s -m5 http://203.0.113.1:8090/info | xmllint --format - | grep -E "<type>|softwareVersion|variant"
```
**Prüfkriterium:** Der Rechner hat `203.0.113.2/30`, das Gerät antwortet als `SoundTouch 10`, `variant` `rhino`. Firmware notieren (getestet: 27.0.1).

Hinweis: Unter `http://203.0.113.1/` antwortet Boses eigene **WLAN-Setup-Seite** (ohne Login). Sie wird in Abschnitt 8 gebraucht.

---

## 4. Root-Zugang (Stick einmal kurz per OTG)
Der Stick und das USB-Kabel teilen sich eine Buchse. Die Firmware startet `sshd`, sobald sie den Stick erkennt, und `sshd` läuft danach weiter.

**4.1** Der Nutzer:
1. USB-Kabel vom SoundTouch abziehen (Strom bleibt dran).
2. Den Stick per OTG-Adapter in die Buchse „Service“ stecken.
3. **60 Sekunden** warten.
4. Stick samt Adapter abziehen, USB-Kabel wieder einstecken.

**4.2** Assistent:
```
for p in 22 23 8090; do (exec 3<>/dev/tcp/203.0.113.1/$p) 2>/dev/null && echo "$p offen" || echo "$p zu"; done
ssh -F scripts/ssh_config soundtouch10 'id; uname -m'
```
**Prüfkriterium:** Port 22 offen, `uid=0(root)`, ohne Passwort. Die Meldung „Pseudo-terminal will not be allocated“ ist harmlos. Bleibt Port 22 zu: Fall F1.

---

## 5. Bestandsaufnahme (nur lesend)
```
STREV_HOST=soundtouch10 scripts/inventory.sh
ssh -F scripts/ssh_config soundtouch10 'cat /proc/mtd; df -h /mnt/nv; grep rc.local /etc/init.d/shelby_local; ls /sys/class/net; free'
```
**Prüfkriterium:** `shelby_local` enthält `[ -x /mnt/nv/rc.local ] && /mnt/nv/rc.local`, auf `/mnt/nv` sind ≥ 15 MB frei, es gibt `usb0` und `wlan0`, aber **kein `eth0`** (daran erkennen alle Skripte und `strev` den ST10). Fehlt der Haken: Abbruch (ST20-Drehbuch Fall F).

---

## 6. Backup (hartes Gate)
```
STREV_HOST=soundtouch10 scripts/backup.sh
```
Ohne Stick streamt das Skript alles per SSH (das Gerät hat nur 122 MB RAM): 13 NAND-Partitionen, `/mnt/nv`, `/etc`, `/opt/Bose/etc`, Env, iptables, API-XMLs. Das Gerät berechnet die Prüfsummen, verglichen wird auf dem Rechner. Dauer etwa 5 Minuten, Ergebnis rund 256 MB in `backup/<Zeitstempel>/`.

**Prüfkriterium:** letzte Zeile `OK: Backup verifiziert in backup/<ts>`, alle Zeilen `: OK`. Zusätzlich:
```
ssh -F scripts/ssh_config soundtouch10 'for m in /sys/class/mtd/mtd[0-9] /sys/class/mtd/mtd1[0-2]; do echo "$(basename $m) bad=$(cat $m/bad_blocks) eccfail=$(cat $m/ecc_failures)"; done'
STREV_HOST=soundtouch10 scripts/restore-nv.sh --dry-run
```
`ecc_failures` überall 0. Der Restore-Trockenlauf nennt das Backup mit der Geräte-ID des ST10 (Backups anderer Geräte im selben Repo werden nie genommen).

---

## 7. Installation
```
STREV_HOST=soundtouch10 scripts/install.sh
```
Ablauf wie beim ST20 (Build und Tests, Originale sichern, Firewall ableiten, übertragen, Prüfsummen, Neustart). Zusätzlich für den ST10: LED-Bibliothek `ledfix` und `rhino-ledfix.sh`. Nach dem Neustart kommt die Weboberfläche über USB nach etwa 60 s, **SSH erst etwa 30 s später** (der Wächter startet `sshd`, sobald die Sperre für alle anderen Schnittstellen steht).

**Prüfkriterium:** `Weboberfläche: HTTP 200`, `OK: https://203.0.113.1/`. Etwa 90 s nach dem Neustart:
```
STREV_HOST=soundtouch10 scripts/status.sh
ssh -F scripts/ssh_config soundtouch10 'cat /var/volatile/strev/boot.log; iptables -t nat -S PREROUTING; grep -c libledfix /proc/$(pidof Rhino)/maps'
```
- Zwei `strev`-Prozesse, `web` mit `uid=65534`, `sshd: läuft`, `telnetd: aus`.
- Abschnitt „SoundTouch 10: SSH/Telnet nur über USB“ zeigt zwei `DROP`-Regeln (`! -i usb0 … --dport 22/23`).
- OUTPUT endet mit `-j STREV_OUT` und `-j DROP`.
- NAT: `-A PREROUTING -i wlan0 -p tcp -m tcp --dport 80 -j REDIRECT --to-ports 8088`.
- Boot-Log: `ledfix: Rhino startet …`, `Wächter: sshd gestartet (nur usb0)`, `Wächter: ledfix aktiv und bestätigt`; `libledfix` ist in `Rhino` geladen (Zahl > 0).

---

## 8. WLAN einrichten (über USB)
Die Sprachansage braucht WLAN: Ohne Netz lädt die Firmware den lokalen Radiodienst nicht (`LOCAL_INTERNET_RADIO` fehlt in `/sources`).

**8.1** Der Nutzer öffnet am Rechner **`http://203.0.113.1/`** (Boses Setup-Seite, über das USB-Kabel, ohne Login), wählt sein WLAN, tippt das Passwort ein und schickt ab. Etwa 30–60 s warten.

**8.2** Assistent:
```
ssh -F scripts/ssh_config soundtouch10 'curl -s http://127.0.0.1:8090/networkInfo | grep -o "name=\"wlan0\"[^/]*"; curl -s http://127.0.0.1:8090/sources | grep -o "LOCAL_INTERNET_RADIO[^>]*"'
```
**Prüfkriterium:** `state="NETWORK_WIFI_CONNECTED"` mit `ipAddress`, `LOCAL_INTERNET_RADIO … status="READY"`. Die IP notieren. Die linke LED leuchtet orange. Nach dem Verbinden steht das Gerät oft „eingeschaltet ohne Quelle“ (`INVALID_SOURCE`, rechte LED kurz orange), das ist normal.

Später lassen sich WLANs auch in der Weboberfläche verwalten (`https://203.0.113.1` über USB).

---

## 9. Ansage und Anmeldung

**9.1** Der Nutzer drückt am Gerät **Lauter + Leiser gleichzeitig** (im Standby oder „eingeschaltet ohne Quelle“, nicht während der Wiedergabe).

Erwartet: Nach wenigen Sekunden: „Adresse: 1 9 2 Punkt … Passwort: 1 2 3 4 … 5 6 7 8“, dann „Noch einmal.“ und alles ein zweites Mal (knapp eine Minute). Danach geht das Gerät von selbst in den Standby. Ist die Lautstärke unter 25, wird sie für die Ansage angehoben und danach zurückgesetzt.

Prüfen (Assistent): `ssh -F scripts/ssh_config soundtouch10 'grep -E "tasten|ansage" /var/volatile/strev/core.log | tail -6'` → `tasten: … lese Adresse und Passwort vor`, `ansage: wird abgespielt`, `ansage: zu Ende abgespielt` bzw. `beendet`.

**9.2** Anmelden: im Browser `https://<WLAN-IP>` (von einem Gerät im selben WLAN; `http://` wird automatisch umgeleitet) oder `https://203.0.113.1` (über das USB-Kabel). Zertifikatswarnung bestätigen (Fingerabdruck: `ssh -F scripts/ssh_config soundtouch10 /mnt/nv/strev/bin/strev fingerprint`), Passwort in die 8 Ziffernfelder.

---

## 10. Tests (Nutzer, Assistent wertet aus)
1. **Tasten 1–6** am Gerät (und Fernbedienung, falls vorhanden): jede spielt. Assistent prüft im Log `station: Taste N`.
2. **Ein/Aus, Lauter/Leiser**: wie vorher. Ein/Aus aus dem Standby setzt den letzten Sender fort, auch direkt nach einer Ansage.
3. **LEDs**:
   | Zustand | links | rechts |
   |---|---|---|
   | Standby, WLAN verbunden | orange gedimmt | aus |
   | Radio läuft | orange hell | orange hell |
   | Bluetooth / AUX | orange hell | aus (BT- bzw. AUX-LED wie bei Bose) |
   | ohne WLAN | aus bzw. Boses Blinkmuster beim Verbinden | – |
4. **Bluetooth und AUX** (eine gemeinsame Taste) funktionieren wie vorher.
5. **Weboberfläche:** Taste umbenennen und speichern, „Testen“ zeigt „abspielbar“, WLAN-Liste lädt.
6. **Persistenz:** Netzstecker 10 s ziehen. Nach etwa 2 Minuten `STREV_HOST=soundtouch10 scripts/status.sh` (Kriterien aus 7), eine Taste drücken, Ansage auslösen.
7. **Notschalter** (optional): Stick zusätzlich mit leerer Datei `strev_aus` vorbereiten, per OTG einstecken. Das Gerät startet binnen 5 s neu und läuft im Originalzustand (ohne `strev`, ohne SSH). Zurück: Stick nur mit `remote_services` per OTG stecken (startet `sshd`), Kabel wieder an, `ssh … 'rm -f /mnt/nv/strev_aus; reboot'`.

Ergebnisse in [`TESTPROTOKOLL.md`](TESTPROTOKOLL.md) (Abschnitt SoundTouch 10) eintragen.

---

## 11. Fehlerbilder und feste Reaktionen

| Fall | Symptom | Reaktion |
|---|---|---|
| F1 | Nach dem Stick-Wechsel Port 22 zu | Stick prüfen (Abschnitt 2, keine Mac-Metadaten). Zweiter Weg: Stick per OTG stecken, Netzstecker 10 s ziehen und wieder einstecken, 90 s warten, dann Stick ab und Kabel an. Bleibt es zu: Abbruch |
| F2 | Kein `203.0.113.2` am Rechner | Anderes Kabel (Datenkabel!), andere Buchse am Rechner. Linux: `nmcli device` zeigt eine „Kabelgebundene Verbindung“ für `enx…` |
| F3 | `ssh: Bad configuration option` | Die Konfiguration nutzt `IgnoreUnknown WarnWeakCrypto`. Sehr alte OpenSSH-Versionen: Optionen direkt angeben: `ssh -o HostKeyAlgorithms=+ssh-rsa root@203.0.113.1` |
| F4 | Lauter + Leiser: nichts zu hören, Log `select: UNKNOWN_SOURCE_ERROR (1005)` | Gerät ist nicht im WLAN. Abschnitt 8 |
| F5 | Lauter + Leiser: im Log nichts | Kombination nicht gleichzeitig genug, oder es läuft Musik (dann bewusst ignoriert). Im Standby wiederholen |
| F6 | `http://<WLAN-IP>/` zeigt Boses WLAN-Seite | NAT-Regel fehlt: `ssh … /mnt/nv/strev/bin/strev-fw.sh check || /mnt/nv/strev/bin/strev-fw.sh apply`. Direkt `https://<IP>` geht immer |
| F7 | Tasten: „Preset invalid“ im Syslog, nichts spielt | `Rhino` wurde einzeln neu gestartet. Gerät neu starten (`ssh … reboot` oder Netzstecker) |
| F8 | Nach dem Neustart SSH zu, HTTPS geht | 30–60 s warten (Wächter startet `sshd`). Bleibt zu: `curl -sk https://203.0.113.1/login` prüfen, sonst Notschalter (Abschnitt 10.7) |
| F9 | LEDs wie bei Bose (weiß, kaum sichtbar) | `grep ledfix /var/volatile/strev/boot.log`. „letzter Start nicht bestätigt“ → `rm /mnt/nv/strev/etc/ledfix-probe`, neu starten, Bestätigung abwarten. Bewusst aus: `/mnt/nv/strev/etc/ledfix-aus` |
| F10 | Gerät startet nach dem Einspielen immer wieder neu | Notschalter-Stick per OTG (der Wächter in `rc.local` greift, bevor Bose startet). `ledfix` nimmt sich nach einem gescheiterten Start ohnehin selbst raus |
| F11 | Keine Ansage, obwohl WLAN da ist, Log `ansage: Schnipsel …` | Sprachschnipsel defekt: `cd src && go test ./internal/announce/`, ggf. `scripts/sprachschnipsel.sh` |

---

## 12. Endzustand
1. Das USB-Kabel kann abgezogen werden. Für Wartung später einfach wieder einstecken (`ssh -F scripts/ssh_config soundtouch10`), ein Stick ist dafür nicht mehr nötig.
2. Das Gerät läuft im WLAN. Adresse und Passwort jederzeit mit Lauter + Leiser im Standby.
3. Den Stick aufbewahren (für den Notschalter bzw. nach einem Factory Reset).

## 13. Technik in Kürze
- **Erkennung:** Kein `eth0` → ST10-Modus (in `strev`, `strev-boot.sh`, `strev-fw.sh`, `install.sh`).
- **SSH nur über USB:** `strev-fw.sh` setzt `INPUT ! -i usb0 --dport 22/23 -j DROP`, erst danach startet der Wächter `/usr/sbin/sshd`.
- **Ansage:** MP3-Schnipsel (Piper, Stimme „Thorsten“, CC0) in `src/internal/announce/clips`, zur Laufzeit zusammengesetzt und als eigener Sender (`LOCAL_INTERNET_RADIO`) abgespielt.
- **Tasten:** Auf dem ST10 meldet `Rhino` die Lautstärketasten als `WebServer … url=[volume]`. Lauter + Leiser = +1 und −1 binnen 600 ms.
- **LEDs (`ledfix`):** LD_PRELOAD-Bibliothek in `Rhino`, schreibt die 88-Byte-Befehle an den LED-Prozessor um (`src/device/ledfix/ledfix.c`). Versuchswerkzeug: `/var/volatile/strev/ledfix.conf`, Protokoll: `/var/volatile/strev/ledfix.log`.
- Details und Messungen: [`research/05-soundtouch10.md`](../research/05-soundtouch10.md).
