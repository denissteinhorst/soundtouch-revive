# Plan – Runde 1: Recherche + verifizierte Verbindung zum SoundTouch 30

## Kontext
Bose hat die SoundTouch-Cloud am 06.05.2026 abgeschaltet. Seitdem sind die Preset-Tasten tot, alles andere läuft (BT, AUX, Fernbedienung). Ziel des Gesamtprojekts: Presets lokal wiederbeleben + kleiner HTTPS-Webdienst auf dem Gerät. **Diese Runde** schafft nur die Grundlage: Recherche dokumentieren, reproduzierbaren Root-Shell-Zugang herstellen, nur lesend inventarisieren, dann Umschalt-Signal.

## Rechercheergebnis (Kurzfassung – wird in Schritt 1 nach `research/` geschrieben)

**Zugangsmethoden, bewertet:**
| Methode | Zuverlässigkeit | Risiko | FW-Abhängigkeit |
|---|---|---|---|
| **A: USB-Stick mit leerer Datei `remote_services`** (FAT32, MBR, Boot-Flag, macOS-Müll entfernt) → nach Neustart SSH Port 22 / Telnet 23, `root` ohne Passwort | hoch (vielfach berichtet, auch FW 27.0.6); ein ST30-Bericht scheiterte am USB-A-Port | sehr gering – Gerät liest nur den Stick, nichts wird geschrieben | wirkt auch auf finaler FW 27.0.6 |
| A': wie A, aber Stick per **Micro-USB-OTG-Adapter** am Micro-USB-Port | Berichte: funktioniert, wo USB-A scheiterte | sehr gering | – |
| B: Port 17000 (TAP-Konsole), `remote_services on` | auf 27.x **funktioniert es nicht mehr** | **hoch**: Befehle wie `demo enter` (Werksmodus) oder `sys configuration …` schreiben dauerhaft | stark |
| C: lokale HTTP-API Port 8090 (`/info`, `/presets`, `/sources`) | hoch, keine Shell | null bei GET | – |
| D: Micro-USB ↔ Mac = USB-Netzwerk, Gerät unter `203.0.113.1:8090` | laut Bose-Support | null | – |

→ **Gewählt: A über LAN direkt; Fallback A'.** C für die Vorabprüfung. B wird in Runde 1 **nicht** benutzt (Gefahr, versehentlich etwas zu ändern).

**Fakten:** ST30-Rückseite: Ethernet RJ45, USB-A (Update per Stick), Micro-USB-B (Setup/Service), 3,5-mm-AUX. Finale FW 27.0.6 (z. B. `27.0.6.46330.5043500`, Variante „mojo“). Embedded-Linux mit BusyBox, Root-FS standardmäßig read-only (`rw` schaltet auf rw – **in Runde 1 verboten**), persistente Partition `/mnt/nv` (~31 MB). Das Root-FS hat nur ein paar MB frei. Init: `/etc/init.d/*`. SSH-Server ist alt und bietet nur die Host-Keys `ssh-rsa`/`ssh-dss` an. Der Mac hat OpenSSH 10.3, in dem `ssh-dss` entfernt wurde → `-oHostKeyAlgorithms=+ssh-rsa` ist nötig. Presets liegen in `/mnt/nv/BoseApp-Persistence/1/Presets.xml`, die Quellen in `Sources.xml` (kann Tokens enthalten → sensibel). Cloud-Endpunkte stehen in `/opt/Bose/etc/SoundTouchSdkPrivateCfg.xml` und lassen sich per `/mnt/nv/OverrideSdkPrivateCfg.xml` überschreiben (`margeServerUrl`, `statsServerUrl`, `swUpdateUrl`, `bmxRegistryUrl`). Ein kaputtes XML dort kann eine Reboot-Schleife auslösen. Lokaler HTTP-Server (Port 8080) liefert `/opt/Bose/html`.

