# Geräteanalyse (nur lesend, 26.10.2026)

Rohdaten: `backup/round1/inventory-20261026-163528.txt` (nicht im Repo, enthält Seriennummern/Schlüssel). Erzeugt mit `scripts/inventory.sh`.

## Identität
| | |
|---|---|
| Modell | **Bose SoundTouch 20** (Typenschild vom Nutzer bestätigt, API `type=SoundTouch 20`). Ursprünglich als SoundTouch 30 angenommen |
| Variante / Modul | `spotty` (`/proc/variant`), `moduleType=sm2`, Hostname `spotty` |
| Firmware (SCM) | **27.0.1.46282.4378406**, Build 2021-04-29 (`/etc/FS_VERSION`). Nicht die finale 27.0.6 |
| Gerätename | `SoundTouch 20` |
| MAC (SCM/eth0) | `xx:xx:xx:xx:xx:xx` |
| Marge-Account | vorhanden (`margeAccountUUID` gesetzt), Cloud nicht mehr erreichbar |

## Hardware
- SoC TI **AM335x** (Cortex-A8, `CPU part 0xc08`), **ARMv7l**, Little Endian, VFPv3 + NEON, Hard-Float (`arm-linux-gnueabihf`), Single-Core, ~600 BogoMIPS.
- **RAM 120 MB**, davon ~58 MB „available“ im Leerlauf. Kein Swap.
- Kernel **Linux 3.14.43+** (2017, Linaro GCC 4.7.3).

## Flash (NAND, `/proc/mtd`)
| mtd | Größe | Name |
|---|---|---|
| 0–3 | je 128 KB | NAND.SPL (+ backup1–3) |
| 4 | 1,9 MB | NAND.U-Boot |
| 5 | 128 KB | NAND.U-Boot-Env |
| 6 / 7 | je 5 MB | NAND.Kernel-**Ping** / **Pong** |
| 8 / 9 | je 96 MB | NAND.File-System-**Ping** / **Pong** |
| 10 | 38 MB | NAND.Persistent-Storage (→ `/mnt/nv`) |
| 11 | 11,5 MB | NAND.Update-Staging (→ `/mnt/update`) |
| 12 | 256 KB | NAND.Manufacturing-Data |

→ **A/B-Schema** für Kernel und Root-FS. Das ist relevant für Recovery und Backup (Runde 2). Tools vorhanden: `nanddump`, `nandwrite`, `flash_erase`, `flashcp`, `ubiattach`, `dd`.

## Dateisysteme
| Mount | Typ | Modus | Größe / frei |
|---|---|---|---|
| `/` | ubifs `ubi0:rootfs` | **ro** | 81,4 MB / **4,4 MB frei** |
| `/mnt/nv` | ubifs `ubi1:persistent_volume` | rw | 31,6 MB / **29,7 MB frei** |
| `/mnt/update` | ubifs `ubi2:update_volume` | rw | 7,9 MB / 6,2 MB frei (`SoftwareUpdateInstaller`) |
| `/var/volatile` (`/tmp`), `/var/lib`, `/run`, `/media` | tmpfs | rw | flüchtig |
| `/media/sda1` | vfat (USB-Stick) | **rw** | 3,7 GB, nützlich als Backup-Ziel direkt am Gerät |

Es gibt kein Overlay. Das Kommando `rw` ist in einer nicht-interaktiven Shell nicht vorhanden. Wie sich das Root-FS remounten lässt, wird in Runde 2 geklärt. Nötig ist es voraussichtlich nicht.

## Init-System
- SysV-Init (BusyBox), Runlevel 5. Reihenfolge `rc5.d`: … `S10telnetd`, `S50sshd`, … `S95shelby_usb`, `S96shelby_btpm`, **`S97shelby_local`**, `S99SoundTouch`, `S99bardeen_nat.sh`.
- **`/etc/init.d/shelby_local start` führt `/mnt/nv/rc.local` aus, falls die Datei ausführbar ist.** Sie existiert derzeit nicht. Das ist ein offizieller, persistenter Autostart-Haken auf der beschreibbaren Partition, ohne Eingriff ins Root-FS. Achtung: Er läuft synchron *vor* `S99SoundTouch` und darf deshalb nicht blockieren (Dienste mit `&` bzw. `start-stop-daemon -b` starten).
- `inittab`: Respawn von `launch_getty.sh` und eine serielle Getty auf `ttyO3` (115200).

## remote_services (Zugangsmechanismus)
- `/usr/bin/remote_services_enabled` ist wahr, wenn `/etc/remote_services`, `/mnt/nv/remote_services` oder `/tmp/remote_services` existiert, **oder wenn das Gerät kein Produktionsgerät ist** (`! is-production`).
- `/etc/udev/scripts/mount.sh`: Beim Einhängen eines USB-Sticks mit `remote_services` wird `/tmp/remote_services` (tmpfs) angelegt, und `sshd` + `telnetd` werden **sofort** gestartet. Das funktioniert auch per Hotplug ohne Neustart.
- Derzeit aktiv: `/tmp/remote_services`. `/mnt/nv/remote_services` existiert nicht, der Zugang ist also nicht persistent.
- SSH-Server **OpenSSH 6.6**, Host-Key RSA. Root-Passwort in `/etc/shadow` ist **leer**. Telnet (BusyBox telnetd) läuft ebenfalls ohne Passwort.

