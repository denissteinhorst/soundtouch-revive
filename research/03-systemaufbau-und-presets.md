# Systemaufbau und Presets (Hintergrund für Runde 2)

Die Angaben stammen aus der Community-Recherche und werden in `GERAETEANALYSE.md` am echten Gerät überprüft.

## System
- Embedded-Linux mit BusyBox. Die Diagnosekonsole stammt laut flarn2006 (2014) von einer ARM-basierten SCM-Platine.
- Das Root-FS ist standardmäßig **read-only**. Der Bose-Befehl `rw` schaltet es beschreibbar.
- Auf dem Root-FS sind nur wenige MB frei (ST20: ca. 4 MB).
- `/mnt/nv`: persistente, beschreibbare Partition (ca. 31 MB) für Einstellungen.
- Init-Skripte unter `/etc/init.d/` (AfterTouch installiert dort `/etc/init.d/aftertouch`).
- Logging: BusyBox-syslog (`logread`).
- Ports: 8090 (Web-API, XML), 8080 (WebSocket bzw. lokaler HTTP-Server für `/opt/Bose/html`), 8091 (UPnP/DLNA), 17000 (TAP-Konsole), 17008 (Software-Update, `update.html`), 22/23 (nur mit `remote_services`).
- Manche Modelle haben einen WLAN/BT-Co-Prozessor, der nur eine feste Liste von Ports ins LAN weiterleitet. Dort sind eigene Ports aus dem LAN nicht erreichbar, AfterTouch weicht deshalb auf 17008 aus. **Für den Webdienst in Runde 2 wichtig:** muss für den ST30 geprüft werden.

## Cloud-Anbindung
- `/opt/Bose/etc/SoundTouchSdkPrivateCfg.xml` enthält `margeServerUrl`, `statsServerUrl`, `swUpdateUrl`, `bmxRegistryUrl`.
- Überschreiben ohne Eingriff ins Root-FS: Kopie als `/mnt/nv/OverrideSdkPrivateCfg.xml` anlegen und darin die URLs ändern (soundcork). **Ein fehlerhaftes XML kann eine Reboot-Schleife auslösen.**
- BMX (Bose Media eXchange) liefert für Internetradio-Presets die Stream-URL. Soundploy ersetzt die Registry lokal und legt pro Preset eine JSON-Datei `/opt/Bose/html/1.json … 6.json` ab, die der lokale HTTP-Server (Port 8080) ausliefert.

## Presets
- Gespeichert in `/mnt/nv/BoseApp-Persistence/1/Presets.xml`. Über die API lesbar mit `GET :8090/presets`.
- Quellen in `/mnt/nv/BoseApp-Persistence/1/Sources.xml` (kann Zugangsdaten/Tokens enthalten → nicht committen).
- Ein Preset ist ein `ContentItem` (source, type, location, itemName). Beim Tastendruck löst das Gerät die `location` über die BMX-Registry auf, die jetzt nicht mehr existiert.
- Soundploy empfiehlt **HTTP-Streams**, weil die CA-Liste des Geräts veraltet ist und HTTPS deshalb scheitern kann.

## Community-Projekte
| Projekt | Ansatz | Link |
|---|---|---|
| soundcork | Cloud-Emulation auf separatem Server, Override-XML | https://github.com/deborahgu/soundcork |
| AfterTouch (gesellix) | Cloud-Ersatz, auch on-device (Go-Binary ~15 MB, Ports 8000/17008) | https://github.com/gesellix/Bose-SoundTouch |
| Soundploy | komplett on-device: lokale BMX-Registry + Preset-JSONs | https://gist.github.com/gmuth/3cb7945df6654a965a8a4c60de2627b5 |
| soundtouch-tiny | minimaler Cloud-Ersatz für Internetradio | https://github.com/GameTec-live/soundtouch-tiny |
| SixBack | ESP32, spricht genug BMX für 6 Presets | https://github.com/cag63/SixBack |
| SoundTouch Bridge (HA) | WebSocket 8080 + UPnP 8091, ohne Firmware-Änderung | https://community.home-assistant.io/t/bose-soundtouch-bridge-revive-preset-buttons-after-the-2026-cloud-retirement/1009933 |
| OpenCloudTouch | Docker-Cloud-Ersatz | https://opencloudtouch.org/de/ |
| Bose Web API (offiziell) | API-Dokumentation | https://assets.bosecreative.com/m/496577402d128874/original/SoundTouch-Web-API.pdf |

Übersicht (deutsch): https://borncity.com/blog/2026/06/11/bose-soundtouch-geraete-nach-dem-6-mai-2026-offline-betreiben-loesungssammlung/
Bose-Ankündigung: https://www.bose.com/soundtouch-end-of-life
