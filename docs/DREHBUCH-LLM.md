# Drehbuch: Bose-SoundTouch-Presets lokal wiederbeleben

Dieses Drehbuch ist für einen **LLM-Assistenten mit Terminalzugriff** (z. B. Claude Code) gedacht, der einen Menschen vollständig durch die Einrichtung führt. Ein Mensch kann es genauso gut selbst abarbeiten. Alle Entscheidungen sind getroffen, alle Befehle stehen fest. Der Assistent stellt **keine Rückfragen**. Er erklärt die physischen Handgriffe, wartet auf die Bestätigung und prüft das Ergebnis selbst.

> **SoundTouch 10** (ohne Display und LAN-Buchse): eigenes Drehbuch [`DREHBUCH-ST10.md`](DREHBUCH-ST10.md). Dieses Drehbuch gilt für SoundTouch 20 (und, ungetestet, 30/300).

Ergebnis: Die 6 Preset-Tasten (Gerät und Fernbedienung) spielen frei wählbare Internetradio-Sender, im Display steht der Sendername. Eine HTTPS-Oberfläche (Deutsch) zum Ändern der Sender und für das WLAN. Das Gerät ist vollständig vom Internet isoliert, bis auf die Radiosender und die PTB-Zeitserver. Bluetooth, AUX, AirPlay und die Fernbedienung bleiben erhalten.

---

## 0. Regeln für den Assistenten (verbindlich)

1. **Sprache:** Mit dem Nutzer Deutsch sprechen, kurz und in nummerierten Schritten.
2. **Physische Schritte:** Kabel, Strom, Tasten, Browser und `sudo`-Befehle erledigt der Nutzer. Pro Nachricht **ein** Schritt, mit Angabe, was er sehen sollte. Danach **auf die Bestätigung warten**. Während der Nutzer testet, nichts neu einspielen und keine Neustarts auslösen.
3. **Erst prüfen, dann weiter.** Jeder Schritt unten hat ein Prüfkriterium. Ist es nicht erfüllt, gilt die zugehörige **Abbruch-/Ausweichregel** in Abschnitt 11. Nicht improvisieren.
4. **Hartes Gate:** Vor `scripts/install.sh` muss ein verifiziertes Backup (Abschnitt 6) existieren.
5. **Geheimnisse:**
   - Das Sitzungspasswort der Weboberfläche (`NNNN-NNNN`, steht nach jedem Start 30 s im Display) liest der Nutzer ab und nennt es bei Bedarf. Nie ins Repo und nie in Commits schreiben. SSH (nur mit Wartungs-Stick) ist ohne Passwort.
   - Keine Passwörter ausprobieren oder erraten. Wird SSH unerwartet abgelehnt, gilt Fall E (Notschalter-Stick).
   - WLAN-Passwörter tippt der Nutzer selbst in die Weboberfläche ein.
   - Den Syslog des Geräts (`logread`) rund um einen WLAN-Test nicht lesen, weil die Bose-Firmware die Passphrase dort protokollieren kann.
6. **Nie** ausführen:
   - Befehle auf Port 17000 (TAP-Konsole)
   - `rw` bzw. Remount des Root-FS
   - `nandwrite`, `flash_erase`
   - Factory Reset
   - Löschen von Dateien in `/mnt/nv` außerhalb von `strev`
7. **Interaktive Befehle mit `sudo`** lässt der Assistent den Nutzer mit `!`-Präfix im Prompt ausführen (Claude Code), z. B. `! sudo bash scripts/prepare-usb-stick.sh disk6`.
8. Am Ende `docs/PLAN.md` bzw. ein eigenes Protokoll mit den Ergebnissen ergänzen. Ist das Repo ein Git-Repo, nach jedem Abschnitt committen. `backup/` und `build/` sind gitignored.

---

## 1. Voraussetzungen

**Hardware**
- Bose SoundTouch mit Netzwerk-Buchse. Getestet ist der **SoundTouch 20** (Firmware 27.0.1). Für SoundTouch 10/30 gelten die Hinweise in Abschnitt 12.
- USB-Stick (1–256 GB, **alle Daten darauf gehen verloren**).
- LAN-Kabel.
- Mac mit Ethernet-Anschluss (eingebaut oder per Adapter). Linux geht ebenso (getestet am ST10); die Mac-Befehle zur Internetfreigabe in Abschnitt 3 entfallen dann, Fall A (Router) nutzen.
- Nur falls die USB-A-Buchse nicht funktioniert: Micro-USB-OTG-Adapter (Micro-B-Stecker → USB-A-Buchse).

