# SoundTouch 10: Befunde und Machbarkeit

Stand: 05.12.2026. Gerät am Linux-NUC über das Micro-USB-Kabel (Buchse „Service“), ohne Stick, ohne Root. Alle Abfragen nur lesend, bis auf einen `/speaker`-Versuch, bei dem nichts passierte.

## Gerät
| Feld | Wert |
|---|---|
| Modell | SoundTouch 10, `variant=rhino`, `moduleType=sm2` |
| Firmware | 27.0.1.46282.4378406 (gleich wie das Referenzgerät ST20) |
| Anschlüsse | Micro-USB „Service“, AUX, Strom. **Kein** Ethernet, **keine** USB-A-Buchse, **kein** Display |
| WLAN | `wlan0` und `wlan1`, ein altes Profil gespeichert (nicht verbunden) |

## USB-Service-Port = Netzwerk
Das Gerät meldet sich als USB-Gadget `05a7:0921 Bose SoundTouch System` (RNDIS/CDC-Ethernet). Linux richtet ohne Zutun eine Schnittstelle ein:
- PC: `203.0.113.2/30`, Gerät: **`203.0.113.1`** (immer gleich, kein DHCP-Raten).
- Offen: 80 (Bose „Access Point Setup“), 8080 (libwebsockets), 8090 (Web-API), 8091, 17000 (TAP, nicht benutzen), 17008, 30030.
- Zu: 22, 23, 443 (ohne Stick kein SSH, wie beim ST20).

## WLAN ohne App
`http://203.0.113.1/` ist Boses eigene Setup-Seite. Sie ruft `POST :8090/performWirelessSiteSurvey` und `POST :8090/addWirelessProfile` auf. Damit lässt sich das Gerät über das USB-Kabel ins Heim-WLAN bringen, ganz ohne Bose-App und Cloud.

## Root-Zugang (getestet)
Der PC erreicht das Gerät nur über USB (Gastnetz ohne Client-zu-Client, Heimnetz nicht erreichbar). Ablauf, der funktioniert hat:
1. USB-Kabel ab, Wartungs-Stick per **Micro-USB-OTG-Adapter** in die Service-Buchse (Gerät bleibt am Strom).
2. 60 s warten: `mount.sh` erkennt `remote_services` und startet `sshd` und `telnetd`.
3. Stick ab, USB-Kabel wieder an. `sshd` läuft weiter, das USB-Netz kommt zurück.
4. `ssh -o HostKeyAlgorithms=+ssh-rsa root@203.0.113.1` → `uid=0(root)`, ohne Passwort.

Hinweis Linux: OpenSSH 10.0 (Debian) kennt `WarnWeakCrypto` aus `scripts/ssh_config` nicht (Mac: 10.3).

## Gerät mit Root (Stand 05.12.2026)
- Kernel 3.14.43, armv7l, **122 MB RAM** (20 MB frei). Kein Platz, um ein Backup auf dem Gerät zwischenzulagern → Backup per SSH-Stream, Prüfsummen auf dem Gerät gegen lokal. Ergebnis: alle 13 MTD, `/mnt/nv`, `/etc`, `/opt/Bose/etc` OK.
- MTD-Layout wie ST20 (13 Partitionen), 0 Bad Blocks, 0 ECC-Fehler.
- `/mnt/nv`: 31,6 MB, 29,8 MB frei. `shelby_local` enthält den `rc.local`-Haken.
- **Kein `/dev/fb0`** → `strev` läuft ohne Display. `KeyLoop` hängt heute am Display und würde nicht starten.
- Netz: `usb0` 203.0.113.1/30 (`udhcpd` verteilt .2), `wlan0`, `wlan1`. Kein `eth0`.
- Firewall ab Werk: `INPUT -i wlan0 -j DROP` (außer ESTABLISHED), `usb0` komplett offen.
- Gespeichertes WLAN-Profil „Heim-WLAN“ mit veraltetem Passwort (`WRONG_KEY`, > 300 Versuche).
- Kein `aplay`/`mpg123`/GStreamer-CLI. ALSA-Treiber `snd_aic3256`, `snd_shelby`, Audio gehört BoseApp.

## Tasten (getestet)
Beim ST10 verarbeitet der Prozess `Rhino` die Tasten und setzt die Lautstärke über die lokale Web-API. Es gibt **kein** `EVT_VOLUME_UP/DOWN` wie beim ST20. Im Standby:
```
Rhino[…]: SendGroupUINotificationMsg:
WebServer[…]: HandleMessage: prop=0 url=[volume] body=[<volume>39</volume>]
```
Lauter + Leiser gleichzeitig ergibt zwei solche Zeilen in derselben Sekunde (39, dann 38). Die Lautstärke ändert sich unterm Strich nicht. Erkennung: Lautstärke +1 und −1 innerhalb von 600 ms, Quelle `STANDBY`.

## Sprachausgabe statt Display
- `POST :8090/speaker` (Bose-Benachrichtigung) hängt ohne Antwort, die Quelle `NOTIFICATION` ist `UNAVAILABLE` (braucht die Cloud). Diesen Weg nicht nutzen.
- Machbarer Weg: `strev` spielt Audio bereits als `LOCAL_INTERNET_RADIO` über den eigenen Proxy. Eine Ansage („Adresse 192 Punkt 168 … Passwort 1 2 3 4 – 5 6 7 8“) wird aus vorab erzeugten MP3-Schnipseln (Ziffern 0–9, „Punkt“, „Adresse“, „Passwort“, Pausen) zusammengesetzt und wie ein Sender abgespielt. Die Schnipsel entstehen beim Build auf dem PC (z. B. Piper oder espeak-ng), auf dem Gerät läuft keine TTS-Engine.

## Noch offen
- WLAN-Test von `strev` ohne `eth0` (die Bose-Setup-Seite speichert Profile über USB, `usb0` gilt nicht als „wired“: `primaryIsWired="false"`).
- Sperrliste (`src/device/hosts`) für die ST10-Programme neu ableiten (Drehbuch Abschnitt 12).
- Sprachansage am Gerät hören (Lautstärke, Tempo).
