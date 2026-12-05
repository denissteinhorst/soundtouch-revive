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


---

# RUNDE 2

## Neue verbindliche Nutzeranforderungen (26.10.2026)
- Keine Verbindung nach außen außer zu den Radiosendern (beim Abspielen) und zu offiziellen öffentlichen NTP-Servern (PTB). **Kein einziger Zugriff auf Bose-URLs/-IPs**, auch nicht für die Zeit.
- Spotify Connect und Alexa dürfen wegfallen (bestätigt). BT, AUX, AirPlay (lokal), Fernbedienung bleiben.
- Aus dem Heimnetz erreichbar: nur Weboberfläche (HTTPS) und SSH (Wartung). Nichts aus dem Internet.
- SSH-Root-Passwort = Web-Passwort.
- Alle Änderungen persistent; nichts von Bose darf sie überschreiben.
- Netzwerk: Standard LAN/DHCP; WLAN-Verwaltung im Webinterface (SSID-Liste mit Aktualisieren, Passwort, „Verbinden & testen“); LAN hat immer Vorrang.

## Kontext
Runde 1 ist abgeschlossen (siehe `docs/PLAN.md`, `research/GERAETEANALYSE.md`): Es gibt Root-SSH über den USB-Stick `remote_services`, das Gerät ist ein **SoundTouch 20** (`spotty`, FW 27.0.1, AM335x ARMv7-hf, 120 MB RAM, Root-FS ubifs **ro**, `/mnt/nv` rw mit 29,7 MB frei) und hängt per Internetfreigabe am Mac (`192.168.2.2`).
Ziel dieser Runde ist die Definition of Done des Gesamtprojekts. Dazu kommen die verbindlichen Anforderungen, die der Nutzer in dieser Sitzung ergänzt hat:

1. **Vollständige Isolation:** Das Gerät baut **keine Verbindung nach außen** auf, nur zu den Radiosendern beim Abspielen eines Presets und zu **offiziellen öffentlichen NTP-Servern** (PTB). **Kein einziger Zugriff auf Bose-URLs oder -IPs**, auch nicht für die Uhrzeit. Spotify Connect und Alexa dürfen deshalb wegfallen (bestätigt). Bluetooth, AUX, AirPlay (lokal) und die Fernbedienung bleiben erhalten.
2. **Aus dem Heimnetz erreichbar** sind nur die Weboberfläche (HTTPS) und SSH zur Wartung. Aus dem Internet ist nichts erreichbar.
3. **SSH-Root-Passwort = Passwort der Weboberfläche.**
4. **Persistenz:** Alle Änderungen überstehen Neustarts. Nichts von Bose überschreibt sie. Jeder Bose-Mechanismus, der eingreift, wird aktiv neutralisiert.
5. **Netzwerk:** Standard ist LAN/DHCP. In der Weboberfläche gibt es eine **WLAN-Verwaltung**: SSID-Liste mit „Aktualisieren“, Passwort eingeben, Button „Verbinden & testen“. Steckt ein LAN-Kabel, hat **LAN immer Vorrang**.

## Verifizierte Grundlagen (Recherche und nur lesende Gerätechecks)
- **Autostart:** `/etc/init.d/shelby_local` (S97, **vor** S99SoundTouch) führt `/mnt/nv/rc.local` aus, wenn die Datei ausführbar ist. Das Root-FS wird dafür nicht angefasst.
- **Cloud-Umleitung:** BoseApp liest `/mnt/nv/OverrideSdkPrivateCfg.xml` (laut `strings`). Originalwerte in `/opt/Bose/etc/SoundTouchSdkPrivateCfg.xml`: `margeServerUrl`, `statsServerUrl`, `swUpdateUrl`, `bmxRegistryUrl`, dazu `usePandoraProductionServer`, `isZeroconfEnabled`, `saveMargeCustomerReport`.
- **Presets:** `POST :8090/storePreset` und `/removePreset` sind in BoseApp vorhanden. Body:
  `<preset id="N"><ContentItem source="LOCAL_INTERNET_RADIO" type="stationurl" location="/station?data=<base64(JSON)>" sourceAccount="" isPresetable="true"><itemName>NAME</itemName></ContentItem></preset>`.
  Ein Tastendruck löst `location` relativ zur Orion-`baseUrl` aus der BMX-Registry auf und holt per GET ein JSON `{"audio":{"hasPlaylist":false,"isRealtime":true,"streamUrl":"…","streams":[…]},"imageUrl":"","name":"…","streamType":"liveRadio"}`. Vorher holt das Gerät ein Token per `POST {baseUrl}/token`.
- **BMX-Registry** (Format laut gesellix `bmx_services.json`): `{"_links":{"bmx_services_availability":{"href":"../servicesAvailability"}},"askAgainAfter":1230482,"bmx_services":[{…"id":{"name":"LOCAL_INTERNET_RADIO","value":11},"baseUrl":"<BASE>/core02/svc-bmx-adapter-orion/prod/orion","streamTypes":["liveRadio"],"authenticationModel":{"anonymousAccount":{"autoCreate":true,"enabled":true}},"askAdapter":false,"_links":{"bmx_token":{"href":"/token"},"self":{"href":"/"}},"assets":{…}}]}`.
- `Sources.xml` enthält bereits `LOCAL_INTERNET_RADIO` mit Token.
- **WLAN:** `/performWirelessSiteSurvey` (GET → `<PerformWirelessSiteSurveyResponse><items><item ssid=… signalStrength=… secure=…><securityTypes><type>…`), `POST /addWirelessProfile` (`<addWirelessProfile timeout="30"><profile ssid="…" password="…" securityType="wpa_or_wpa2"/></addWirelessProfile>`), `/getActiveWirelessProfile`, `/networkInfo`. Der NetManager-Modus „auto“ bedeutet: Kabel hat Vorrang, ohne Kabel werden die gespeicherten WLAN-Profile genutzt. Die Firmware kennt den Zustand `ADD_PROFILE_ETHERNET_PLUGGED_IN`, der Test bei gestecktem Kabel ist also eventuell eingeschränkt (wird im Machbarkeitstest geprüft).
- **Firewall:** Der Bose-Prozess `Firewall` führt bei jeder Netzänderung `/etc/init.d/Firewalls/update_iptables eth0 wlan0` aus. Das Skript ersetzt die komplette `*filter`-Tabelle per `iptables-restore` und setzt OUTPUT auf ACCEPT. INPUT erlaubt nur das eigene Subnetz. Im Kernel fehlen `owner` und `REJECT`. Vorhanden sind die Matches `state`, `conntrack`, `tcp`, `udp`, `icmp` und die Targets `DNAT`, `SNAT`, `REDIRECT`, `MASQUERADE` sowie ACCEPT/DROP. **IPv6 gibt es im Kernel nicht.**
- **Zeit:** `/etc/ntpservers.txt` = `0.bose.pool.ntp.org`, `1.bose.pool.ntp.org`, `0.pool.ntp.org`, `time.nist.gov` (gelesen von `/opt/Bose/ClockSync` bzw. `APServer`).
- **SSH:** OpenSSH 6.6, `/etc/sshd_config` mit `PermitEmptyPasswords yes`, `PermitRootLogin yes`. Root-Passwort in `/etc/shadow` ist leer. `cryptpw -m sha512 -S <salt>` (Passwort über stdin) erzeugt `$6$…`.
- **Backup-Werkzeuge:** `nanddump` (Default: OOB weglassen, `--bb=skipbad`; wir verwenden `padbad`), `fw_printenv`, `sha256sum`, `tar`, `gzip`. Der USB-Stick ist rw unter `/media/sda1` eingehängt (3,7 GB frei).
- **Boot-Kette:** U-Boot `bootcmd=run nand_boot` = **immer Ping** (mtd6/mtd8). Pong (mtd7/9) ist der Update-Slot. U-Boot kann laut Env von USB laden, braucht dafür aber die serielle Konsole (Gerät öffnen). Wir fassen mtd0–9, 11 und 12 **nie** an.
- **Verifizierte Default-Streams** (vom Mac aus, 26.10.2026):
  | Taste | Sender | URL | Format |
  |---|---|---|---|
  | 1 | Radio Duisburg | `https://frontend.streamonkey.net/wf-radioduisburg/stream/mp3` | MP3 128, Redirect auf edgeNN |
  | 2 | Radio Oberhausen | `https://frontend.streamonkey.net/wf-radiooberhausen/stream/mp3` | MP3 128 |
  | 3 | Radio Hamburg | `https://rhh.streamabc.net/rhh-rhhlive-mp3-192-9338172` (Alternative AAC: `https://frontend.streamonkey.net/rhh-1036`) | MP3 192 |
  | 4 | 1LIVE | `https://wdr-1live-live.icecastssl.wdr.de/wdr/1live/live/mp3/128/stream.mp3` | MP3 128, 302 → rndfnk |
  | 5 | 1LIVE diggi | `https://wdr-1live-diggi.icecastssl.wdr.de/wdr/1live/diggi/mp3/128/stream.mp3` | MP3 128 |
  | 6 | Simulator Radio | `https://simulatorradio.stream/320` | MP3 320 |
  Für alle sechs gibt es auch HTTP-Varianten (`http://…icecast.wdr.de/…`, `http://frontend.streamonkey.net/…`, `http://simulatorradio.stream/320`).