**Software auf dem Mac** (der Assistent führt das aus):
```
xcode-select -p >/dev/null || xcode-select --install
brew install go nmap mtools
go version            # erwartet: go1.24 oder neuer
```
Repository klonen bzw. ins Repo wechseln. Alle Befehle unten laufen im Repo-Wurzelverzeichnis.

---

## 2. Wartungs-Stick erstellen
Anforderungen und Varianten für Linux und Windows stehen in [`USB-STICK.md`](USB-STICK.md).

**2.1** Der Nutzer steckt den Stick in den Mac. Der Assistent führt aus:
```
diskutil list external physical
```
Er nennt dem Nutzer die gefundene Disk (`/dev/diskN`, Größe, Name) und lässt sich bestätigen, dass es der richtige Stick ist.

**2.2** Der Nutzer führt aus (Passwortabfrage, danach `JA` eingeben):
```
! sudo bash scripts/prepare-usb-stick.sh diskN
```
**Prüfkriterium:**
- Die letzte Zeile lautet `OK: remote_services angelegt, Boot-Flag gesetzt, Stick ausgeworfen.`
- Unter „Inhalt der Partition“ steht nur `remote_services` mit 0 Byte.

Was das Skript macht:
1. MBR anlegen, darin FAT32 mit 4 GB und Boot-Flag (per `fdisk`).
2. Die leere Datei `remote_services` erzeugen.
3. macOS-Metadaten (`.Spotlight-V100`, `.fseventsd`) ungemountet per `mtools` entfernen.

**Wichtig:** Den Stick danach **nicht** im Finder öffnen, sonst legt macOS neue Metadaten an. Falls doch, `! sudo bash scripts/prepare-usb-stick.sh diskN --nur-bereinigen` ausführen.

---

## 3. Direktverbindung Mac ↔ Lautsprecher

**3.1** Ethernet-Anschluss des Macs ermitteln (Assistent):
```
networksetup -listallhardwareports
```
Den Eintrag mit physischem Ethernet merken, z. B. „Thunderbolt Ethernet Slot 0“, „USB 10/100/1000 LAN“ oder „Ethernet“, samt Gerät (`enX`).

**3.2** Der Nutzer aktiviert die **Internetfreigabe**:
1. Systemeinstellungen → Allgemein → Teilen → Internetfreigabe → ⓘ.
2. „Verbindung teilen von“: **WLAN**.
3. „An Geräte mit“: **nur** den Ethernet-Anschluss aus 3.1.
4. „Fertig“, Schalter **ein**, Rückfrage bestätigen.

Voraussetzung: Der Mac ist per WLAN online. Ist er nur per Kabel online, gilt Abschnitt 11, Fall A.

**3.3** Der Nutzer schließt das Gerät an:
1. Netzstecker des SoundTouch ziehen.
2. LAN-Kabel: Mac ↔ Ethernet-Buchse des SoundTouch.
3. Wartungs-Stick in die **USB-A-Buchse** des SoundTouch stecken (ST10: per OTG-Adapter in die Micro-USB-Buchse).
4. Netzstecker einstecken und **90 Sekunden** warten, bis das Display die Uhrzeit bzw. den Standby zeigt.

**3.4** Gerät finden (Assistent):
```
ifconfig bridge100 | grep 'inet '                        # erwartet: 192.168.2.1
grep -B2 -A4 'ip_address=192.168.2.' /private/var/db/dhcpd_leases | grep -E 'name|ip_address'
arp -a -i bridge100
```
Die IP des Lautsprechers (Name meist `SoundTouch-…`) in `scripts/ssh_config` als `HostName` eintragen:
```
sed -i '' 's/^  HostName .*/  HostName <IP>/' scripts/ssh_config
```

**3.5** Erreichbarkeit und Modell prüfen:
```
nmap -Pn -p 22,23,443,8090 <IP> | grep -E '^[0-9]+/'
curl -s http://<IP>:8090/info | xmllint --format - | grep -E '<name>|<type>|softwareVersion|variant'
ssh -F scripts/ssh_config soundtouch 'id; uname -m'
```
**Prüfkriterium:** Port 8090 und 22 sind offen. `id` liefert `uid=0(root)`, ohne Passwort. Modell und Firmware notieren.

Hinweis zur Meldung „Pseudo-terminal will not be allocated“: Die ist harmlos.

---

