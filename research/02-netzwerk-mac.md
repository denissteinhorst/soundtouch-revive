# Direktverbindung Mac ↔ SoundTouch per LAN

## Vorhandene Hardware am Mac
`networksetup -listallhardwareports` zeigt u. a.:
- `Thunderbolt Ethernet Slot 0` → `en8` (dafür wird das LAN-Kabel verwendet)
- `Wi-Fi` → `en0` (Internetquelle)

## Optionen

| Option | IP-Vergabe | Internet fürs Gerät | Bewertung |
|---|---|---|---|
| **macOS-Internetfreigabe** (WLAN → Thunderbolt Ethernet) | DHCP durch macOS (`bootpd`), Mac = `192.168.2.1` auf `bridge100`, Gerät = `192.168.2.x` | **ja** (NAT) | **gewählt**: kein manuelles IP-Setup, Gerät kann später Streams testen |
| Link-Local | beide 169.254.x.x automatisch | nein | Fallback, wenn die Internetfreigabe nicht geht |
| manuelle IP | statisch am Mac, das Gerät müsste trotzdem per DHCP eine IP bekommen | nein | ungeeignet, da sich die Geräte-IP ohne Shell nicht festlegen lässt |
| Gerät am Heimrouter | Router-DHCP | ja | einfachste Alternative, aber keine Direktverbindung |

## Einrichtung der Internetfreigabe
Systemeinstellungen → Allgemein → Teilen → Internetfreigabe (ⓘ):
- „Verbindung teilen von“: **WLAN**
- „An Geräte mit“: **Thunderbolt Ethernet Slot 0**
- Schalter **ein**.

Prüfen: `ifconfig bridge100` → `inet 192.168.2.1`.

## Gerät finden
- DHCP-Leases von macOS: `cat /private/var/db/dhcpd_leases`
- ARP: `arp -a -i bridge100`
- mDNS: `dns-sd -B _soundtouch._tcp local.`
- Web-API: `curl http://<IP>:8090/info`

Hinweis: Mit gestecktem Ethernet nutzt der SoundTouch die kabelgebundene Verbindung. Die WLAN-Konfiguration bleibt gespeichert.