## Netzwerk und Firewall
- `eth0` aktiv (192.168.2.2 per DHCP vom Mac), WLAN (`wlan0`) ist konfiguriert. `NetManager --autoswitching=true`.
- USB-Gadget-Netz (Micro-USB): Das Gerät hat zusätzlich **203.0.113.1** (udhcpd läuft dafür).
- **Firewall** (`Firewall -4i eth0 -i wlan0 /etc/init.d/Firewalls/update_iptables`): Die iptables-INPUT-Kette erlaubt auf eth0 nur das **eigene Subnetz** (`192.168.2.0/24`) sowie RELATED/ESTABLISHED, alles andere auf eth0/wlan0 wird verworfen. Port 17008 wird generell verworfen. Die Regeln werden dynamisch aus dem aktuellen Subnetz erzeugt.
  → Alle Dienste auf dem Gerät (auch ein eigener Webdienst und SSH) sind damit **nur aus dem lokalen Subnetz** erreichbar. Das unterstützt die Anforderung „nicht aus dem Internet“.
- DNS: `nameserver 192.168.2.1`.

### Offene Ports (LISTEN, alle Adressen)
| Port | Prozess | Zweck |
|---|---|---|
| 22 | sshd | SSH (nur mit remote_services) |
| 23 | telnetd | Telnet (nur mit remote_services) |
| 80 | PtsServer | `/opt/Bose/pts-handler` |
| 7000, 8200 | STSCertified | AirPlay/Streaming |
| 8080 | WebServer | lokaler Webserver/WebSocket |
| 8090 | BoseApp | SoundTouch Web-API (XML) |
| 8091 | STSCertified | UPnP/DLNA (nur 192.168.2.2/203.0.113.1/lo) |
| 17000 | CLIServer | TAP-Konsole (in Runde 1 nicht benutzt) |
| 17004, 30030–30032, diverse 4xxxx/5xxxx | BoseApp/APServer | intern/Bose-Protokolle |
| 17008 | SoftwareUpdate | Update (per Firewall gesperrt) |
| 17018 | LegacyProduct | |
UDP: 1900 (SSDP), 5353 (mDNS/avahi), 67 (udhcpd), 8091.

Ports ≥ 1024 wie 8443 sind frei. **443 ist frei.** Ein Co-Prozessor-Portfilter wie bei Modellen mit Combo-Chip ist beim ST20 (Serie I, `spotty`) nicht zu erwarten, muss aber in Runde 2 empirisch geprüft werden.

## Laufende Prozesse (Auswahl)
`BoseApp` (Kernlogik, Presets, API 8090), `APServer`, `STSCertified`, `UpnpSource`, `WebServer`, `PtsServer`, `NetManager`, `SoftwareUpdate`, `CLIServer` (17000), `Bluetooth`, `BTLESetup`, `SS1BTPM`, `IoT`, `TPDA` (Voice), `LegacyProduct`, `scmmond`, `shepherdd`, `avahi-daemon`, `wpa_supplicant`, `udhcpd`, `udhcpc`, `syslogd -C512`, `dbus-daemon`, `microbswitch`. Fast alles läuft als **root**.

## Benutzer
`root` mit leerem Passwort. Vorhanden u. a. `nobody` (65534), `www-data` (33), `daemon`. `/bin/sh` ist die Shell der meisten Konten. → Ein Webdienst könnte z. B. als `www-data`/`nobody` laufen.

## Verfügbare Tools / Laufzeiten
- **BusyBox 1.19.4** (2017) mit u. a.: `httpd` (ohne TLS), `nc`, `tcpsvd`, `wget`, `crond`/`crontab`, `start-stop-daemon`, `setuidgid`, `chpst`, `cryptpw`/`mkpasswd`, `sha256sum`/`sha512sum`, `base64`, `md5sum`, `tar`, `gzip`, `xz`, `dd`, `ubi*`-Tools, `logger`, `flock`, `timeout`, `vi`, `sed`, `awk`.
- **OpenSSL 1.0.2l CLI** (Library 1.0.2d, 2015): TLS 1.2 möglich, kein TLS 1.3. Kann ein selbstsigniertes Zertifikat erzeugen (`openssl req`, die Warnung zu `openssl.cnf` beachten → eigene Config übergeben). Kann PBKDF2 nur über die Library, die CLI hat kein `kdf`.
- **curl 7.50.3** mit OpenSSL 1.0.2d (http/https).
- **Kein** Python, **kein** Lua. **Perl ist kaputt** (`libperl.so.5` fehlt). Keine sqlite3, kein stunnel, kein lighttpd, kein dropbear.
- Bibliotheken: `libssl.so.1.0.0`, `libcrypto.so.1.0.0`, `libcurl.so.4.4.0`.
→ Ein eigener Webdienst braucht eine **statisch gelinkte ARMv7-hf-Binary** (z. B. Go `GOARCH=arm GOARM=7`, ~5–8 MB, passt auf `/mnt/nv`) oder ein Shell-CGI hinter BusyBox `httpd` plus einen TLS-Terminator. Entscheidung in Runde 2.