## 4. Bestandsaufnahme (nur lesend)
```
scripts/inventory.sh
```
Die Rohdaten landen in `backup/round1/` (gitignored). Kurz prüfen:
```
ssh -F scripts/ssh_config soundtouch 'cat /proc/mtd; df -h /mnt/nv; grep rc.local /etc/init.d/shelby_local; ls /mnt/nv/BoseApp-Persistence/1/'
```
**Prüfkriterium:**
- `/etc/init.d/shelby_local` enthält `[ -x /mnt/nv/rc.local ] && /mnt/nv/rc.local`.
- Auf `/mnt/nv` sind ≥ 15 MB frei.

Fehlt der Haken, gilt Abschnitt 11, Fall F.

---

## 5. Kurzcheck der Ausgangslage (Nutzer)
Der Nutzer prüft kurz Bluetooth (koppeln, abspielen), AUX (falls vorhanden) und die Lautstärke per Fernbedienung, damit später vergleichbar ist, ob alles wie vorher funktioniert.

---

## 6. Backup (hartes Gate)
```
scripts/backup.sh
```
Dauer etwa 4 Minuten. Ergebnis: `backup/<Zeitstempel>/` mit allen 13 NAND-Partitionen (`nanddump`), `mnt-nv.tar.gz`, `/etc`, `/opt/Bose/etc`, U-Boot-Env, iptables und API-XMLs. Eine Kopie bleibt auf dem Stick.

**Prüfkriterium:** Die letzte Zeile lautet `OK: Backup verifiziert in backup/<ts>`, alle Zeilen `: OK`.

Zusätzlich die Fehlerzähler des Flash prüfen:
```
ssh -F scripts/ssh_config soundtouch 'for m in /sys/class/mtd/mtd[0-9] /sys/class/mtd/mtd1[0-2]; do echo "$(basename $m) bad=$(cat $m/bad_blocks) eccfail=$(cat $m/ecc_failures)"; done'
```
`ecc_failures` muss überall 0 sein. „Corrected bitflips“ sind normal.

Den Restore-Weg im Trockenlauf prüfen:
```
scripts/restore-nv.sh --dry-run        # erwartet: 0 abweichend, 0 nur auf dem Gerät
```

---

## 7. Installation
```
scripts/install.sh
```
Ablauf:
1. Build und Tests (`go vet`, `go test`).
2. Originale sichern (`/mnt/nv/strev/etc/orig`).
3. Firewall-Skript aus dem Original ableiten.
4. Dateien übertragen und Prüfsummen vergleichen.
5. Neustart. Danach zeigt das Display 30 s lang den Boot-Bildschirm mit `https://<IP>` und dem Sitzungspasswort.

**Prüfkriterium:** Am Ende stehen `Weboberfläche: HTTP 200` und der Zertifikats-Fingerabdruck.

**7.1 Zugang nach der Installation.**
- **SSH** bleibt ohne Passwort, solange der Wartungs-Stick steckt. Für Skripte, die eine Passwortabfrage stellen könnten:
  ```
  export STREV_PW_FILE=/dev/null SSH_ASKPASS="$PWD/scripts/askpass.sh" SSH_ASKPASS_REQUIRE=force
  scripts/status.sh
  ```
- **Weboberfläche:** Der Nutzer liest das Sitzungspasswort im Display ab. Es gilt bis zum nächsten Neustart. Für `scripts/test-web.sh` übergibt er es als `STREV_PW=NNNN-NNNN scripts/test-web.sh`. Verpasst? `scripts/passwort-neu.sh` zeigt ein neues an.

**Prüfkriterium für `status.sh`:**
- Zwei `strev`-Prozesse, `web` mit `uid=65534`.
- Vier Bind-Mounts.
- Override „aktuell“.
- OUTPUT endet mit `-j STREV_OUT` und `-j DROP`.
- Die 6 Presets tragen die Standardnamen.

---

## 8. Tests

### 8.1 Automatisch (Assistent)
```
scripts/test-web.sh          # erwartet: "… bestanden, 0 fehlgeschlagen"
```
Der Test prüft TLS (1.0/1.1 abgelehnt, 1.2/1.3 möglich), das Zertifikat (läuft nie ab), Security-Header, Zugriff ohne Login, Pfad-Traversal, Login mit und ohne CSRF, Cookie-Attribute, CSRF, `Origin` (fremd und `null`), über 30 bösartige Eingaben (Shell-, HTML-, XML-, CRLF-Injection, Schemata, Überlänge, alle abgelehnt und Presets unverändert) und Logout.
Den **Sperrtest** erst ganz am Ende ausführen, weil er den Mac 5 Minuten aussperrt: `scripts/test-web.sh --lockout`.