**Community-Projekte (Hintergrund für Runde 2):** soundcork (Cloud-Emulation per Override-XML), AfterTouch/gesellix (Go-Binary ~15 MB on-device, Init-Skript `/etc/init.d/aftertouch`, Ports 8000/17008), Soundploy (komplett on-device, lokale BMX-Registry + `/opt/Bose/html/1..6.json`, empfiehlt HTTP-Streams wegen alter CA-Liste), soundtouch-tiny, SixBack (ESP32), HA-„SoundTouch Bridge“ (WebSocket 8080 + UPnP 8091). Bose hat die offizielle SoundTouch Web API als PDF veröffentlicht.

**Risiken beim Verbinden:** Stick-Methode praktisch risikolos. Factory Reset (Taste 1 + Lautstärke− beim Einstecken) löscht die Konfiguration, die Firmware bleibt. Ein Firmware-Update ist nicht mehr möglich (Cloud weg), deshalb ist ein Brick schwer zu beheben → in Runde 1 nichts schreiben. Den Port 17000 nicht anfassen.

**LAN-Direktverbindung:** macOS-**Internetfreigabe** (Quelle WLAN `en0` → an „Thunderbolt Ethernet Slot 0“ `en8`). Der Mac wird zu 192.168.2.1 auf `bridge100`, das Gerät bekommt per DHCP 192.168.2.x **und hat Internet** (für Stream-Tests in Runde 2). Link-Local (169.254.x) als Fallback, allerdings ohne Internet.

**Quellen:**
- https://github.com/deborahgu/soundcork
- https://github.com/deborahgu/soundcork/issues/172
- https://github.com/gesellix/Bose-SoundTouch
- https://github.com/gesellix/Bose-SoundTouch/blob/main/scripts/on-device-install/README.md
- https://github.com/gesellix/Bose-SoundTouch/issues/221
- https://gesellix.github.io/Bose-SoundTouch/docs/guides/SURVIVAL-GUIDE/
- https://gesellix.github.io/Bose-SoundTouch/docs/guides/MIGRATION-SAFETY/
- https://github.com/opencloudtouch/opencloudtouch/issues/575
- https://gist.github.com/gmuth/3cb7945df6654a965a8a4c60de2627b5
- https://timvw.be/2026/02/17/keep-your-bose-soundtouch-speaker-alive-after-the-shutdown/
- https://hackaday.com/2014/09/30/finding-a-shell-in-a-bose-soundtouch/
- http://flarn2006.blogspot.com/2014/09/hacking-bose-soundtouch-and-its-linux.html
- https://support.bose.de/article/st30-speakerwireless-understanding-the-rear-inputs---ka08c000000hgkvaae
- https://support.bose.com/s/article/st30iii-speakerwireless-determining-the-mac-address---ka08c000001pxzoaa2
- https://www.bose.com/soundtouch-end-of-life
- https://assets.bosecreative.com/m/496577402d128874/original/SoundTouch-Web-API.pdf
- https://community.home-assistant.io/t/bose-soundtouch-bridge-revive-preset-buttons-after-the-2026-cloud-retirement/1009933
- https://borncity.com/blog/2026/06/11/bose-soundtouch-geraete-nach-dem-6-mai-2026-offline-betreiben-loesungssammlung/

## Begründete Ausnahme vom Änderungsverbot
Keine. Die Stick-Methode verändert nichts am Gerät. `touch /mnt/nv/remote_services`, also SSH ohne Stick dauerhaft machen, ist eine Änderung → **nicht in Runde 1**. Die Reproduzierbarkeit wird mit gestecktem Stick nachgewiesen.

---

## Umsetzungsschritte (Sonnet)

