# Zugangsmethoden zum Bose SoundTouch 30

Stand der Recherche: 26.10.2026. Bose hat die SoundTouch-Cloud am 06.05.2026 abgeschaltet. Die finale Firmware ist 27.0.6.

## Bewertung

| Methode | Zuverlässigkeit | Risiko | FW-Abhängigkeit |
|---|---|---|---|
| **A: USB-Stick mit leerer Datei `remote_services`** am USB-A-Port | hoch, vielfach berichtet (ST10/ST20 mit 27.x). Ein ST30-Bericht (FW 27.0.6) scheiterte am USB-A-Port | sehr gering, das Gerät liest den Stick nur | funktioniert auch mit 27.0.6 |
| **A': wie A, aber Stick per Micro-USB-OTG-Adapter** am Micro-USB-Port | laut Berichten erfolgreich, auch wo USB-A scheiterte | sehr gering | – |
| B: TAP-Konsole Port 17000, Befehl `remote_services on` | auf 27.x **nicht mehr funktionsfähig** | **hoch**: `demo enter` versetzt das Gerät in den Werksmodus, `sys configuration …`/`envswitch …` schreiben dauerhaft | stark |
| C: lokale Web-API Port 8090 (`/info`, `/presets`, `/sources`, `/now_playing`) | hoch, aber keine Shell | null bei GET | – |
| D: Micro-USB-Kabel Mac ↔ Gerät, USB-Netzwerk, Gerät unter `http://203.0.113.1:8090/info` | laut Bose-Support | null | – |

**Entscheidung Runde 1:** Methode A über eine direkte LAN-Verbindung, Fallback A'. C dient der Vorabprüfung (Firmware-Version). B wird nicht benutzt.

## Methode A im Detail

Bedingungen, die sich in der Community als wichtig herausgestellt haben (soundcork Issue #172):
- Partitionstabelle **MBR**, eine Partition **FAT32**, möglichst ≤ 4 GB.
- **Boot-Flag (aktiv)** auf der Partition. Ohne das Flag wurde der Stick nicht erkannt. `diskutil` kann das Flag nicht setzen, auf dem Mac braucht es `fdisk -e`. Unter Windows: `diskpart` → `active`.
- Im Wurzelverzeichnis liegt eine leere Datei `remote_services` **ohne Endung**.
- macOS-Metadaten entfernen (`.fseventsd`, `.Spotlight-V100`, `._*`) und Spotlight-Indexierung abschalten (`mdutil -i off`). Diese Dateien sollen die Erkennung verhindert haben.
- Kein exFAT.
- Das Gerät mit gestecktem Stick neu starten (Strom trennen) und 30–90 s warten.
- Mehrere Berichte nutzten Ethernet statt WLAN. Ob das notwendig war, ist ungeklärt.

Danach: SSH auf Port 22 und/oder Telnet auf Port 23, Benutzer `root`, **kein Passwort**.

Dauerhaft auch ohne Stick: `touch /mnt/nv/remote_services`. Das ist eine Änderung am Gerät und deshalb **nicht Teil von Runde 1**.

## SSH-Besonderheiten

Der SSH-Server des Geräts ist alt und bietet nur die Host-Key-Typen `ssh-rsa` und `ssh-dss` an. Der Mac hat OpenSSH 10.3: `ssh-dss` wurde dort vollständig entfernt, `ssh-rsa` ist standardmäßig deaktiviert.

```
ssh -oHostKeyAlgorithms=+ssh-rsa -oPubkeyAcceptedAlgorithms=+ssh-rsa root@<IP>
```

Falls ein Fehler zu Schlüsselaustausch oder Cipher kommt: `KexAlgorithms +diffie-hellman-group14-sha1,diffie-hellman-group1-sha1`, `Ciphers +aes128-cbc,aes256-cbc,3des-cbc`.
`scp` benötigt `-O` (altes SCP-Protokoll), weil vermutlich kein `sftp-server` auf dem Gerät liegt.

## Port 17000 (nur zur Information)

Die TAP-Diagnosekonsole (`telnet <IP> 17000`) ist ohne Login erreichbar. Bekannte Befehle sind z. B. `sys configuration bmxRegistryUrl <url>`, `envswitch boseurls set …`, `getpdo CurrentSystemConfiguration` und `sys reboot`. Damit lassen sich Cloud-URLs auch ohne Root umbiegen (gesellix Issue #221). Das ist eine mögliche Alternative für Runde 2, birgt aber Schreibrisiken. In Runde 1 wird die Konsole nicht angefasst.

## Rückseite SoundTouch 30

Ethernet RJ45 · USB Standard-A (Update per USB-Stick) · USB Micro-B (Setup/Update am PC) · 3,5-mm-AUX.

## Quellen
- https://github.com/deborahgu/soundcork
- https://github.com/deborahgu/soundcork/issues/172
- https://github.com/gesellix/Bose-SoundTouch
- https://github.com/gesellix/Bose-SoundTouch/blob/main/scripts/on-device-install/README.md
- https://github.com/gesellix/Bose-SoundTouch/issues/221
- https://gesellix.github.io/Bose-SoundTouch/docs/guides/SURVIVAL-GUIDE/
- https://github.com/opencloudtouch/opencloudtouch/issues/575
- https://gist.github.com/gmuth/3cb7945df6654a965a8a4c60de2627b5
- https://timvw.be/2026/02/17/keep-your-bose-soundtouch-speaker-alive-after-the-shutdown/
- https://hackaday.com/2014/09/30/finding-a-shell-in-a-bose-soundtouch/
- http://flarn2006.blogspot.com/2014/09/hacking-bose-soundtouch-and-its-linux.html
- https://support.bose.de/article/st30-speakerwireless-understanding-the-rear-inputs---ka08c000000hgkvaae
- https://support.bose.com/s/article/st30iii-speakerwireless-determining-the-mac-address---ka08c000001pxzoaa2