### 8.2 Tasten (Nutzer)
Der Nutzer drückt am Gerät **1 bis 6** und auf der Fernbedienung **1 bis 6** und meldet je Taste Ton ja/nein sowie den Displaytext. Erwartet: die Standardbelegung (README bzw. `docs/STREAMS.md`).

### 8.3 Weboberfläche (Nutzer)
1. Im Browser auf dem Mac `https://<IP>/` öffnen.
   - Bei **Chrome** mit `ERR_ADDRESS_UNREACHABLE`: Systemeinstellungen → Datenschutz & Sicherheit → **Lokales Netzwerk** → Chrome einschalten, Chrome mit ⌘Q beenden und neu starten.
   - Alternativ Safari verwenden.
2. Die Zertifikatswarnung bestätigen. Der SHA-256-Fingerabdruck muss dem aus `install.sh` entsprechen.
3. Den Cursor im ersten der 8 Ziffernfelder prüfen. Das Sitzungspasswort aus dem Display eintippen: Jede Ziffer springt weiter, Backspace löscht rückwärts. Dann **Anmelden** klicken.
4. Taste 6 umbenennen und **Speichern** klicken → Taste 6 am Gerät zeigt sofort den neuen Namen. Danach wieder zurückbenennen.
5. Bei einer Taste auf **Testen** klicken → „Stream ist abspielbar“.

### 8.4 WLAN (Nutzer)
Voraussetzung: Das Ziel-WLAN funkt auf **2,4 GHz** mit WPA/WPA2. Beim iPhone-Hotspot „Kompatibilität maximieren“ einschalten und die Hotspot-Seite offen lassen.
1. Seite **WLAN** → „WLANs suchen / aktualisieren“ → Netz wählen → Passwort eingeben → **Verbinden & testen**.
2. Das Wartefenster abwarten (etwa 1–2 Minuten), die Seite lädt sich selbst neu, sobald das Gerät wieder antwortet. Erwartet: „Verbindung erfolgreich getestet, das WLAN ist gespeichert“, das Netz steht unter „Gespeicherte WLANs“. Kein Browser-Dialog „Passwort speichern?“.
3. LAN-Kabel ziehen und 30–60 s warten → das Gerät hängt im WLAN, Taste 4 spielt.
4. LAN-Kabel wieder stecken → nach etwa 30 s ist wieder LAN aktiv (WLAN aus).
5. Entfernen: bei einem Netz „Entfernen“ (nur vorgemerkt, kein Neustart), dann in der Leiste unten „Übernehmen & neu starten“ → das Gerät startet neu, danach neu anmelden, das Netz fehlt in der Liste.
6. Ablauf jedes Tests: `ssh -F scripts/ssh_config soundtouch cat /mnt/nv/strev/wifitest.log`.

Danach prüft der Assistent, ob Firewall und Mounts die Netzwechsel überstanden haben:
```
scripts/status.sh | sed -n '/Firewall OUTPUT/,/STREV_OUT:/p'   # erwartet: 15 Regeln, Ende -j STREV_OUT / -j DROP
```

### 8.5 Bestehende Funktionen (Nutzer)
Bluetooth (koppeln und abspielen), AUX, Lautstärke und Ein/Aus per Fernbedienung, AirPlay (falls genutzt).

### 8.6 Persistenz (Nutzer und Assistent)
Der Nutzer zieht den Netzstecker 10 s und steckt ihn wieder ein. Der Assistent wartet 90 s und führt `scripts/status.sh` aus (gleiche Prüfkriterien wie 7.1). Der Nutzer drückt eine Taste.

### 8.7 Isolation (Nutzer startet, Assistent wertet aus)
```
scripts/capture.sh     # zeigt den sudo-tcpdump-Befehl
```
Der Nutzer startet den angezeigten Befehl mit `!`. Dann:
1. Netzstecker 10 s ziehen.
2. Nach dem Start alle 6 Tasten je 30 s abspielen.
3. 10 Minuten warten.
4. Den Mitschnitt mit Ctrl+C beenden.

Der Assistent wertet aus: `scripts/capture.sh backup/capture-<ts>.pcap`.

**Erwartung:** Ziele nur Sender-IPs (TCP 443/80) und `192.53.103.103/104/108` (PTB, UDP 123). DNS-Anfragen nur für Sender- und PTB-Namen, **keine** mit `bose`, `amazon`, `spotify`. Findet sich doch ein Name, kommt er in `src/device/hosts`, danach folgt `scripts/install.sh`, und der Test wird wiederholt.