## Architektur (Entscheidung)

```
Heimnetz ──HTTPS :443──► strev web  (uid nobody, Go)  ──loopback──►  strev core (root, 127.0.0.1:8181, Go)
Heimnetz ──SSH  :22 ───► sshd (Passwort = Web-Passwort)                 ├─ BMX-Registry + Orion (token/station)
                                                                       ├─ Cloud-Stubs (marge/stats/updates → schnelle 404)
BoseApp ──Preset-Taste──► Orion station ──► streamUrl = http://127.0.0.1:8181/stream/<n>
                                                                       ├─ Stream-Proxy → Sender (Go-TLS, eingebettete Mozilla-CAs)
                                                                       ├─ iptables-Kette STREV_OUT: öffnet genau IP:Port des Senders
                                                                       └─ Preset-Sync über :8090/storePreset, WLAN über :8090
```

- **Eine statische Go-Binary `strev`** (nur stdlib, `CGO_ENABLED=0 GOARCH=arm GOARM=7`) mit den Unterbefehlen `core`, `web`, `passwd`, `fingerprint`, `version`.
- **Isolation in drei Schichten:**
  1. **Egress-Firewall** `OUTPUT`: erlaubt sind lo, ESTABLISHED/RELATED, private Netze (Heimnetz, DNS zum Router, mDNS/SSDP), PTB-NTP (UDP 123 an die festen PTB-IPs) sowie die dynamische Kette `STREV_OUT`. Alles andere wird **DROP**pt.
  2. **`/etc/hosts`** (per Bind-Mount): Alle Bose-, Amazon-, Alexa-, Spotify-, IoT- und Telemetrie-Hostnamen zeigen auf `127.0.0.1`, die NTP-Pool-Namen auf PTB-IPs. So entstehen weder DNS-Anfragen noch Verbindungsversuche zu Bose.
  3. **Override-XML:** Alle vier Cloud-URLs zeigen auf `http://127.0.0.1:8181/…`. BoseApp bekommt dadurch schnelle lokale Antworten statt Timeouts.
- **Schutz gegen Überschreiben:** Bind-Mounts aus `/mnt/nv/strev/etc/` über `/etc/hosts`, `/etc/shadow`, `/etc/ntpservers.txt` und `/etc/init.d/Firewalls/update_iptables`. Die eigene Fassung von `update_iptables` = Original + eingefügte Egress-Regeln. Bose spielt unsere Regeln damit bei jedem Firewall-Lauf selbst mit ein. Zusätzlich prüft ein Wächter alle 30 s die Regeln, die Override-XML und die Mounts und stellt sie wieder her. Die Override-XML wird bei jedem Boot aus `/mnt/nv/strev/etc/` neu geschrieben.
- **Warum ein Proxy:** Ohne `owner`-Match kann die Firewall nicht nach Prozess filtern. Der Proxy löst den Sender-Hostnamen selbst auf, schaltet genau diese IP:Port frei und verbindet sich mit genau dieser IP. Nebeneffekt: Der veraltete CA-Store des Geräts spielt keine Rolle mehr, HTTPS-Streams laufen über das moderne Go-TLS.
- **Der Proxy ist keine offene Weiterleitung:** `/stream/<n>` bedient nur Slot n aus der aktuellen Konfiguration. Die Orion-Station-Antwort liefert nur dann eine Proxy-URL, wenn die `streamUrl` im `data` exakt einer konfigurierten URL entspricht. Sonst kommt 404.
- **Die Weboberfläche ist Master** für die Presets. Beim Start und beim Speichern gleicht `core` die Presets am Gerät ab und schreibt abweichende Slots per `/storePreset` neu.
- **Verworfene Alternativen:** Soundploy (schreibt ins Root-FS `/opt/Bose/html`), AfterTouch on-device (15 MB, große Codebasis, Cloud-Funktionen), TAP-Port 17000 (`envswitch` und `sys configuration` sind schwer zu prüfen und nicht transaktional), Patchen von Binaries oder Neu-Flashen (zu invasiv), BusyBox-httpd + Shell-CGI (kein TLS, Injection-Risiko), Ziel-IP-Allowlist ohne Proxy (BoseApp löst Namen selbst auf und bekommt bei CDN-Round-Robin andere IPs).

### Dateien auf dem Gerät
```
/mnt/nv/rc.local                         755 root   Notschalter + Aufruf strev-boot.sh
/mnt/nv/strev/bin/strev                  755 root   Go-Binary
/mnt/nv/strev/bin/strev-boot.sh          755 root   Bind-Mounts, Override, Firewall, Start, Wächter
/mnt/nv/strev/bin/strev-fw.sh            755 root   gibt Egress-Regeln im iptables-restore-Format aus
/mnt/nv/strev/etc/OverrideSdkPrivateCfg.xml
/mnt/nv/strev/etc/{hosts,shadow(600),ntpservers.txt,update_iptables(755)}
/mnt/nv/strev/etc/orig/                  Originale aus dem Root-FS (shadow, hosts, ntpservers.txt, update_iptables)
/mnt/nv/strev/data/config.json      600 root    Presets (Name+URL), Format-Version
/mnt/nv/strev/data/auth.json        640 root:<gid nobody>  PBKDF2-Hash
/mnt/nv/strev/web/                  700 nobody  tls/cert.pem, tls/key.pem (beim ersten Start erzeugt)
/var/volatile/strev/core.token      644 root    zufälliges Token für web→core (tmpfs, pro Boot neu)
```

## Schritt 0 – Plan sichern
Diesen Plan als Abschnitt „Runde 2“ an `docs/PLAN.md` anhängen, dazu die neuen Nutzeranforderungen (Isolation, PTB-NTP, keine Bose-Zugriffe, Spotify/Alexa aus, WLAN-Verwaltung mit LAN-Vorrang, Persistenz, SSH-Passwort = Web-Passwort). `.gitignore` um `build/` ergänzen. Commit und Push.

