# Rückweg / Restore

soundtouch-revive verändert **nur** Dateien auf der beschreibbaren Partition `/mnt/nv`:
- `/mnt/nv/rc.local`
- `/mnt/nv/OverrideSdkPrivateCfg.xml`
- `/mnt/nv/strev/`
- die Presets, die BoseApp selbst verwaltet

Root-FS, Kernel, Bootloader und alle anderen NAND-Partitionen werden nie beschrieben. Systemdateien wie `/etc/shadow` oder `/etc/hosts` werden nur zur Laufzeit per Bind-Mount überlagert. Nach dem Abschalten (Stufe 1 oder 2) ist das Original sofort wieder aktiv.

## Stufe 1 – Deinstallation (Normalfall)
```
scripts/uninstall.sh --dry-run     # zeigt, was passieren würde
scripts/uninstall.sh               # führt aus
```
1. Dienste beenden.
2. Bind-Mounts lösen.
3. Bose-Firewall im Originalzustand neu laden.
4. `rc.local`, die Override-XML und `/mnt/nv/strev` löschen.
5. Die Original-Presets aus dem ältesten Backup per API zurückschreiben.
6. Neustart.

Voraussetzung: SSH-Zugang, mit dem Passwort oder per Notschalter (Stufe 2).

## Stufe 2 – Notschalter (ohne Netzwerk bzw. ohne Passwort)
1. Notschalter-Stick erstellen: `sudo bash scripts/prepare-usb-stick.sh diskN --notschalter` (FAT32, MBR, Boot-Flag, leere Dateien `remote_services` und `strev_aus`, keine macOS-Metadaten).
2. Den Stick in die USB-A-Buchse stecken und den Netzstecker 10 s ziehen, dann wieder einstecken.
   Alternativ den Stick einfach im laufenden Betrieb einstecken.
3. Spätestens 5 s nachdem der Stick erkannt wurde, setzt der Wächter in `rc.local` den Marker `/mnt/nv/strev_aus`, löscht die Override-XML und startet neu. Ab dann aktiviert `rc.local` beim Booten **nichts**: keine Dienste, keine Bind-Mounts, keine Firewall-Regeln. Das Gerät läuft wie im Original. Das Root-Passwort ist wieder leer, SSH/Telnet laufen über den Stick.
4. Danach entweder Stufe 1 ausführen oder das Problem beheben und reaktivieren: `rm /mnt/nv/strev_aus /media/sda1/strev_aus; reboot`.

Hinweis: Den Marker in `/mnt/nv` braucht es, weil der USB-Stick erst rund 4 s nach `rc.local` erkannt wird.

Getestet: siehe [`TESTPROTOKOLL.md`](TESTPROTOKOLL.md) (K1, vor und nach der Vollinstallation). Im Notschalter-Modus ist das root-Passwort leer, z. B. `STREV_PW_FILE=/dev/null SSH_ASKPASS=$PWD/scripts/askpass.sh SSH_ASKPASS_REQUIRE=force ssh -F scripts/ssh_config soundtouch`.

## Stufe 3 – `/mnt/nv` auf Dateiebene wiederherstellen
```
scripts/restore-nv.sh --dry-run                 # Vergleich Gerät ↔ Backup
scripts/restore-nv.sh                           # abweichende/fehlende Originaldateien zurückspielen
scripts/restore-nv.sh --remove-extra            # zusätzlich alles löschen, was nicht im Backup war
```
Grundlage ist `mnt-nv.tar.gz` des ältesten Backups, dessen Prüfsumme vorab geprüft wird. `Presets.xml` wird über die API zurückgeschrieben (Stufe 1), nicht als Datei. Danach folgt `sync; reboot -f`.

## Stufe 4 – Factory Reset (letzter Ausweg)
Taste **1** und **Lautstärke −** gedrückt halten, dabei den Netzstecker einstecken und halten, bis das Display reagiert.
Das setzt die Bose-Konfiguration zurück (WLAN, Presets, Kopplungen). Die Firmware bleibt erhalten. Ob `/mnt/nv/rc.local` und `/mnt/nv/strev` dabei gelöscht werden, ist nicht getestet. Neu einspielen lässt sich alles mit dem Stick (`remote_services`) und `scripts/install.sh`.

## Rohabbilder (mtd*.bin)
Die NAND-Rohabbilder dienen der Dokumentation und einer Expertenrettung. Ein Zurückflashen ist **nicht** vorgesehen: Wegen der UBI-Erase-Counter droht ein Brick, außerdem bräuchte es die serielle Konsole. Die Lösung beschreibt diese Partitionen ohnehin nie.