### 8.8 Notschalter (Assistent, optional, empfohlen)
```
ssh -F scripts/ssh_config soundtouch 'touch /media/sda1/strev_aus; sync'
```
Das Gerät startet binnen 5 s neu. Nach 90 s prüfen (jetzt mit **leerem** Passwort, Originalzustand):
```
STREV_PW_FILE=/dev/null ssh -F scripts/ssh_config soundtouch 'tail -1 /var/volatile/strev-rc.log; pidof strev || echo aus; grep -c " /etc/" /proc/mounts'
```
Erwartet: „Notschalter aktiv“, `aus`, `0`. Der Askpass-Helfer liefert dabei ein leeres Passwort.

Zurücknehmen:
```
STREV_PW_FILE=/dev/null ssh -F scripts/ssh_config soundtouch 'rm -f /mnt/nv/strev_aus /media/sda1/strev_aus; sync; reboot'
```
Nach 90 s ist `scripts/status.sh` wieder vollständig.

---

## 9. Sender ändern
Über die Weboberfläche (Abschnitt 8.3). Erlaubt sind offizielle direkte Stream-URLs der Sender (http/https, MP3/AAC), keine TuneIn- oder Verzeichnis-Links. Vor dem Speichern **Testen** klicken.

---

## 10. Endzustand (Nutzer, ohne Assistent)
1. Es gibt kein dauerhaftes Passwort: Nach jedem Start steht das Sitzungspasswort 30 s im Display.
2. Über die Weboberfläche das Heim-WLAN einrichten (8.4), falls das Gerät per WLAN laufen soll.
3. LAN-Kabel ziehen bzw. das Gerät an den Router hängen. Das Gerät bekommt eine neue IP im Heimnetz (Router-Liste), die Oberfläche ist unter `https://<neue IP>/` erreichbar.
4. **Wartungs-Stick abziehen.** Ohne Stick ist im Heimnetz nur HTTPS offen. Den Stick aufbewahren.
   - **Notschalter-Stick** (für den Notfall, z. B. Passwort vergessen): Stick an den Mac stecken, `! sudo bash scripts/prepare-usb-stick.sh diskN --notschalter`. Dadurch liegen `remote_services` und `strev_aus` darauf. Diesen Stick ins Gerät stecken: Es startet im Originalzustand mit leerem root-Passwort.
   - Zurück zum Wartungs-Stick: `! sudo bash scripts/prepare-usb-stick.sh diskN --nur-bereinigen`.
5. Die Internetfreigabe am Mac ausschalten.
6. Für spätere Wartung in `scripts/ssh_config` die neue IP eintragen und den Stick stecken.

---

## 11. Fehlerbilder und feste Reaktionen