## Phase 2 – Vollständiges Backup (hartes Gate)

**B1 – Skript `scripts/backup.sh`** (läuft auf dem Mac, Ziel `backup/<YYYYMMDD-HHMM>/`):
1. Auf dem Gerät: `D=/media/sda1/backup-<ts>; mkdir -p $D`.
2. `for n in 0 1 2 3 4 5 6 7 8 9 10 11 12; do nanddump -q --bb=padbad -f $D/mtd$n.bin /dev/mtd$n; done`
3. Zusätzlich (nur lesend):
   - `fw_printenv > $D/uboot-env.txt`
   - `cat /proc/mtd /proc/cmdline /proc/mounts > $D/system.txt`
   - `tar -czf $D/mnt-nv.tar.gz -C /mnt/nv .`
   - `tar -czf $D/etc.tar.gz -C / etc`
   - `tar -czf $D/opt-bose-etc.tar.gz -C /opt/Bose etc`
   - `iptables-save > $D/iptables.txt`
   - API-XMLs (`/info`, `/presets`, `/sources`, `/networkInfo`) per `curl -s http://127.0.0.1:8090/<x> > $D/api-<x>.xml`
4. `cd $D && sha256sum * > SHA256SUMS && sync`
5. Übertragung: `scp -O -r -F scripts/ssh_config soundtouch:$D backup/<ts>/`
6. Mac: `cd backup/<ts> && shasum -a 256 -c SHA256SUMS` → alle `OK`, sonst Abbruch und Wiederholung.
7. `backup/<ts>/MANIFEST.md` (gitignored) mit Datei, Größe, SHA-256, mtd-Name und Zweck. `docs/BACKUP.md` (committet) beschreibt Inhalt und Verfahren ohne Geheimnisse.
8. Plausibilitätsprüfung: Die mtdN-Größen entsprechen `/proc/mtd`. `mnt-nv.tar.gz` enthält `BoseApp-Persistence/1/Presets.xml`, dessen MD5 `19e45b82…` gleich der aus Runde 1 ist.
- Abbruch: `nanddump`-Fehler auf mtd0–12 oder Prüfsummenfehler zweimal hintereinander → Umschalt-Signal.

**B2 – Restore-Weg (Skripte und Anleitung, `docs/RESTORE.md`):**
- **Stufe 1, Deinstallation** (`scripts/uninstall.sh`):
  1. Daemons stoppen.
  2. Bind-Mounts lösen.
  3. `/mnt/nv/rc.local`, `/mnt/nv/OverrideSdkPrivateCfg.xml` und `/mnt/nv/strev` löschen.
  4. Original-Presets aus `backup/<ts>/api-presets.xml` per `/storePreset` zurückschreiben.
  5. `reboot`.
- **Stufe 2, Notschalter ohne Netzwerkzugang** (siehe K1): USB-Stick mit den Dateien `remote_services` und `strev_aus` stecken und das Gerät stromlos neu starten. Dann aktiviert `rc.local` nichts und löscht die Override-XML. Das Root-Passwort ist wieder leer (keine Bind-Mounts), und SSH/Telnet sind über den Stick erreichbar. Danach Stufe 1.
  - Umgesetzt mit persistentem Marker `/mnt/nv/strev_aus` und Wächter (siehe Fortschritt K1).
- **Stufe 3, `/mnt/nv` wiederherstellen** (`scripts/restore-nv.sh [--dry-run]`): vergleicht `sha256sum` jeder Datei unter `/mnt/nv` mit `mnt-nv.tar.gz` und spielt nur abweichende bzw. fehlende Originaldateien zurück. Die Presets laufen über die API. Danach `sync; reboot`.
- **Stufe 4, Factory Reset** (Taste 1 + Lautstärke− beim Einstecken): letzter Ausweg. Er setzt die Bose-Konfiguration zurück. Ob dabei `/mnt/nv/rc.local` und `/mnt/nv/strev` gelöscht werden, ist unbekannt. Danach lässt sich alles per `scripts/install.sh` neu einspielen (Stick mit `remote_services` nötig).
- **Raw-NAND-Images:** Sie sind nur für Forensik und Expertenrettung gedacht, ein Zurückflashen ist **nicht** vorgesehen (UBI-Erase-Counter, Brick-Risiko). Das ist vertretbar, weil die Lösung mtd0–9, 11 und 12 nie beschreibt.

**K1 – Notschalter-Test (gehört zum Gate):**
1. Original-`rc.local` v0 aufs Gerät: nur Notschalter-Logik und `logger -t strev "rc.local: normal"`.
2. Neu starten (`reboot`, Login danach wie gewohnt) → `logread | grep strev` zeigt `normal`.
3. `touch /media/sda1/strev_aus; reboot` → Log zeigt `Notschalter aktiv`.
4. `rm /media/sda1/strev_aus; reboot` → wieder `normal`.
5. Nach jedem Boot: `curl :8090/info` antwortet, und der Nutzer bestätigt kurz AUX oder Bluetooth (physisch).
- Abbruch: `rc.local` läuft nicht, oder der Stick ist bei S97 nicht gemountet, auch nach Wartezeit → Umschalt-Signal.

**Gate erfüllt**, wenn B1 verifiziert, B2-Skripte geschrieben (Stufe 1 und 3 mit `--dry-run` getestet) und K1 bestanden sind. Commit `Runde 2: Backup und Restore-Weg`. Danach wird **ohne weitere Rückfrage** am Gerät gearbeitet (außer bei physischen Schritten).

## Phase 3 – Machbarkeitstest (vor dem vollen Ausbau)

**M0 – Toolchain:**
1. `brew install go` und `go version` (≥ 1.24, wegen `crypto/pbkdf2` aus der stdlib).
2. Modul `src/go.mod` (`module soundtouch-revive`), nur stdlib.
3. Build per `scripts/build.sh`: `cd src && CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "-s -w -X main.version=$(git describe --always --dirty)" -o ../build/strev ./cmd/strev`.
4. `file build/strev` muss „ELF 32-bit LSB executable, ARM, EABI5, statically linked“ zeigen. Größe < 12 MB.
5. `build/` kommt in `.gitignore`.

**M1 – Minimaler `strev core`:**
- Endpunkte: `GET /bmx/registry/v1/services` (Registry mit nur `LOCAL_INTERNET_RADIO`, `baseUrl=http://127.0.0.1:8181/core02/svc-bmx-adapter-orion/prod/orion`), `GET …/servicesAvailability` (`{"services":[]}`), `GET|POST …/orion/token` (Token-JSON wie bei gesellix), `GET …/orion/station?data=` (decodiert `data` und liefert die Playback-JSON mit dem rohen `streamUrl`, nur im Machbarkeitstest), `GET …/orion` (Service-Deskriptor).
- Alle anderen Pfade antworten mit 404.
- **Jede Anfrage wird protokolliert** (Methode, Pfad, Query gekürzt auf 200 Zeichen, User-Agent) über syslog `logger`-kompatibel bzw. stderr → `logread`.

**M2 – Deployment Test:**
1. `scp -O` der Binary nach `/mnt/nv/strev/bin/strev`.
2. `rc.local` v1 ergänzen: `( /mnt/nv/strev/bin/strev core 2>&1 | logger -t strev-core ) &`
3. `/mnt/nv/OverrideSdkPrivateCfg.xml` = Original mit `<bmxRegistryUrl>http://127.0.0.1:8181/bmx/registry/v1/services</bmxRegistryUrl>`. Die anderen Felder bleiben im ersten Durchlauf **unverändert**. Vor dem Upload auf dem Mac mit `xmllint --noout` prüfen und SHA-256 nach dem Upload vergleichen.
4. `reboot`.

