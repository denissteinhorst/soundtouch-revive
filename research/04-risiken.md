# Risiken beim Herstellen der Verbindung

| Risiko | Bewertung | Gegenmaßnahme |
|---|---|---|
| USB-Stick-Methode beschädigt das Gerät | sehr gering, das Gerät liest den Stick nur | – |
| Versehentlicher Werksmodus/Konfigurationsänderung über Port 17000 (`demo enter`, `sys configuration`, `envswitch`) | hoch, falls benutzt | Port 17000 in Runde 1 nicht verwenden |
| Schreiben auf Root-FS (`rw`) / `/mnt/nv` | mittel bis hoch (Reboot-Schleife bei kaputtem XML) | in Runde 1 verboten, erst nach Backup (Runde 2) |
| Brick ohne Rückweg | hoch, weil keine Firmware-Updates mehr über die Cloud kommen. USB-Update-Recovery muss in Runde 2 geprüft werden | vor jeder Änderung ein vollständiges Backup |
| Factory Reset (Taste 1 + Lautstärke− beim Einstecken halten) | löscht die Konfiguration (WLAN, Presets), die Firmware bleibt | nicht auslösen |
| Stereopaar/Gruppen beim USB-Vorgang (ST10-Bericht: Brick-Gefahr) | für ein einzelnes ST30 nicht relevant | Gerät nicht gruppiert halten |
| Bluetooth/AUX/Fernbedienung beeinträchtigt | kein Zusammenhang mit dem Lesezugriff | – |
| SSH offen ohne Passwort im Netz | Sicherheitsrisiko, solange der Stick steckt | Direktverbindung (isoliertes Netz). In Runde 2 die Absicherung planen |

Quellen: https://github.com/deborahgu/soundcork/issues/172 · https://gesellix.github.io/Bose-SoundTouch/docs/guides/MIGRATION-SAFETY/ · https://github.com/deborahgu/soundcork