| Fall | Symptom | Reaktion |
|---|---|---|
| A | Mac nur per Kabel online, Internetfreigabe nicht möglich | Gerät an den Heimrouter anschließen statt an den Mac, IP aus der Router-Liste, weiter mit 3.5. Die Isolationsmessung 8.7 entfällt dann (kein Mitschnitt am Mac), stattdessen `netstat -tun` am Gerät beobachten |
| B | Keine IP nach 3 min | Internetfreigabe aus/ein, Gerät 10 s stromlos. Nach zwei Versuchen: Gerät an den Router (Fall A) |
| C | Port 22 und 23 geschlossen | Stick prüfen (nur `remote_services`, Boot-Flag: `fdisk /dev/diskN` zeigt `*1:`). Den Stick per OTG in die **Micro-USB**-Buchse stecken und stromlos neu starten. Bleibt es zu: Abbruch, die Firmware unterstützt die Methode nicht |
| D | `ssh: no matching host key type` | `scripts/ssh_config` enthält `HostKeyAlgorithms +ssh-rsa`. Bei KEX- oder Cipher-Fehlern ergänzen: `KexAlgorithms +diffie-hellman-group14-sha1,diffie-hellman-group1-sha1` und `Ciphers +aes128-cbc,aes256-cbc` |
| E | SSH meldet `Permission denied` | SSH sollte ohne Passwort gehen (Askpass wie in 7.1). Klappt es nicht: **keine Passwörter probieren**. Den Nutzer den Notschalter-Stick erstellen lassen (`! sudo bash scripts/prepare-usb-stick.sh diskN --notschalter`) und einstecken. Das Gerät startet im Originalzustand, dann `ssh …` ohne Passwort → `rm -f /media/sda1/strev_aus` → `scripts/install.sh` |
| F | `shelby_local` ohne `rc.local`-Haken oder `/mnt/nv` zu klein | **Abbruch**. Diese Firmware passt nicht zur Lösung, nichts installieren |
| G | Browser: `ERR_ADDRESS_UNREACHABLE` | Chrome braucht die macOS-Erlaubnis „Lokales Netzwerk“ (8.3), oder Safari nutzen |
| H | Login-Seite: „Noch kein Sitzungspasswort vorhanden“ oder Login scheitert | `scripts/install.sh` erneut ausführen (setzt die Rechte `750 root:nogroup` auf `data/`). Die Seite mit ⌘R neu laden. Den Grund zeigt `ssh … tail /var/volatile/strev/web.log` |
| I | WLAN: „Keine IP-Adresse …“ oder Netz nicht in der Liste | Das Netz funkt nur auf 5 GHz oder mit WPA3. 2,4 GHz/WPA2 einschalten (iPhone: „Kompatibilität maximieren“, Hotspot-Seite offen lassen) |
| J | WLAN: „Anmeldung fehlgeschlagen“ | Passwort bzw. Groß- und Kleinschreibung der SSID prüfen, den Test wiederholen |
| K | Nach dem WLAN-Test über LAN nicht erreichbar (Radio läuft aber) | 60 s warten: `core` schaltet eth0 garantiert wieder ein und stellt die INPUT-Regel der Bose-Firewall wieder her (`strev-fw.sh input`), der Wächter prüft beides alle 30 s. Ursache steht in `/mnt/nv/strev/wifitest.log`. Sonst den Netzstecker 10 s ziehen |
| L | Taste spielt nicht | `scripts/status.sh` und `ssh … tail -30 /var/volatile/strev/core.log`. Steht „stream …: Sender nicht erreichbar“, die URL in der Oberfläche mit **Testen** prüfen und ersetzen |
| M | Gerät verhält sich nach einer Änderung falsch | Notschalter (8.8), dann `scripts/uninstall.sh` oder den Fehler beheben |
| N | Boot-Schleife | Stick mit `strev_aus` stecken (der Wächter ab S97 greift, bevor BoseApp startet), sonst Factory Reset (Taste 1 + Lautstärke− beim Einstecken) |

---

## 12. Modellhinweise
- **SoundTouch 20 Serie I/II** (`variant=spotty`): vollständig getestet.
- **SoundTouch 30** (`mojo`): Es gibt einen Bericht, dass `remote_services` an der USB-A-Buchse unter FW 27.0.6 nicht griff. Dann die OTG-Variante nutzen (Fall C). Ansonsten ist die Architektur gleich.
- **SoundTouch 10**: eigener, getesteter Ablauf in [`DREHBUCH-ST10.md`](DREHBUCH-ST10.md) (USB-Kabel statt LAN, Stick einmal per OTG, Sprachansage statt Display). Ein Stereopaar vorher **auflösen** (es gibt einen Bricking-Bericht).
- Modelle mit WLAN/BT-Combo-Chip (neuere Generationen) leiten eventuell nur feste Ports weiter. Port 443 ist dann eventuell aus dem LAN nicht erreichbar. In 8.3 prüfen. Ist er nicht erreichbar, nicht weiter installieren und das Problem dokumentieren.
- `src/device/hosts` stammt aus den Programmen des ST20. Auf anderen Modellen nach der Installation die Sperrliste neu ableiten:
  ```
  ssh -F scripts/ssh_config soundtouch 'for f in /opt/Bose/* /usr/bin/* /usr/sbin/*; do strings "$f" 2>/dev/null; done | grep -oiE "([a-z0-9-]+\.)+(bose\.(com|io)|bosecm\.com|amazonaws\.com|spotify\.com|alexa\.com|amazonalexa\.com)" | sort -u'
  ```
  Fehlende Namen in `src/device/hosts` ergänzen und `scripts/install.sh` ausführen.

---

## 13. Referenz
- Architektur und Sicherheit: `docs/ARCHITEKTUR.md`
- Restore: `docs/RESTORE.md`, Backup: `docs/BACKUP.md`
- Sender und TLS: `docs/STREAMS.md`
- Testprotokoll des Referenzgeräts: `docs/TESTPROTOKOLL.md`
- Offene Punkte: `docs/TODO.md`
- Rechercheergebnisse: `research/`