**M3 – Prüfungen** (Ergebnisse nach `research/MACHBARKEIT.md`):
1. `logread | grep strev-core` zeigt den Abruf der Registry durch BoseApp.
2. `curl :8090/sources` listet `LOCAL_INTERNET_RADIO` (Status notieren).
3. `POST :8090/storePreset` Slot 6 mit `location="/station?data=<b64 {"name":"1LIVE Test","imageUrl":"","streamUrl":"http://wdr-1live-live.icecast.wdr.de/wdr/1live/live/mp3/128/stream.mp3"}>"`. Die Antwort enthält Preset 6.
4. `POST :8090/key` `PRESET_6` press/release → im Log erscheinen `token` und `station`. `GET :8090/now_playing` zeigt `playStatus=PLAY_STATE` und `itemName` „1LIVE Test“.
5. **Physisch (Nutzer):** Ton läuft? Was steht im Display? Taste 6 am Gerät und Taste 6 auf der Fernbedienung testen. Langes Drücken von Taste 5, während 1LIVE läuft: Was passiert? (`GET /presets` vorher und nachher vergleichen.)
6. Variante **absolute** `location` (`http://127.0.0.1:8181/core02/…/orion/station?data=…`) testen, falls relativ scheitert.
7. Variante **HTTPS direkt** (`streamUrl` = 1LIVE https) testen und das Ergebnis dokumentieren. Das ist nur zur Dokumentation, der Proxy macht die Frage später gegenstandslos.
8. Variante **Proxy-Zieladresse:** `streamUrl=http://127.0.0.1:8181/teststream`. Der Endpunkt im Machbarkeitstest leitet roh an die 1LIVE-HTTP-URL weiter (io.Copy, Header `Content-Type`, `icy-*`). Ton läuft?
9. `GET :8090/performWirelessSiteSurvey` bei gestecktem LAN → kommt eine SSID-Liste? Antwort-XML nach `research/MACHBARKEIT.md`.
10. Ressourcen: `ps`, `cat /proc/<pid>/status | grep VmRSS` für `strev core`.
- **Abbruch → Umschalt-Signal**, wenn: die Registry nicht abgerufen wird, `/storePreset` mit `LOCAL_INTERNET_RADIO` abgelehnt wird, das Preset weder relativ noch absolut abspielt oder der Ton über die Proxy-URL ausbleibt. Das Gerät bleibt in einem stabilen Zustand (zur Not den Notschalter setzen).

## Phase 4 – Umsetzung

### 4.1 Code-Struktur (`src/`, Go, nur stdlib, deutsche Texte in der UI)
```
src/cmd/strev/main.go            Unterbefehle core|web|passwd|fingerprint|version
src/internal/config/             Laden/Speichern (atomar: tmp+fsync+rename), Defaults (Tabelle oben), Version
src/internal/validate/           URL, Sendername, SSID, WLAN-Passwort (+ _test.go)
src/internal/auth/               Passwort-Generator, PBKDF2, Sessions, CSRF, Rate-Limit (+ _test.go)
src/internal/bose/               Client für 127.0.0.1:8090 (storePreset, presets, key, siteSurvey, addWirelessProfile, networkInfo, getActiveWirelessProfile); XML nur über encoding/xml
src/internal/bmx/                Registry-JSON, Orion token/station/Deskriptor, Cloud-Stubs
src/internal/proxy/              Stream-Proxy, Stream-Test
src/internal/fw/                 STREV_OUT-Verwaltung (exec /usr/sbin/iptables mit Argumentliste, nie Shell)
src/internal/web/                Handler, html/template (embed), static/style.css (embed)
src/internal/cacerts/cacert.pem  Mozilla-Bundle von https://curl.se/ca/cacert.pem, geprüft gegen .sha256, per go:embed
src/device/                      rc.local, strev-boot.sh, strev-fw.sh, hosts, ntpservers.txt, update_iptables.patch, OverrideSdkPrivateCfg.xml
```

### 4.2 `strev core` (root, nur `127.0.0.1:8181`, `tcp4`)
- **BMX/Orion** wie M1, aber `station`: `streamUrl` aus `data` muss **exakt** einer URL in `config.json` entsprechen. Dann wird `streamUrl` zu `http://127.0.0.1:8181/stream/<slot>`, `name` kommt aus der Konfiguration. Sonst 404.
- **Cloud-Stubs:** `/marge/*`, `/stats/*` → 404, `/updates/*` → 404. Jede Anfrage wird protokolliert, damit sichtbar ist, was BoseApp noch versucht.
- **Stream-Proxy `/stream/<n>`:**
  - Upstream-URL aus der Konfiguration, maximal 5 Redirects. Jeder Hop wird validiert (Schema http/https, Host gesetzt).
  - Hostname selbst auflösen (`net.DefaultResolver`, nur IPv4). Für die erste IP `fw.Allow(ip, port)` aufrufen, also `iptables -I STREV_OUT -d <ip>/32 -p tcp --dport <port> -j ACCEPT`.
  - `DialContext` geht fest auf diese IP. TLS mit `ServerName=host`, `RootCAs`=eingebettetes Bundle, `MinVersion` TLS 1.2.
  - Request-Header: `User-Agent: soundtouch-revive/<version>`; `Icy-MetaData` wird vom Client übernommen.
  - Antwort: Status 200 und Header `Content-Type`, `icy-*`. Der Body wird per `io.Copy` gestreamt, bei Client-Abbruch wird geschlossen.
  - Playlists: Content-Type `audio/x-mpegurl` oder `audio/x-scpls` bzw. Endung `.m3u`/`.pls` → Body ≤ 64 KB lesen und die erste `http(s)`-Zeile verwenden (eine Ebene). HLS (`#EXT-X-`) → 502 mit Log „HLS nicht unterstützt“.
  - Maximal 2 gleichzeitige Upstreams. `fw.Revoke` 30 s nach dem Ende.
- **Stream-Test `/internal/test?slot=n` bzw. mit URL im Body:** derselbe Pfad wie der Proxy, aber nur die ersten 32 KB. Ergebnis-JSON: Redirect-Kette, Endstatus, Content-Type, `icy-br`, `icy-name`, TLS-Version, Cipher, Dauer, Fehlertext (deutsch). Prüfung „spielbar“ = Status 200 und Content-Type `audio/mpeg|audio/aac|audio/aacp|audio/ogg|application/ogg|audio/x-aac`.
- **Preset-Sync:** Beim Start bis zu 180 s auf `:8090/info` warten. Dann `GET /presets` und für jeden Slot Soll (aus der Konfiguration) gegen Ist (source, location, itemName) vergleichen. Abweichende Slots per `/storePreset` schreiben und die Antwort prüfen.
  - `location`: relativ `/station?data=<url.QueryEscape(base64.StdEncoding(json{name,imageUrl:"",streamUrl}))>`, oder absolut, je nach M3.
- **Interne API** (Header `X-Strev-Token` = Inhalt von `/var/volatile/strev/core.token`, Vergleich mit `subtle.ConstantTimeCompare`):
  - `GET /internal/presets`, `PUT /internal/presets` (JSON; core validiert erneut, speichert, synchronisiert und liefert das Ergebnis pro Slot)
  - `POST /internal/test`
  - `GET /internal/wifi/scan`, `POST /internal/wifi/connect` (`{ssid, password, securityType}`)
  - `GET /internal/wifi/status` (`/networkInfo` + `/getActiveWirelessProfile` aufbereitet)
