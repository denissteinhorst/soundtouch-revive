> **Hinweis:** Dies ist die Anleitung aus Runde 1 für das Referenzgerät. Die vollständige, allgemeine Schritt-für-Schritt-Anleitung (auch für andere Nutzer und LLM-Assistenten) steht in [`DREHBUCH-ST20.md`](DREHBUCH-ST20.md).

# Anleitung: Verbindung Mac ↔ SoundTouch 30 herstellen

Ziel: Root-Shell auf dem Lautsprecher, ohne etwas am Gerät zu verändern. Methode: USB-Stick mit leerer Datei `remote_services` und direkte LAN-Verbindung zum Mac. Hintergrund: [`research/01-zugangsmethoden.md`](../research/01-zugangsmethoden.md).

Benötigt: USB-Stick (≤ 256 GB, Daten gehen verloren), LAN-Kabel, Mac mit Ethernet (hier „Thunderbolt Ethernet Slot 0“). Nur für den Fallback: Micro-USB-OTG-Adapter (Micro-B-Stecker → USB-A-Buchse).

## P1 – Stick identifizieren
1. Stick in den Mac stecken.
2. `diskutil list external physical` ausführen.
- **Erwartung:** ein Eintrag `/dev/diskN (external, physical)` mit der Größe des Sticks.
- **Wenn nicht:** anderen USB-Port bzw. Adapter versuchen.

## P2 – Stick vorbereiten
```
sudo bash scripts/prepare-usb-stick.sh diskN
```
Nach Abfrage `JA` eingeben.
- **Erwartung:** letzte Zeile `OK: remote_services angelegt, Boot-Flag gesetzt, Stick ausgeworfen.` Im Listing steht nur `remote_services` mit 0 Byte.
- **Wenn nicht:** Ausgabe melden. Den Stick nicht manuell im Finder befüllen, weil der Finder Metadaten anlegt.

## P3 – Internetfreigabe am Mac
Systemeinstellungen → Allgemein → Teilen → **Internetfreigabe** → ⓘ:
- Verbindung teilen von: **WLAN**
- An Geräte mit: **Thunderbolt Ethernet Slot 0**
- Schalter ein → Bestätigen.
- **Erwartung:** `ifconfig bridge100` zeigt `inet 192.168.2.1`. (bridge100 entsteht ggf. erst, wenn das Kabel steckt.)
- **Wenn nicht:** Mac nicht per WLAN online? → melden, Fallback Link-Local.

## P4 – Lautsprecher anschließen und booten
1. Netzstecker des SoundTouch ziehen.
2. LAN-Kabel: Mac-Ethernet ↔ Ethernet-Buchse am SoundTouch.
3. Stick in die **USB-A-Buchse** (große, rechteckige) des SoundTouch.
4. Netzstecker wieder einstecken, **90 s warten**.
- **Erwartung:** Die Anzeige geht an und das Gerät landet im Standby bzw. bei der letzten Quelle. Die LEDs an der Ethernet-Buchse leuchten oder blinken.
- **Wenn nicht:** anderes Kabel, Steckverbindung prüfen.

## P5 – Fallback (nur wenn SSH/Telnet zu bleiben): OTG am Micro-USB
1. Netzstecker ziehen.
2. Stick aus der USB-A-Buchse nehmen und per OTG-Adapter in die **Micro-USB-Buchse** stecken.
3. Netzstecker einstecken, 90 s warten.

## P6 – Reproduzierbarkeit prüfen
Netzstecker 10 s ziehen, wieder einstecken, Stick bleibt stecken, 90 s warten.

## Danach (Claude bzw. manuell)
```
cat /private/var/db/dhcpd_leases        # IP des Geräts finden
nmap -Pn -p 22,23,8090,17000 <IP>
ssh -F scripts/ssh_config soundtouch    # root, kein Passwort
```
Die IP in `scripts/ssh_config` (HostName) eintragen. Fallback-Shell: `telnet <IP> 23` (Login `root`).

**Nicht tun:** Port 17000 benutzen, `rw` ausführen, Factory Reset (Taste 1 + Lautstärke− beim Einstecken).