### Schritt 1 – Repo-Struktur + Recherche ablegen (Claude)
1. Verzeichnisse anlegen: `research/ research/raw/ backup/ src/ scripts/ docs/`, jeweils mit `.gitkeep` (außer `backup/`).
2. `.gitignore`: `backup/`, `.DS_Store`, `*.local`.
3. Dateien schreiben (Inhalt = Rechercheabschnitt oben, ausführlicher, Deutsch, mit Quellen):
   - `research/01-zugangsmethoden.md` (Tabelle + Details zu A/A'/B/C/D, USB-Vorbereitung, SSH-Optionen)
   - `research/02-netzwerk-mac.md` (Internetfreigabe, Link-Local, Discovery)
   - `research/03-systemaufbau-und-presets.md` (Linux/BusyBox, `/mnt/nv`, Override-XML, Presets.xml, Port 8080/8090, Community-Projekte)
   - `research/04-risiken.md`
4. `docs/PLAN.md` = dieser Plan (Kopie) + Abschnitt „Fortschritt Runde 1“.
5. `README.md`: Platzhalter auf Deutsch (Projektziel, Verweis auf docs/).
6. Commit: `Runde 1: Projektstruktur und Recherche`.

### Schritt 2 – Mac-Tools (Claude)
- `brew install nmap telnet`.
- Prüfen: `nmap --version`, `telnet` vorhanden. Abbruch, wenn brew fehlschlägt → dem Nutzer melden.
- `scripts/ssh_config` anlegen:
  ```
  Host soundtouch
    HostName 192.168.2.2          # wird in Schritt 6 durch die echte IP ersetzt
    User root
    HostKeyAlgorithms +ssh-rsa
    PubkeyAcceptedAlgorithms +ssh-rsa
    StrictHostKeyChecking accept-new
    UserKnownHostsFile ~/.ssh/known_hosts_soundtouch
    ConnectTimeout 10
  ```
  Aufruf künftig: `ssh -F scripts/ssh_config soundtouch '<cmd>'`.

### Schritt 3 – USB-Stick-Skript (Claude schreibt, Nutzer führt aus)
`scripts/prepare-usb-stick.sh <diskN>`:
- Prüft per `diskutil info -plist /dev/diskN`: `Internal=false`, `RemovableMedia`/external physical, Größe ≤ 256 GB. Sonst Abbruch.
- Zeigt Name/Größe an und verlangt die Eingabe `JA`.
- `diskutil partitionDisk /dev/diskN 1 MBR FAT32 BOSE 100%` (bei Sticks > 32 GB: `diskutil partitionDisk /dev/diskN 2 MBR FAT32 BOSE 4G "Free Space" EMPTY R`; das Skript nimmt immer die 4-GB-Variante).
- `diskutil unmountDisk /dev/diskN`; Boot-Flag: `printf 'f 1\nw\nq\n' | sudo fdisk -e /dev/diskN`; danach `fdisk /dev/diskN` → Partition 1 muss `*` (aktiv) zeigen.
- `diskutil mountDisk /dev/diskN`; `sudo mdutil -i off /Volumes/BOSE`; `touch /Volumes/BOSE/remote_services`; `rm -rf /Volumes/BOSE/.fseventsd /Volumes/BOSE/.Spotlight-V100 /Volumes/BOSE/.Trashes`; `dot_clean -m /Volumes/BOSE`; `touch /Volumes/BOSE/.metadata_never_index`, danach wieder löschen (nur `remote_services` soll bleiben).
- Kontrolle: `ls -la /Volumes/BOSE` zeigt nur `remote_services` (0 Byte). `diskutil eject /dev/diskN`.
- Commit.

### Schritt 4 – Anleitung schreiben (Claude)
`docs/ANLEITUNG-VERBINDUNG.md` mit den physischen Schritten P1–P6 unten, je mit „Erwartung“ und „Wenn nicht“. Commit.

### Physische Schritte (Nutzer; **nach jedem Schritt auf Bestätigung warten**)
- **P1 – Stick identifizieren:** Stick an den Mac stecken. Claude führt `diskutil list external physical` aus und nennt `diskN` samt Größe. Der Nutzer bestätigt, dass es der richtige Stick ist (alle Daten darauf gehen verloren).
- **P2 – Stick formatieren:** Nutzer tippt `! sudo bash scripts/prepare-usb-stick.sh diskN` (sudo braucht das Passwort). Erwartung: Ausgabe „OK: remote_services angelegt, Boot-Flag gesetzt“, Stick ausgeworfen.
- **P3 – Mac-Netz:** Systemeinstellungen → Allgemein → Teilen → Internetfreigabe → „Verbindung teilen von: WLAN“, „An Geräte mit: Thunderbolt Ethernet Slot 0“ → Ein. Erwartung: Claude sieht `ifconfig bridge100` mit `inet 192.168.2.1`. (Wenn der Mac nur per Ethernet im Internet ist → melden, Fallback Link-Local.)
- **P4 – Kabel + Stick:** Lautsprecher vom Strom trennen. LAN-Kabel Mac-Adapter ↔ Ethernet-Port des ST30 einstecken. Stick in den **USB-A-Port** des ST30. Netzstecker wieder einstecken. Erwartung: Display/LED geht an, nach 60–90 s ist das Gerät bereit (Boot-Logo, danach Standby oder letzte Quelle). Die Link-LED am Ethernet-Port leuchtet.
- **P5 – (nur bei Fehlschlag von Schritt 6/7) OTG-Variante:** Strom trennen, Stick per Micro-USB-OTG-Adapter (Micro-B-Stecker → USB-A-Buchse, muss gekauft werden, falls nicht vorhanden) in den **Micro-USB-Port**, Strom an, 90 s warten.
- **P6 – Reproduzierbarkeitstest (nach Schritt 9):** Gerät 10 s vom Strom trennen, wieder einstecken, Stick bleibt drin, 90 s warten, bestätigen.

### Schritt 5 – Gerät finden (Claude, nach P4)
- `cat /private/var/db/dhcpd_leases`; `arp -a -i bridge100`; `dns-sd -B _soundtouch._tcp local.` (5 s, dann beenden).
- Erwartung: ein Eintrag mit Bose-MAC (ST30 Ethernet-MAC) und IP 192.168.2.x. In `scripts/ssh_config` als HostName eintragen und in `docs/PLAN.md` notieren.
- Keine IP nach 3 min: Nutzer schaltet die Internetfreigabe aus und wieder ein und startet das Gerät neu (Strom 10 s trennen), dann Schritt 5 wiederholen. Zusätzlich `arp -a -i en8` auf 169.254.x prüfen (Link-Local). Ist nach dem zweiten Versuch keine IP da → Umschalt-Signal („Planannahme widerlegt: Gerät bekommt keine IP über Ethernet“).

### Schritt 6 – Erreichbarkeit (Claude)
- `ping -c 3 <IP>` → 0 % Verlust.
- `nmap -Pn -p 22,23,80,8080,8090,8091,17000,17008 <IP>` → erwartet open: 8090 (immer), 22 und/oder 23 (bei Erfolg der Stick-Methode).
- Nur lesend: `curl -s http://<IP>:8090/info | xmllint --format -` → Firmware-Version, Typ, Gerätename, MACs nach `research/raw/api-info.xml`. Ebenso `/presets`, `/sources`, `/now_playing` → `research/raw/api-*.xml` (`/sources` nach `backup/round1/`, da evtl. sensibel).
- Wenn 22 und 23 geschlossen → P5 (OTG). Ist danach auch alles zu → Umschalt-Signal („Stick-Methode greift auf diesem ST30 nicht“). **Nicht** auf Port 17000 ausweichen.

### Schritt 7 – Shell + Befehl (Claude)
- `ssh -F scripts/ssh_config soundtouch 'uname -a; id; cat /proc/version'`.
- Fehler „no matching key exchange/cipher“ → in `scripts/ssh_config` ergänzen: `KexAlgorithms +diffie-hellman-group14-sha1,diffie-hellman-group1-sha1` und `Ciphers +aes128-cbc,aes256-cbc,3des-cbc` und erneut versuchen. Bietet das Gerät nur `ssh-dss` an (OpenSSH 10 kann das nicht) → Telnet: `telnet <IP> 23`, Login `root`. Für automatisierte Befehle dann `scripts/st-telnet.py` (Python `socket`, sendet Login + Befehl, liest bis zum Prompt).
- Erfolg: Ausgabe enthält `uid=0(root)`. In `docs/PLAN.md` exakt den funktionierenden Befehl notieren.
- Interaktiv: der Nutzer kann `! ssh -F scripts/ssh_config soundtouch` testen (optional).

### Schritt 8 – Dateiübertragung Gerät → Mac (Claude)
- `mkdir -p backup/round1`
- `ssh -F scripts/ssh_config soundtouch 'cat /etc/hostname /proc/mtd' > backup/round1/test.txt` und zusätzlich `scp -O -F scripts/ssh_config soundtouch:/proc/cpuinfo backup/round1/` (`-O` = altes SCP-Protokoll, weil vermutlich kein sftp-server da ist).
- Integrität: `ssh … 'md5sum /mnt/nv/BoseApp-Persistence/1/Presets.xml'` vs. `md5 -q` lokal nach `ssh … 'cat …' > backup/round1/Presets.xml` → Prüfsummen gleich.
- Nur-Telnet-Fall: `cat file | base64` per Telnet ausgeben und lokal dekodieren (busybox `base64` prüfen, sonst `uuencode`/`hexdump`).

### Schritt 9 – Reproduzierbarkeit
- P6 auslösen, danach Schritte 5–7 erneut (IP kann sich ändern → Leases prüfen). Erfolg = wieder `uid=0(root)`.

### Schritt 10 – Nur lesende Bestandsaufnahme (Claude)
Skript `scripts/inventory.sh` (läuft auf dem Mac, schickt per `ssh … 'sh -s'` eine Befehlsliste; **keine** Befehle, die schreiben; **kein** `rw`, kein `mount -o remount`, kein `touch`/`echo >`/`vi`, nichts auf Port 17000). Jede Sektion mit `echo "=== <name> ==="`, Fehler per `2>&1` mitnehmen:
```
uname -a; cat /proc/version; cat /proc/cpuinfo; cat /proc/meminfo; free; uptime
cat /proc/mtd; cat /proc/partitions; cat /proc/mounts; df -h; ls -la /dev/mtd* /dev/mmcblk* 2>&1
cat /etc/*release* /etc/version* 2>&1; ls -la /opt/Bose /opt/Bose/etc; cat /opt/Bose/etc/*.xml 2>&1 | head -400
ls -la /mnt/nv /mnt/nv/BoseApp-Persistence/1; cat /mnt/nv/BoseApp-Persistence/1/Presets.xml
cat /etc/inittab 2>&1; ls -la /etc/init.d /etc/rc*.d 2>&1; ps w; ps 2>&1
netstat -tlnup 2>&1 || netstat -tln; cat /etc/hosts /etc/resolv.conf
busybox 2>&1 | head -60; ls /bin /sbin /usr/bin /usr/sbin
for b in openssl curl wget python python3 lua perl nc httpd lighttpd dropbear sshd stunnel sqlite3 base64 sha256sum md5sum dd nanddump flash_erase; do printf "%s: " $b; which $b || echo -; done
openssl version 2>&1; ls /usr/lib /lib | grep -iE 'ssl|crypto|tls|mbed|wolf|gnutls'
ls -la /etc/ssl /etc/ssl/certs 2>&1 | head -40; ls -la /opt/Bose/html 2>&1
dmesg 2>&1 | tail -150; id; cat /etc/passwd
```
- Rohausgabe → `backup/round1/inventory-<datum>.txt` (gitignored, kann Seriennummern/Tokens enthalten).
- Daraus `research/GERAETEANALYSE.md` schreiben (Deutsch, strukturiert): Firmware, Kernel, CPU/Arch (ARMv7? Endianness, Hard-Float), RAM, Flash/MTD-Layout, Mounts (ro/rw/overlay/ubifs), freier Platz Root/`/mnt/nv`, Init-System, Prozesse, Ports, BusyBox-Applets, TLS-Libs + Version, Skriptsprachen, CA-Store, Preset-Speicherort/-Format, Cloud-URLs im SDK-Cfg, ob Override-XML existiert. Am Ende „Folgerungen für Runde 2“ (z. B. Binary-Ziel-Architektur, ob `dd`/`nanddump` fürs Backup verfügbar sind).
- Commit (ohne `backup/`).

### Schritt 11 – Umschalt-Signal
Genau wie in der Projektvorgabe: `docs/PLAN.md` mit erledigt / Befunde / Zugangsmethode (exakte Befehle) / offene Fragen ergänzen → committen → `osascript`-Mitteilung → Banner „Grund: Verbindung zum Gerät steht“ → anhalten.
Das Signal kommt **sofort** (mit „Planannahme widerlegt: …“), wenn eine der Abbruchbedingungen in den Schritten 5–7 greift.

## Verifikation (Definition „Verbindung steht“)
1. `ping` + `nmap` zeigen 8090 und 22/23 offen.
2. `ssh -F scripts/ssh_config soundtouch id` → `uid=0(root)`.
3. Eine Datei liegt in `backup/round1/` mit übereinstimmender Prüfsumme.
4. Nach Stromtrennung (P6) klappt 1–3 erneut mit den dokumentierten Schritten.
5. `research/GERAETEANALYSE.md` ist vollständig und committet. `git status` ist sauber, `backup/` ist nicht im Repo.

---

## Fortschritt Runde 1

- [x] Schritt 1: Projektstruktur und Recherche
- [x] Schritt 2: nmap 7.992 + telnet via brew, `scripts/ssh_config`
- [x] Schritt 3: `scripts/prepare-usb-stick.sh`
- [x] Schritt 4: `docs/ANLEITUNG-VERBINDUNG.md`
- USB-Stick: `/dev/disk6`, 7,8 GB, „NO NAME“ (FAT32)
- Befund: macOS sperrt `.Spotlight-V100` auf dem gemounteten Stick (`Operation not permitted`) → Skript bereinigt jetzt ungemountet per mtools (`brew install mtools`)
- [x] Schritt 5: Gerät per Internetfreigabe gefunden: `192.168.2.2` (DHCP-Lease, MAC `xx:xx:xx:xx:xx:xx`), Mac-Port `en8` (100baseTX FD)
- [x] Schritt 6: ping ok; offen: 22, 23, 80, 8080, 8090, 8091, 17000; 17008 filtered → Stick-Methode am **USB-A-Port** erfolgreich
- **Befund:** `/info` meldet `type=SoundTouch 20`, `variant=spotty`, `moduleType=sm2`, SCM-Firmware `27.0.1.46282.4378406` (2021-04-29), nicht 27.0.6 und nicht ST30 (`mojo`). **Vom Nutzer am Typenschild bestätigt: Das Gerät ist ein SoundTouch 20** (nicht 30). Für die Zugangsmethode egal, für Runde 2 relevant (ST20 ist in der Community am besten dokumentiert).
- [x] Schritt 7: `ssh -F scripts/ssh_config soundtouch` → `uid=0(root)`, Linux spotty 3.14.43+ armv7l. Nötig: `HostKeyAlgorithms +ssh-rsa`, kein KEX/Cipher-Zusatz
- [x] Schritt 8: `ssh … 'cat <datei>' > lokal` und `scp -O -F scripts/ssh_config soundtouch:<pfad> <ziel>` funktionieren; MD5 `Presets.xml` identisch (`19e45b82…`). `/proc`-Dateien nur per `cat` (scp liefert 0 Byte)
- MTD-Layout: A/B-Schema (Kernel-Ping/Pong, File-System-Ping/Pong), Persistent-Storage, Update-Staging, Manufacturing-Data
- [x] Schritt 9: Reproduzierbarkeit: nach Stromtrennung wieder 192.168.2.2, Port 22 offen, `uid=0(root)` (Uptime 63 s)
- [x] Schritt 10: `scripts/inventory.sh` (nur lesend) → `research/GERAETEANALYSE.md`

## Zusammenfassung Runde 1 (Umschalt-Signal, 26.10.2026)

**Erledigt:** Recherche (`research/01–04`), Repo-Struktur, USB-Stick vorbereitet, Direktverbindung, Root-Shell, Dateiübertragung, Reproduzierbarkeit, Bestandsaufnahme. **Am Gerät wurde nichts verändert** (keine Datei geschrieben, kein `rw`, Port 17000 nicht benutzt).

**Befunde:**
- Gerät ist ein **SoundTouch 20** (`spotty`), nicht 30. Firmware **27.0.1** (nicht 27.0.6).
- AM335x ARMv7-hf, 120 MB RAM, Kernel 3.14.43, Root-FS ubifs **ro** mit 4,4 MB frei, `/mnt/nv` rw mit 29,7 MB frei.
- NAND mit **A/B-Schema** (Kernel/FS Ping/Pong), `nanddump` vorhanden. Der USB-Stick ist am Gerät rw unter `/media/sda1` eingehängt (Backup-Ziel).
- **`/mnt/nv/rc.local`** wird beim Booten von `/etc/init.d/shelby_local` ausgeführt → persistenter Autostart ohne Root-FS-Änderung.
- `remote_services_enabled` prüft `/etc`, `/mnt/nv`, `/tmp/remote_services`. Der USB-Hook (`/etc/udev/scripts/mount.sh`) legt `/tmp/remote_services` an und startet sshd/telnetd sofort.
- Root-Passwort leer, OpenSSH 6.6. Die **Bose-Firewall** lässt auf eth0/wlan0 nur das eigene Subnetz zu.
- Kein Python/Lua, Perl kaputt. BusyBox 1.19.4 (httpd ohne TLS), OpenSSL 1.0.2 (TLS 1.2), curl 7.50.3.
- CA-Store ohne ISRG Root X1/USERTrust → HTTPS-Streams wahrscheinlich problematisch.
- Alle 6 Presets sind TuneIn-`stationurl` (Cloud-Auflösung, jetzt tot).

**Funktionierende Zugangsmethode (exakt):**
1. Stick (MBR, FAT32 4 GB, Boot-Flag, nur `remote_services`): `sudo bash scripts/prepare-usb-stick.sh diskN` (benötigt `brew install mtools`)
2. Stick in die **USB-A**-Buchse des SoundTouch, LAN-Kabel Mac (`en8`, Thunderbolt Ethernet Slot 0) ↔ Gerät
3. macOS-Internetfreigabe WLAN → Thunderbolt Ethernet Slot 0 → Gerät bekommt `192.168.2.2` (`cat /private/var/db/dhcpd_leases`)
4. Gerät stromlos machen, wieder einschalten, 90 s warten (oder Stick per Hotplug stecken)
5. `ssh -F scripts/ssh_config soundtouch` (root, kein Passwort; Config setzt `HostKeyAlgorithms +ssh-rsa`)
6. Dateien: `ssh -F scripts/ssh_config soundtouch 'cat <pfad>' > lokal` oder `scp -O -F scripts/ssh_config soundtouch:<pfad> <ziel>`

**Neue Nutzeranforderung (für Runde 2 verbindlich):** Das SSH-Root-Passwort ist **dasselbe wie das Webdienst-Passwort**. SSH darf **nicht aus dem Internet erreichbar** sein.

**Offene Fragen für die nächste Planung:**
1. Wie lässt sich das Root-Passwort setzen, obwohl `/etc/shadow` auf dem ro-Root-FS liegt (bind-mount aus `/mnt/nv` per `rc.local`, oder Root-FS gezielt ändern)? Muss Telnet (23) dann abgeschaltet werden, weil es kein Passwort nutzt?
2. Soll SSH dauerhaft ohne Stick laufen (`/mnt/nv/remote_services`)?
3. Preset-Mechanismus: BMX-Emulation lokal (Override-XML) oder ein anderes ContentItem? Was ist mit dem Display-Namen?
4. Wie sieht der Recovery-Weg aus (A/B-Slots, U-Boot-Env, USB-Update) und was löscht ein Factory Reset?
5. Wie wird der Webdienst gebaut (statische Go-Binary vs. BusyBox-httpd + TLS) und läuft er auf Port 443 als Nicht-root?
6. Müssen Streams wegen des alten CA-Stores über HTTP laufen?
7. Am Ende soll das Gerät ins Heimnetz (WLAN/LAN am Router) statt an den Mac → in Runde 2 einplanen.