- **Ressourcen:** `GOMAXPROCS=1`, `GOMEMLIMIT=24MiB`, `GOGC=50` (gesetzt in `strev-boot.sh`). Logging nur ohne Passwörter, Tokens und Session-IDs.

### 4.3 `strev web` (startet als root, bindet `0.0.0.0:443` als `tcp4`, wechselt sofort danach per `syscall.Setgroups([]int{})`, `Setgid(<gid nobody>)`, `Setuid(65534)`, Abbruch bei Fehler)
- **TLS:** Beim ersten Start ECDSA-P-256-Schlüssel und selbstsigniertes Zertifikat erzeugen (`crypto/x509`, CN `SoundTouch`, SAN: `spotty`, `localhost`, aktuelle eth0/wlan0-IPv4, 10 Jahre) → `/mnt/nv/strev/web/tls/` (0600). `MinVersion` TLS 1.2. **Kein HTTP-Listener**, Port 80 gehört Bose (PtsServer) und bleibt unberührt. `strev fingerprint` gibt SHA-256 des Zertifikats aus.
- **Seiten** (serverseitig, **kein JavaScript**, eigenes CSS, Deutsch):
  - `/login` (nur Passwortfeld)
  - `/presets`: 6 Zeilen Name + URL, „Speichern“, pro Zeile „Testen“, Ergebnisanzeige pro Slot
  - `/wlan`: Status (aktive Verbindung, IP, SSID), SSID-Liste mit Signal und „Aktualisieren“, Formular SSID (Auswahl oder freie Eingabe) + Passwort + „Verbinden & testen“, Hinweis „Steckt ein LAN-Kabel, wird immer LAN verwendet.“
  - `POST /logout`
- **Passwort:**
  - Format `XXXXX-XXXX-XXXXX` aus dem Alphabet `ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789`, `crypto/rand` mit Rejection-Sampling (ca. 81 Bit).
  - Speicherung: PBKDF2-HMAC-SHA256, 16 Byte Salt. Iterationen beim Setzen auf ca. 1 s Rechenzeit am Gerät kalibriert, Grenzen [100 000, 1 000 000].
  - `auth.json` = `{"alg":"pbkdf2-sha256","iter":N,"salt":"b64","hash":"b64"}`.
  - Vergleich mit `subtle.ConstantTimeCompare`. Es gibt kein Default-Passwort: Ohne `auth.json` ist der Login gesperrt, mit dem Hinweis „Passwort mit scripts/passwort-neu.sh setzen“.
- **`strev passwd`** (root, per SSH):
  1. Passwort erzeugen und **einmalig auf stdout** ausgeben.
  2. `auth.json` atomar schreiben.
  3. Root-Hash: `cryptpw -m sha512 -S <16 Zeichen [a-zA-Z0-9./] aus crypto/rand>` mit Passwort über **stdin** (exec ohne Shell). Vorher testen, ob `rounds=` im Salt unterstützt wird (`echo -n x | cryptpw -m sha512 -S 'rounds=200000$abcdefgh'` beginnt mit `$6$rounds=`), wenn ja `rounds=200000` verwenden.
  4. `/mnt/nv/strev/etc/shadow` = `etc/orig/shadow` mit ersetztem root-Feld. Tmp schreiben, umbenennen, danach `umount /etc/shadow; mount -o bind /mnt/nv/strev/etc/shadow /etc/shadow`, weil der Bind-Mount am alten Inode hängt.
- **Sessions:** 32 Byte Zufall (base64url), Cookie `__Host-strev_sid` mit `HttpOnly; Secure; SameSite=Strict; Path=/`. Idle-Timeout 15 min, absolut 8 h, höchstens 5 Sessions (älteste fliegt). Logout löscht die Session serverseitig und setzt das Cookie mit `Max-Age=0`.
- **CSRF:** Token pro Session (32 Byte) als Hidden Field in jedem POST-Formular, Vergleich in konstanter Zeit. Login-CSRF über das Pre-Session-Cookie `__Host-strev_pre` + Hidden Field. Zusätzlich: Ist `Origin` gesetzt, muss er `https://<Host-Header>` entsprechen.
- **Brute-Force-Schutz:**
  - pro Client-IP 5 Fehlversuche → 15 min Sperre, danach verdoppelt bis 24 h
  - global 20 Fehlversuche in 15 min → 15 min Gesamtsperre
  - PBKDF2 serialisiert (Mutex), Fehlantwort frühestens nach 1 s
  - Meldungen auf Deutsch, z. B. „Zu viele Fehlversuche. Bitte in 15 Minuten erneut versuchen.“
- **Validierung** (Ablehnung mit konkreter deutscher Meldung, nie stilles Korrigieren):
  - **URL:** Länge 1–512; jedes Byte im Bereich 0x21–0x7E (also kein Leerzeichen, keine Steuerzeichen, kein CR/LF, kein Nicht-ASCII); `url.Parse` ohne Fehler; Schema exakt `http` oder `https` in Kleinbuchstaben (`HTTP://…` wird mit der Meldung „Bitte das Schema kleinschreiben (http/https).“ abgelehnt); Host nicht leer; kein Userinfo; Port, falls vorhanden, 1–65535; kein Fragment. Damit sind `javascript:`, `file:`, `data:` usw. automatisch abgelehnt.
  - **Name:** 1–32 Zeichen, Regex `^[A-Za-z0-9ÄÖÜäöüß .,:;!?&'()+/-]+$`, keine führenden oder abschließenden Leerzeichen, keine doppelten Leerzeichen.
  - **SSID:** 1–32 Byte, druckbares UTF-8 ohne Steuerzeichen.
  - **WLAN-Passwort:** 8–63 druckbare ASCII-Zeichen oder genau 64 Hex-Zeichen, bei `none` leer.
  - Alle 6 Slots sind Pflicht.
- **Escaping:** HTML nur über `html/template`. XML nur über `encoding/xml`. JSON nur über `encoding/json`. Werte nie in Shell-Befehle: `exec.Command` mit Argumentliste, Passwörter über stdin.
- **Header** bei jeder Antwort: `Content-Security-Policy: default-src 'none'; style-src 'self'; img-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `Cache-Control: no-store`. Kein HSTS (wegen des selbstsignierten Zertifikats).
- **WLAN „Verbinden & testen“:** `addWirelessProfile` (timeout 30), danach bis zu 40 s `networkInfo`/`getActiveWirelessProfile` abfragen. Je nach M3-Befund bei gestecktem LAN: Ist der Verbindungstest dabei nicht möglich, steht in der UI „Profil gespeichert. Zum Testen LAN-Kabel ziehen; das Gerät ist dann unter `https://<WLAN-IP>` bzw. `https://spotty.local` erreichbar.“ (mDNS-Name aus avahi in der Analyse prüfen und eintragen).

### 4.4 Gerätedateien (`src/device/`)
- **`rc.local`:**
  1. Wartet höchstens 10 s auf `/media/sda1`, falls `/dev/sda1` existiert.
  2. Gibt es `/media/sda1/strev_aus`: `rm -f /mnt/nv/OverrideSdkPrivateCfg.xml`, loggen, `exit 0`.
  3. Sonst `/mnt/nv/strev/bin/strev-boot.sh` aufrufen. Das Skript macht synchron nur schnelle Schritte und schickt den Rest in den Hintergrund.
  4. `exit 0`.
