# Wartungs- und Notschalter-Stick

Ohne diesen Stick gibt es keinen Root-Zugang zum SoundTouch. Die Firmware startet `sshd` und `telnetd` nur, wenn beim Einstecken bzw. Booten ein USB-Stick mit der Datei `remote_services` erkannt wird (`/etc/udev/scripts/mount.sh`). soundtouch-revive beendet `telnetd` sofort und `sshd`, sobald der Stick fehlt. **SSH ist also nur mit gestecktem Stick möglich.** Das root-Passwort ist dann leer (Originalzustand der Firmware), erreichbar ist SSH nur aus dem lokalen Netz.

## Anforderungen an den Stick
| Eigenschaft | Wert | Warum |
|---|---|---|
| Größe | 1–256 GB (Partition höchstens 4 GB) | große FAT32-Partitionen und exFAT erkennt die Firmware nicht zuverlässig |
| Partitionstabelle | **MBR** (Master Boot Record), nicht GPT | sonst wird der Stick nicht erkannt |
| Partition 1 | **FAT32**, Name beliebig (Skript: `BOSE`) | |
| Boot-Flag | Partition 1 **aktiv** (Boot-Flag gesetzt) | ohne das Flag wurde der Stick in Berichten ignoriert. macOS-`diskutil` kann es nicht setzen, das Skript nutzt `fdisk -e` |
| Inhalt | nur die **leere Datei `remote_services`** (ohne Endung) | Wartungs-Stick |
| Inhalt Notschalter-Stick | zusätzlich die **leere Datei `strev_aus`** | Notschalter, siehe [`RESTORE.md`](RESTORE.md) |
| Keine Metadaten | keine `.Spotlight-V100`, `.fseventsd`, `._*`, `.Trashes` | macOS legt sie beim Einhängen an. Das Skript entfernt sie ungemountet mit `mtools`. Den Stick danach **nicht** im Finder öffnen |
| Buchse am Gerät | **USB-A** (SoundTouch 20/30). SoundTouch 10 bzw. bei Problemen: **Micro-USB** über OTG-Adapter (Micro-B-Stecker → USB-A-Buchse) | |

## Erstellen auf dem Mac (empfohlen)
Voraussetzungen: `brew install mtools`. Alle Daten auf dem Stick gehen verloren.
```
diskutil list external physical                         # Stick finden: /dev/diskN
sudo bash scripts/prepare-usb-stick.sh diskN            # Wartungs-Stick (remote_services)
sudo bash scripts/prepare-usb-stick.sh diskN --notschalter     # Notschalter-Stick (remote_services + strev_aus), ohne Neuformatierung
sudo bash scripts/prepare-usb-stick.sh diskN --nur-bereinigen  # zurück zum Wartungs-Stick bzw. Metadaten entfernen
```
Das Skript prüft vorab, ob es sich um eine externe, physische Disk ≤ 256 GB handelt, und verlangt die Eingabe `JA`. Erfolgsmeldung: `OK: remote_services angelegt, Boot-Flag gesetzt, Stick ausgeworfen.`

## Erstellen unter Linux
```
lsblk                                   # Stick finden, z. B. /dev/sdX (NICHT die Systemplatte!)
sudo parted -s /dev/sdX mklabel msdos mkpart primary fat32 1MiB 4GiB set 1 boot on
sudo mkfs.vfat -F 32 -n BOSE /dev/sdX1
sudo mount /dev/sdX1 /mnt && sudo touch /mnt/remote_services && sudo umount /mnt
# Notschalter zusätzlich: sudo touch /mnt/strev_aus (vor dem umount)
```

## Erstellen unter Windows
1. `diskpart` als Administrator starten.
2. Folgende Befehle eingeben:
   ```
   list disk
   select disk N
   clean
   create partition primary size=4000
   active
   format fs=fat32 quick label=BOSE
   assign
   exit
   ```
3. Im Explorer eine leere Datei `remote_services` **ohne Endung** anlegen (Dateiendungen einblenden).

## Benutzen
- **Wartung:** Stick in die USB-A-Buchse stecken. Nach Sekunden (im Betrieb) bzw. nach dem Booten ist SSH erreichbar: `ssh -F scripts/ssh_config soundtouch` (ohne Passwort, ggf. Enter drücken). Nach der Wartung den Stick abziehen, SSH ist dann binnen 30 s aus.
- **SoundTouch 10:** Der Stick wird nur **einmal kurz** per OTG-Adapter in die Buchse „Service“ gesteckt (60 s), danach wieder das USB-Kabel. `sshd` läuft weiter, nach der Installation startet `strev` es selbst (nur über USB erreichbar). Siehe [`DREHBUCH-ST10.md`](DREHBUCH-ST10.md), Abschnitt 4.
- **Notschalter:** Notschalter-Stick einstecken (auch im Betrieb). Das Gerät startet binnen 5 s neu und läuft im Originalzustand ohne soundtouch-revive. Zurücknehmen per SSH: `rm /mnt/nv/strev_aus /media/sda1/strev_aus; reboot`.
- Der Stick enthält **keine Geheimnisse**. Er ist trotzdem ein „Generalschlüssel“ für das Gerät: Wer ihn einstecken kann, hat Root-Zugang. Deshalb aufbewahren wie einen Haustürschlüssel.

## Fehlersuche
| Symptom | Ursache und Abhilfe |
|---|---|
| Port 22 bleibt zu | Boot-Flag fehlt (`fdisk /dev/diskN` muss `*1:` zeigen), macOS-Metadaten auf dem Stick (`--nur-bereinigen`), GPT statt MBR, Partition > 4 GB. Sonst die Micro-USB-Buchse mit OTG-Adapter probieren |
| SSH verlangt ein Passwort | Leeres Passwort mit Enter bestätigen. Hilft das nicht, Gerät 15 s stromlos machen |
| Telnet (Port 23) offen | wird vom Wächter binnen 30 s beendet. Dauerhaft offen nur im Notschalter-Modus |
