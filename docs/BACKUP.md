# Backup

## Originalzustand
Das Original-Backup liegt unter `backup/20261026-1710/`, lokal auf dem Mac und **nicht im Git-Repo**, weil es Seriennummern, Schlüssel und WLAN-Daten enthält. Es entstand vor jeder Änderung am Gerät.

| Datei | Inhalt |
|---|---|
| `mtd0.bin` … `mtd12.bin` | Rohabbild aller 13 NAND-Partitionen (`nanddump --bb=padbad`, ohne OOB), u. a. SPL, U-Boot, U-Boot-Env, Kernel Ping/Pong, Root-FS Ping/Pong, Persistent-Storage, Update-Staging, Manufacturing-Data |
| `mnt-nv.tar.gz` | Dateiebene von `/mnt/nv` (Einstellungen, Presets, Bluetooth-Kopplungen, WLAN-Profile, Schlüssel) |
| `etc.tar.gz`, `opt-bose-etc.tar.gz` | `/etc` und `/opt/Bose/etc` aus dem Root-FS |
| `uboot-env.txt` | `fw_printenv` |
| `system.txt` | `/proc/mtd`, `/proc/cmdline`, `/proc/mounts` |
| `iptables.txt` | `iptables-save` (Bose-Firewall im Original) |
| `api-info.xml`, `api-presets.xml`, `api-sources.xml`, `api-networkInfo.xml` | Web-API-Antworten (Port 8090) |
| `SHA256SUMS` | Prüfsummen (auf dem Gerät erzeugt) |
| `MANIFEST.md` | Dateien, Größen, SHA-256, Bedeutung |

Prüfung: `cd backup/20261026-1710 && shasum -a 256 -c SHA256SUMS` → alle `OK` (geprüft am 26.10.2026).
NAND-Zustand beim Backup: 0 Bad Blocks, 0 ECC-Fehler (nur korrigierte Bitflips, bei NAND normal), alle Abbildgrößen passend zu `/proc/mtd`.
Eine Kopie liegt außerdem auf dem USB-Stick unter `backup-20261026-1710/`.

## Neues Backup erstellen
```
scripts/backup.sh
```
Voraussetzung: SSH-Zugang (`scripts/ssh_config`) und ein gesteckter USB-Stick am Gerät mit mindestens 300 MB frei. Laufzeit ca. 4 Minuten. Das Skript liest nur, es verändert nichts am Gerät.

Wiederherstellung: siehe [`RESTORE.md`](RESTORE.md).