- **`strev-boot.sh`:**
  1. Override-XML aus `etc/` kopieren, falls sie per `cmp` abweicht.
  2. Bind-Mounts `hosts`, `shadow`, `ntpservers.txt`, `update_iptables`, jeweils nur, wenn noch nicht in `/proc/mounts`.
  3. `strev-fw.sh apply`: schreibt die OUTPUT- und STREV_OUT-Regeln sofort mit `iptables-restore --noflush`, weil der Firewall-Prozess erst nach S99 läuft.
  4. `mkdir -p /var/volatile/strev`.
  5. Respawn-Schleifen im Hintergrund für `strev core` und `strev web` (Pause 5 s zwischen Neustarts, Ausgabe → `logger`).
  6. `pidof sshd || /usr/sbin/sshd -o PermitEmptyPasswords=no -o ListenAddress=0.0.0.0`
  7. Wächter alle 30 s: `iptables -S OUTPUT | grep -q 'STREV_OUT'` sonst neu anwenden; Mounts prüfen; Override-XML per `cmp` prüfen. Jede Korrektur wird geloggt.
- **`strev-fw.sh`:**
  - Ausgabe der Regeln:
    - `:STREV_OUT - [0:0]`
    - `-A OUTPUT -o lo -j ACCEPT`
    - `-A OUTPUT -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT`
    - `-A OUTPUT -d 10.0.0.0/8|172.16.0.0/12|192.168.0.0/16|169.254.0.0/16|224.0.0.0/4|255.255.255.255/32|203.0.113.0/24 -j ACCEPT` (je eine Regel)
    - `-A OUTPUT -p udp --dport 123 -d <PTB-IP> -j ACCEPT` (für ptbtime1/2/3.ptb.de; IPs bei der Umsetzung per `dig +short` ermitteln und fest eintragen)
    - `-A OUTPUT -j STREV_OUT`
    - `-A OUTPUT -j DROP`
  - Modi `print` (für die Firewall-Integration) und `apply`.
- **`update_iptables.patch`:** erzeugt aus dem Original (aus dem Backup) die Fassung, die in `iptables_filter_setup` nach `$(block_remote_traffic "$@")` die Zeile `$( [ -x /mnt/nv/strev/bin/strev-fw.sh ] && /mnt/nv/strev/bin/strev-fw.sh print )` einfügt. Prüfung auf dem Mac mit `bash -n`. Auf dem Gerät testen: den Firewall-Lauf auslösen (`ifconfig eth0 down; sleep 5; ifconfig eth0 up` **nur bei angeschlossenem Kabel**, alternativ das Skript direkt mit `eth0 wlan0` aufrufen) → `iptables -S` enthält die Regeln.
- **`hosts`:**
  - `127.0.0.1 localhost.localdomain localhost spotty`
  - Für jeden Namen aus `strings /opt/Bose/* /usr/local/bin/* /usr/bin/* /etc/* 2>/dev/null | grep -oiE '([a-z0-9-]+\.)+(bose\.(com|io|cn|de)|bosecm\.com|bose\.ninja|amazon\.com|amazonaws\.com|alexa\.com|amazonalexa\.com|spotify\.com|scdn\.co|pandora\.com|deezer\.com|iheart\.com|siriusxm\.com|tunein\.com|radiotime\.com|bose\.pool\.ntp\.org)' | sort -u`: `127.0.0.1 <name>`. Die Liste wird manuell geprüft und committet.
  - Zusätzlich `0.bose.pool.ntp.org`, `1.bose.pool.ntp.org`, `0.pool.ntp.org`, `time.nist.gov` → PTB-IPs.
- **`ntpservers.txt`:** `ptbtime1.ptb.de`, `ptbtime2.ptb.de`, `ptbtime3.ptb.de`. Bei der Umsetzung prüfen, ob ClockSync die Datei nutzt (`strings /opt/Bose/ClockSync | grep -i ntp`).
- **`OverrideSdkPrivateCfg.xml`:** Kopie des Originals, `margeServerUrl=http://127.0.0.1:8181/marge`, `statsServerUrl=http://127.0.0.1:8181/stats`, `swUpdateUrl=http://127.0.0.1:8181/updates/soundtouch`, `bmxRegistryUrl=http://127.0.0.1:8181/bmx/registry/v1/services`. Die übrigen Felder bleiben unverändert. Vor dem Upload `xmllint --noout`.

### 4.5 Mac-Skripte (`scripts/`)
- `build.sh` – Build und Unit-Tests: `cd src && go vet ./... && go test ./...`, danach Cross-Build.
- `install.sh`:
  1. Prüft: Backup vorhanden, SSH geht.
  2. Legt `etc/orig/` vom Gerät an, sofern noch nicht vorhanden.
  3. Lädt Binary und Gerätedateien hoch (`scp -O`) und vergleicht SHA-256.
  4. Setzt Rechte, startet `strev passwd` und gibt das Passwort einmalig aus.
  5. Zeigt den Zertifikats-Fingerprint.
  6. `reboot` und Warten auf Port 443.
  - Idempotent, nutzbar als Neuinstallation nach einem Factory Reset.
- `uninstall.sh`, `restore-nv.sh` – siehe Phase 2.
- `passwort-neu.sh` – `ssh … /mnt/nv/strev/bin/strev passwd`.
- `status.sh` – Prozesse, RSS, Regeln, Mounts, Override, Presets.
- `capture.sh` – gibt den Befehl für den Nutzer aus: `! sudo tcpdump -i bridge100 -nn -s 128 -w backup/capture-<ts>.pcap 'not (src net 192.168.2.0/24 and dst net 192.168.2.0/24)'`. Auswertung mit `tcpdump -r … -nn | awk` nach Ziel-IP/Port und `tcpdump -r … -nn port 53` (abgefragte Namen).

### 4.6 Persistenz-Matrix (in `docs/ARCHITEKTUR.md`)
| Bose-Mechanismus | Wirkung ohne Gegenmaßnahme | Gegenmaßnahme |
|---|---|---|
| `Firewall`/`update_iptables` bei Netzwechsel | löscht Egress-Regeln | Bind-Mount der eigenen Fassung + Wächter |
| BoseApp liest SdkPrivateCfg | Cloud-URLs | Override in `/mnt/nv`, bei jedem Boot neu geschrieben + Wächter |
| ClockSync NTP | Bose-NTP-Pool | Bind-Mount `ntpservers.txt` + `hosts` + Firewall |
| Firmware-Update (Cloud/17008/App) | würde das Root-FS ersetzen | `swUpdateUrl` lokal, Cloud-Hosts in `hosts`, Egress-DROP, 17008 inbound bereits DROP |
| Langes Drücken der Preset-Taste | speichert den laufenden Inhalt | erlaubt; beim nächsten Neustart oder Speichern setzt core die Web-Belegung wieder |
| Factory Reset | Bose-Konfiguration weg | `scripts/install.sh` erneut ausführen (dokumentiert) |