## CA-Store
`/etc/ssl/certs`: 158 Einträge (Mozilla-Bundle, Stand ~2015–2021). Enthält `DST_Root_CA_X3` (2021 abgelaufen) und `GlobalSign_Root_CA`, aber **kein `ISRG_Root_X1`** und **kein `USERTrust_RSA`**. → HTTPS-Streams hinter Let's-Encrypt- oder Sectigo-Ketten scheitern voraussichtlich an der Zertifikatsprüfung. Ein HTTP-Fallback ist wahrscheinlich nötig, muss aber in Runde 2 empirisch mit dem Player getestet werden.

## Preset- und Konfigurationsdaten
`/mnt/nv/BoseApp-Persistence/1/`:
- `Presets.xml` (2373 B, MD5 `19e45b82109bf5398dcae7311d890a2a`): 6 Presets, alle `source="TUNEIN" type="stationurl" location="/v1/playback/station/sXXXXX"` (Auflösung lief über die Cloud). Aktuell: 1 = 1 LIVE (s25260), 2 = 1LIVE diggi (s45087), 3 = Radio Duisburg (s78341), 4 = Radio Hamburg (s18018), 5 = „A State of Trance – Non Stop Trance …“ (s252026), 6 = Absolut relax (s158432).
- `Sources.xml` (enthält `secret`-Attribute → sensibel), `INTERNET_RADIO.xml`, `Recents.xml`, `CurrentContentItem.xml`, `LastNonBluetoothContentItem.xml`, `SystemConfigurationDB.xml`, `Marge.xml`, `NetworkProfiles.xml`, `BluetoothAudioDevices.xml`, `Keys/default.pem`.
- `/mnt/nv/IoTCerts/` (IoT-Zertifikat + privater Schlüssel), `/mnt/nv/btpm/` (Bluetooth-Pairings), `/mnt/nv/wpa_supplicant/`.
- Cloud-Konfiguration `/opt/Bose/etc/SoundTouchSdkPrivateCfg.xml`:
  - `margeServerUrl` = `https://streaming.bose.com`
  - `statsServerUrl` = `https://events.api.bosecm.com`
  - `swUpdateUrl` = `https://worldwide.bose.com/updates/soundtouch`
  - `bmxRegistryUrl` = `https://content.api.bose.io/bmx/registry/v1/services`
- **`/mnt/nv/OverrideSdkPrivateCfg.xml` existiert nicht** (Gerät unverändert).
- `/opt/Bose/html/`: `index.html`, `update.html`, `js/`, `images/`, Lizenzen.

## Folgerungen für Runde 2
1. **Backup:** `nanddump` aller 13 MTD-Partitionen (insgesamt ca. 360 MB) direkt auf den gesteckten Stick (`/media/sda1`, 3,7 GB frei), dann per `scp -O` auf den Mac. Zusätzlich ein `tar` von `/mnt/nv`. Prüfsummen mit `sha256sum` auf dem Gerät und `shasum -a 256` am Mac.
2. **Recovery:** Das A/B-Ping/Pong-Schema und die SPL-Backups prüfen (welcher Slot ist aktiv, U-Boot-Env lesen). Klären, ob ein Factory Reset `/mnt/nv/rc.local` löscht.
3. **Persistenz** über `/mnt/nv/rc.local` (Root-FS bleibt unangetastet), `/mnt/nv/remote_services` für dauerhaften SSH-Zugang.
4. **SSH-Absicherung (Nutzeranforderung):** Root-Passwort = Passwort des Webdienstes. Erreichbarkeit nur im Heimnetz ist durch die Bose-Firewall (nur eigenes Subnetz) bereits gegeben. Das Passwort steht in `/etc/shadow` auf dem **ro**-Root-FS → Weg über `/mnt/nv` + bind-mount oder ein eigener sshd-Aufruf mit Optionen klären.
5. **Webdienst:** statische ARMv7-hf-Binary auf `/mnt/nv` (~30 MB frei, 120 MB RAM → möglichst < 10 MB RSS), Port 443 ist frei. Als `nobody`/`www-data` laufen lassen. Für Port 443 Capabilities bzw. Portumleitung per iptables prüfen.
6. **Presets:** Ansatz wie Soundploy/soundcork (BMX-Registry lokal emulieren, Override-XML) oder direkte ContentItems prüfen. Die TAP-Konsole (17000) wäre eine Alternative.
7. **Streams:** wegen fehlender ISRG/USERTrust-Root-CAs wahrscheinlich HTTP-Varianten nötig. Empirisch testen.