## Phase 5 – Tests & Abnahme (Protokoll `docs/TESTPROTOKOLL.md`)
1. **Unit-Tests** (`go test ./...`):
   - Validierung mit bösartigen Eingaben: `; rm -rf /`, `$(id)`, `` `id` ``, `|`, `&&`, `<script>`, `"><svg onload=…>`, `]]>`, `&xxe;`, `\r\nSet-Cookie:`, `%0d%0a`, NUL, Unicode-Steuerzeichen, Werte mit 513 und 10 000 Zeichen, `javascript:alert(1)`, `JaVaScRiPt:`, `file:///etc/passwd`, `data:text/html,…`, `ftp://`, `http://user:pw@host/`, `http:///nohost`. Erwartung: alle abgelehnt.
   - Gültige Defaults werden angenommen.
   - XML-Rundlauf mit `<>&"'` im Namen (über das Allowlist-Verbot hinaus als Encoder-Test).
   - PBKDF2 verifiziert richtig und falsch. Passwort-Generator trifft das Format und ist gleichverteilt (χ²-Grobtest).
   - Rate-Limit-Zustände, Session-Ablauf, CSRF fehlt oder falsch → 403.
2. **Gerät, Presets** (physisch, Nutzer bestätigt jede Zeile): Für Taste 1–6 am Gerät **und** auf der Fernbedienung den richtigen Sender und den richtigen Displaynamen protokollieren. Wechsel zwischen Presets per Fernbedienung. Langes Drücken dokumentieren.
3. **Sofort wirksam:** In der Weboberfläche Slot 6 umbenennen und die URL ändern → Taste 6 spielt ohne Neustart den neuen Sender mit neuem Namen.
4. **Bestehende Funktionen:** Bluetooth koppeln und abspielen, AUX, AirPlay (falls vom Nutzer genutzt), Lautstärke und Power per Fernbedienung. Der Nutzer bestätigt.
5. **Persistenz:** `reboot`, danach 10 s stromlos → alle Presets, Regeln (`iptables -S`), Mounts, Override, Web und SSH funktionieren. Firewall-Lauf provozieren (LAN ziehen und stecken, Nutzer) → Regeln bleiben.
6. **Isolation:** `capture.sh` über Boot + 15 min Leerlauf + je 30 s Abspielen jedes Presets. Erwartung: Ziel-IPs nur Sender-IPs (passend zu den Proxy-Logs) und PTB-IPs (UDP 123). DNS-Anfragen nur für Sender- und PTB-Namen, **keine** mit `bose`, `amazon`, `spotify` usw. Treffer → Name in `hosts` aufnehmen und wiederholen.
7. **Web:**
   - richtiges und falsches Passwort
   - Sperre nach 5 Fehlversuchen (`curl`-Schleife)
   - Logout → altes Cookie ungültig
   - Session-Ablauf (Idle-Timeout per Test-Flag `-idle 60s` verkürzen)
   - POST ohne oder mit falschem CSRF → 403
   - Cross-Origin-POST mit `Origin: https://evil` → 403
   - Header vorhanden (`curl -skI`)
   - `curl -sk https://<ip>/../../etc/passwd` → 404
   - TLS: `openssl s_client -connect <ip>:443 -tls1_1` scheitert, TLS 1.2/1.3 klappt
   - Prozess `web` hat in `/proc/<pid>/status` `Uid: 65534 …`
8. **Bösartige Eingaben über die UI** (per `curl` mit gültiger Session und CSRF): jede Payload aus 5.1 als Name und als URL → deutsche Fehlermeldung, Konfiguration unverändert, `/presets` am Gerät unverändert.
9. **SSH:** `ssh root@<ip>` ohne Passwort scheitert, mit dem Web-Passwort klappt es. `scripts/passwort-neu.sh` → das neue Passwort gilt für Web und SSH, das alte nicht mehr. Über `nmap` vom Mac: 22 und 443 offen. Zusätzlich vom Gerät aus prüfen: `netstat -tln` zeigt keine Bindung auf ein fremdes Interface.
10. **WLAN:**
    - SSID-Liste laden und aktualisieren.
    - Heimnetz-Profil mit Passwort hinzufügen.
    - Nutzer zieht das LAN-Kabel → Gerät ist per WLAN (IP aus dem Router bzw. `networkInfo`) unter `https://<ip>` erreichbar.
    - Kabel wieder stecken → LAN hat Vorrang (`networkInfo`).
    - Falsches Passwort → verständliche Meldung.
11. **Ressourcen:** RSS und CPU (`top -b -n 1`) von core und web im Leerlauf, beim Abspielen und unter 50 parallelen `curl`-Logins. Grenzen: core + web < 40 MB RSS zusammen, Ton ohne Aussetzer.
12. **Restore:**
    - `uninstall.sh --dry-run` und `restore-nv.sh --dry-run` zeigen plausible Aktionen.
    - Backup-Prüfsummen erneut mit `shasum -c` geprüft.
    - Notschalter (K1) mit fertiger Installation wiederholen: Mit `strev_aus` bleibt alles aus und das Root-Passwort ist leer. Datei entfernen → alles wieder aktiv.

## Phase 6 – Dokumentation
- **`README.md` (Deutsch):**
  - Was geändert wurde und warum (Architektur-Grafik, Isolation)
  - Installation und Neuinstallation (Stick mit `remote_services` → `scripts/install.sh`)
  - Bedienung der Weboberfläche (Login, Presets, Testen, WLAN)
  - Passwort neu setzen
  - Rollback/Restore Schritt für Schritt (Stufen 1–4)
  - Notschalter
  - Bekannte Einschränkungen: kein HLS; Spotify Connect und Alexa aus; Zertifikatswarnung im Browser (Fingerprint prüfen); langes Drücken; Factory Reset → neu installieren; Telnet bleibt aktiv, solange der Stick mit `remote_services` steckt → **Stick am Ende entfernen**
- Weitere Dokumente: `docs/ARCHITEKTUR.md`, `docs/BACKUP.md`, `docs/RESTORE.md`, `docs/STREAMS.md` (Testergebnisse je Sender: Status, Content-Type, Codec, Bitrate, TLS-Version, Erreichbarkeit vom Gerät, HTTPS-Entscheidung), `docs/TESTPROTOKOLL.md`, `research/MACHBARKEIT.md`.
- `docs/PLAN.md` wird fortlaufend ergänzt (dieser Plan als Abschnitt „Runde 2“ + Fortschritt). Commits nach jedem Teilschritt, Push nach `origin main`. `backup/` und `build/` werden nie committet.

## Abschluss
1. Nach bestandenen Tests in den Endzustand bringen: WLAN-Profil über die Weboberfläche einrichten bzw. bestätigen, LAN-Kabel ziehen (Nutzer), `scripts/ssh_config` auf die WLAN-IP bzw. `spotty.local` umstellen.
2. Kurztest aus dem Heimnetz: Web, SSH und Taste 1.
3. Den Nutzer bitten, den USB-Stick zu entfernen (Telnet aus). Er sollte ihn als Notfall-Stick aufbewahren, die Anleitung zum Notschalter steht im README.
4. Die macOS-Internetfreigabe kann der Nutzer danach ausschalten.

## Umschalt-Signal in Runde 2
Wie in der Projektvorgabe (PLAN.md aktualisieren, committen, `osascript`-Mitteilung, Banner, anhalten) bei:
- Abbruchbedingungen in B1, K1, M3
- einem unerwarteten Boot-Problem, das sich nicht mit dem Notschalter beheben lässt
- Isolationstest mit Bose-Verbindungen, die sich nicht abstellen lassen
- jeder anderen widerlegten Planannahme

## Physische Schritte des Nutzers (jeweils auf Bestätigung warten)
- K1: AUX/BT-Kurzcheck nach den Neustarts
- M3.5: Ton, Display, Tasten, Fernbedienung
- 5.2–5.5: Preset- und Funktionstests, Stromtrennung
- 5.6: `! sudo tcpdump …` starten und beenden
- 5.10: LAN ziehen und stecken
- Abschluss: Stick entfernen

## Fortschritt Runde 2

- [x] Schritt 0: Plan gesichert
- [x] B1: Backup `backup/20261026-1710/` (254,7 MB, 24 Dateien), `shasum -c` alles OK, 0 Bad Blocks, 0 ECC-Fehler, Größen = /proc/mtd, Presets.xml-MD5 = Runde 1. Kopie auch auf dem Stick.
- [x] B2: `scripts/uninstall.sh`, `scripts/restore-nv.sh` (beide `--dry-run` getestet; restore-nv: 0 Abweichungen = Gerät unverändert), `docs/BACKUP.md`, `docs/RESTORE.md`
- [x] K1 (technisch): `rc.local` läuft bei S97 (up≈14,3 s).
  - **Befund (Planannahme widerlegt, ohne Umschalten gelöst):** Der USB-Stick wird erst bei ≈16–18 s erkannt (USB-Umschaltung `microbswitch` aus S95), Datei auf dem Stick ist bei S97 also nicht sichtbar.
  - **Lösung:** persistenter Marker `/mnt/nv/strev_aus` + Dauer-Wächter in `rc.local` (alle 5 s `/media/sda1/strev_aus` → Marker + Reboot).
  - Getestet: Stick-Datei im Betrieb → Reboot → Boot im Notschalter-Modus → Marker entfernt → normal.
  - Status wird nach `/var/volatile/strev-rc.log` geschrieben, weil der Syslog-Ringpuffer nur ≈40 s hält.
- [ ] K1.5: AUX/BT-Kurzcheck durch den Nutzer
- [x] K1.5: Nutzer bestätigt BT, AUX, Fernbedienung (Lautstärke) → **Backup-Gate erfüllt**
- [x] M0–M3: Machbarkeitstest bestanden → `research/MACHBARKEIT.md`
  - Relative Orion-Location funktioniert, ebenso Proxy-Weg und Display-Name.
  - Tasten an Gerät und Fernbedienung funktionieren.
  - Langes Drücken kopiert den laufenden Sender.
  - WLAN: Bose-Survey verweigert bei LAN, eigener `iw`-Scan geht. `AddWirelessProfile` (großes A) testet die Verbindung auch bei LAN.
- Nutzerwunsch: keine TuneIn-Links, nur offizielle Sender-Adressen (Defaults erfüllen das bereits)
- **Nutzerentscheidungen während Phase 4:**
  - TLS-Zertifikat läuft nie ab (`notAfter = 99991231235959Z`, RFC 5280), Ziel „Set & Forget“.
  - **SSH nur mit gestecktem Wartungs-Stick** (`remote_services`), dann mit Passwort. strev startet keinen sshd. Der Wächter beendet `telnetd` immer und `sshd`, sobald der Stick fehlt.
  - Ohne Stick ist im Heimnetz nur HTTPS offen.
- Befund: BusyBox `cryptpw` kürzt das Salt bei `rounds=` auf 2 Zeichen → eigene SHA-512-crypt-Implementierung (geprüft gegen die Spezifikations-Vektoren und gegen `cryptpw` ohne rounds).
- Sendernamen-Allowlist ohne `;`

## Abschluss Runde 2 (26.10.2026)

**Umgesetzt und auf dem Gerät aktiv:**
- `strev core`/`web` mit 6 Presets (neue Standardbelegung des Nutzers)
- HTTPS-Oberfläche (Sender, Testen, WLAN)
- vollständige Egress-Isolation
- Persistenz gegen Bose-Mechanismen
- SSH nur mit Stick
- Notschalter

Dokumentation: README, `docs/ARCHITEKTUR.md`, `docs/STREAMS.md`, `docs/TESTPROTOKOLL.md`, `docs/RESTORE.md`, `docs/BACKUP.md`, **`docs/DREHBUCH-ST20.md`** (vollständige Anleitung für andere Nutzer und ihre LLMs).

**Befunde während der Umsetzung:**
- Bei gestecktem LAN speichert die Firmware keine WLAN-Profile (`ADD_PROFILE_ETHERNET_PLUGGED_IN`), und NetManager schaltet ein abgeschaltetes eth0 nach ≈2 s selbst wieder ein → core hält eth0 während des Tests im 300-ms-Takt aus (getestet ✅).
- Browser senden bei `Referrer-Policy: no-referrer` `Origin: null` → `same-origin`.
- Datenverzeichnis muss `750 root:nogroup` sein (web liest auth.json als nobody).
- Sperrzeit auf Nutzerwunsch 5 min (max. 1 h).
- Sendernamen-Allowlist ohne `;`.
- Gerätespezifische Kennungen (MAC, Account-ID) aus den Dateien entfernt. In einem älteren Commit der Git-Historie sind sie noch enthalten (Historie nicht umgeschrieben, das wäre ein Force-Push → Entscheidung des Nutzers).

**Offen (nur physisch, Nutzer war nicht verfügbar):** siehe `docs/TESTPROTOKOLL.md` → „Offene Punkte“.
1. Endgültiges Passwort selbst setzen.
2. Hörprobe der neuen Standardbelegung, BT/AUX nach der Vollinstallation, Stromtrennung.
3. Optional Mac-Mitschnitt.
4. Endzustand (WLAN/Router, Stick abziehen, Internetfreigabe aus).

## Nachtrag 26.10.2026 abends – Display und Sitzungspasswort
- **Display-Werkzeug** (`strev display`, `scripts/display.sh`): Text, Layouts, PNG, Snapshot, Countdown.
  - Framebuffer per mmap wie DirectFB.
  - 4-ms-Speicher-Wächter, flackerfrei.
- **Befund:** `write()`-basiertes Gegen-Schreiben (10–50 ms) bringt den OLED-Controller zum Hängen. Nur Stromlos-Schalten hilft.
- **Boot-Bildschirm final** (vom Nutzer abgenommen):
  - „SoundTouch-Revive“ (gedimmt), „Konfiguration“, Linie, `https://<IP>`
  - Sitzungspasswort mit Null-Schrägstrich
  - Countdown-Balken 60 s
- **Nutzerentscheidungen:**
  - Kein dauerhaftes Passwort mehr. Sitzungspasswort `NNNN-NNNN` pro Start, nur für die Weboberfläche. Login mit 8 Ziffernfeldern (`login.js`, CSP `script-src 'self'`).
  - SSH ohne Passwort, nur mit Wartungs-Stick.
- **Vorfall:** Die erste Version des Sitzungspassworts hat `/etc/shadow` umgehängt, das Neueinhängen schlug fehl, und SSH war gesperrt. Behoben über den Notschalter-Stick. Inzwischen wird shadow nicht mehr überlagert.
- **Nächste Schritte (Reihenfolge des Nutzers):**
  1. Idle-Bildschirm (eigene Uhr)
  2. Anzeige der Sender beim Abspielen
  3. Bose-Meldung „Wählen Sie ein Preset oder erkunden Sie Musik in der SoundTouch® App“ ersetzen

## Stand 26.10.2026 spätabends
- **Fertig und auf dem Gerät:**
  - Boot-Bildschirm mit Sitzungspasswort und 8-Ziffern-Login
  - SSH ohne Passwort, nur mit Stick
  - Display-Werkzeug (Text, Layout, PNG, Snapshot, Countdown, Effekt `matrix`)
- Das Sitzungspasswort bleibt über `core`-Neustarts erhalten (tmpfs) und ist erst nach einem Geräteneustart neu.
- Abgenommener Stand des Matrix-Regens: Git-Tag `matrix-regen-v1`.
- Alle offenen Punkte: [`TODO.md`](TODO.md).
