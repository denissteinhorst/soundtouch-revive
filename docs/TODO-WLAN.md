# TODO: WLAN-Test robuster machen und Profile einzeln löschen

Stand: 2026-10-27. Diese Datei dient als Übergabe: Wer weitermacht (Claude oder Codex), findet hier den Befund, die geplanten Änderungen und die offenen Recherchepunkte.

## Vorfall (2026-10-27, Handy-Hotspot)

Ablauf: angemeldet, WLANs gesucht, den Hotspot gewählt, Passwort eingegeben, „Verbinden & testen“ geklickt.

1. Die Seite lud endlos und lud sich nicht selbst neu. Das WLAN-Licht am Gerät blinkte. Das Handy zeigte, dass das Gerät verbunden war, und die Verbindung blieb bestehen.
2. Manuelles Neuladen schlug fehl, und Radio spielte nicht.
3. Auch nach dem Ziehen des LAN-Kabels spielte kein Radio. Später trennte sich das Handy von selbst.
4. Nach dem Wiedereinstecken des Kabels lief das Radio, aber die Weboberfläche war nicht erreichbar. Erst ein harter Neustart (Netzstecker) hat das behoben.

Danach war `NetworkProfiles.xml` von 12:48 und es waren 3 Profile gespeichert. Das Hotspot-Profil wurde also vermutlich gespeichert. Die Logs liegen in `/var/volatile` (RAM) und waren nach dem Neustart verloren.

## Befund (hergeleitet, nicht belegt)

- **Endloses Laden:** `runWifiTest` wartet nur 2 s (`src/internal/core/core.go`, `time.Sleep(2 * time.Second)`), bevor eth0 abgeschaltet wird. In dieser Zeit muss der Browser der Weiterleitung folgen (303 → `GET /wlan`). Dabei fragt `page()` den Netzwerkstatus und die Tasten bei der Firmware ab und lädt CSS und JS. Das reicht nicht. Die Seite mit „Test läuft“ und `Refresh` kommt nie an.
- **Radio läuft, Oberfläche nicht erreichbar:** Die INPUT-Regeln baut `/opt/Bose/Firewall -4i eth0 -i wlan0 /etc/init.d/Firewalls/update_iptables` bei jeder IP-Änderung neu (Netlink). Für eth0 erlaubt sie nur das aktuelle Subnetz:
  ```
  -A INPUT -s 192.168.2.0/24 -i eth0 -j ACCEPT
  -A INPUT -i eth0 -j DROP
  ```
  Wird eth0 alle 300 ms abgeschaltet, ändert sich die IP sehr oft. Läuft `update_iptables` gerade, während eth0 keine IP hat, und verpasst den letzten Wechsel, fehlt die ACCEPT-Zeile. Dann werden neue Verbindungen aus dem LAN verworfen, auch HTTPS :443. Der Stream läuft trotzdem weiter, weil das Gerät die Verbindung selbst aufbaut (ausgehend, ESTABLISHED). Unser Wächter in `strev-boot.sh` prüft die INPUT-Regeln nicht.
- **Kein Radio während des Tests:** vermutlich hing die Firmware noch im Testmodus von `addWirelessProfile` (WLAN-Licht blinkt). Siehe auch `research/MACHBARKEIT.md` M3.9d (`now_playing` danach `INVALID_SOURCE`). Ohne Logs ist das nicht belegt.

## Umsetzen

### 1. ✅ INPUT-Firewall-Regel für eth0 sicherstellen

> Erledigt (noch nicht auf dem Gerät getestet): `strev-fw.sh input` prüft eth0/wlan0 und führt bei fehlender ACCEPT-Regel `update_iptables eth0 wlan0` aus. Aufrufe: `checkInputFirewall()` am Ende von `runWifiTest` und der Wächter in `strev-boot.sh` (alle 30 s, nicht während der Marker `wifitest` existiert). Hinweis: `/opt/Bose/Firewall` beendet sich laut eigener Hilfe, wenn `update_iptables` einmal fehlschlägt. shepherdd sollte ihn dann neu starten (`Shepherd-spotty.xml`), der Wächter fängt es zusätzlich ab.

- Nach dem Test (in `up()` bzw. nach `defer` in `runWifiTest`): warten, bis eth0 eine IPv4-Adresse hat (höchstens ca. 60 s). Dann prüfen, ob `iptables -S INPUT` die Zeile `-A INPUT -s <subnetz> -i eth0 -j ACCEPT` enthält. Fehlt sie, `/etc/init.d/Firewalls/update_iptables eth0 wlan0` ausführen. So wie `/opt/Bose/Firewall` es aufruft: prüfen, ob die Ausgabe an `iptables-restore` geht oder das Skript selbst anwendet, vorher auf dem Gerät mit `cat` nachsehen.
- Dieselbe Prüfung zusätzlich im Wächter in `src/device/strev-boot.sh` (alle 30 s), auch für wlan0, wenn wlan0 eine IP hat. Ins Log schreiben: „Wächter: INPUT-Regeln für eth0 wiederhergestellt“.
- Reihenfolge der Regeln beachten: die ACCEPT-Zeile muss vor `-A INPUT -i eth0 -j DROP` stehen. Am sichersten ist es, `update_iptables` neu laufen zu lassen, statt selbst Regeln einzufügen.

### 2. ✅ Vorwarnung und Wartebildschirm in der Oberfläche

> Erledigt (noch nicht im Browser auf dem Gerät getestet): Der Hinweis „LAN ist dabei getrennt“ steht jetzt sichtbar neben dem Button. `app.js` (`startWifiTest`/`waitForDevice`) schickt das Formular per `fetch` mit `X-Strev-Async: 1`. `wlanConnect` antwortet dann über `wlanDone()` mit JSON statt mit einem Redirect. Die Seite fragt ab 8 s alle 4 s `GET /wlan/status` ab (je 4 s Timeout) und lädt erst neu, wenn das Gerät **zweimal hintereinander** `running:false` meldet, danach folgen noch 3 s Puffer. Nach 6 Minuten zeigt sie den Hinweis und einen Button „Jetzt neu laden“. Ohne JS: `Refresh` 150 s. Test: `TestWlanAsync`.

- Den Hinweis neben dem Button „Verbinden & testen“ sichtbar machen (nicht nur im `<details>`): „LAN ist etwa 1–2 Minuten getrennt. Die Seite lädt sich danach selbst neu.“
- Beim Absenden per JavaScript (`src/internal/web/static/app.js`) sofort einen Wartebildschirm mit Countdown zeigen, ohne auf die Antwort des Servers zu warten. Ohne JS bleibt das bisherige Verhalten.
- **Neuladen mit Sicherheitspuffer:** nicht einmal nach einer festen Zeit neu laden, sondern:
  - Countdown bis zum frühesten Ende (Testdauer plus Puffer, z. B. 90 s).
  - Danach alle 5 s mit `fetch` einen leichten Endpunkt prüfen (z. B. `GET /healthz` ohne Login oder `/wlan` mit `cache: "no-store"`). Erst wenn er antwortet, `location.reload()` bzw. auf `/wlan#wlan-test` wechseln.
  - Bis höchstens ca. 5 Minuten weiterprüfen. Danach Hinweis anzeigen: „Gerät noch nicht erreichbar. Ggf. LAN-Kabel prüfen oder ein paar Minuten warten, dann neu laden.“
  - Fehlt ein JS-Fallback, `Refresh` im `<meta>` von 80 s auf z. B. 150 s anheben (`st.Refresh` in `wlanConnect`).
- ✅ In `core` die Wartezeit vor dem Abschalten von eth0 von 2 s auf 5 s erhöhen. Die Meldung an den Browser entsprechend anpassen („ca. 1–2 Minuten“).

### 3. ✅ Logs bleiben auch nach einem harten Neustart erhalten

> Erledigt: `wlog()` in `core.go` schreibt zusätzlich nach `/mnt/nv/strev/wifitest.log` (0600, höchstens 32 KB, danach wird auf die letzten 16 KB gekürzt). Protokolliert wird der Zustand vorher und nachher (`netSummary`, ohne SSIDs).

- Den Ablauf des WLAN-Tests zusätzlich in eine kleine Datei in `/mnt/nv/strev/` schreiben, z. B. `wifitest.log`, auf ca. 32 KB begrenzen, ältere Einträge abschneiden. Nur selten schreiben (Flash).
- Inhalt: Zeitstempel, Schritte (eth0 ab, Firmware meldet LAN getrennt, Ergebnis/Fehlergrund, eth0 an, IP zurück nach X s, Firewall-Regel ok/repariert). Zur Diagnose auch den Zustand von `networkInfo` und `getActiveWirelessProfile` vor und nach dem Test.
- **Keine Passwörter loggen**, die SSID nur als Länge (wie bisher) oder gekürzt. Die `ancillary`-Daten der Fehlerantwort enthalten alle gespeicherten SSIDs und gehören nicht ins Log und nicht in die UI.

### 4. ✅ Prüfen, ob LAN nach dem Test wirklich zurück ist

> Erledigt: `waitEthBack()` wartet bis zu 90 s auf eine IP an eth0 und auf `NETWORK_ETHERNET_CONNECTED`. Nach 30 s ohne Erfolg wird eth0 einmal aus- und wieder eingeschaltet. Das Ergebnis wird erst danach auf `Done` gesetzt.

- Nach `ip link set eth0 up`: warten, bis eth0 eine IP hat und `networkInfo` `NETWORK_ETHERNET_CONNECTED` meldet. Danach Firewall-Prüfung (Punkt 1).
- Klappt das nicht innerhalb von ca. 60 s: `ip link set eth0 down; sleep 2; ip link set eth0 up` einmal wiederholen und ins Log schreiben.
- Das Ergebnis des Tests erst danach auf `Done` setzen, damit die Seite nach dem Neuladen den echten Zustand zeigt.

### 5. Gespeicherte WLANs mit SSID anzeigen und einzeln löschen

> ✅ Anzeigen erledigt: `wifi.Profiles()`/`ParseProfiles()` (`src/internal/wifi/profiles.go`, liest nur SSID/security/priority/lastConnected), `GET /internal/wifi/profiles` in core, Liste in der Kachel „Gespeicherte WLANs“ (`#wlan-gespeichert`).
>
> ✅ Löschen umgesetzt (Weg B) und **auf dem Gerät bestätigt** (2026-10-27 13:19): Nach dem Neustart war der Hotspot weg, `wifiProfileCount` = 2, die übrigen Profile waren unverändert.
>
> ✅ Umbau nach Rückmeldung (sofortiger Neustart je Netz war untragbar): Entfernen **merkt nur vor** (`POST /wlan/forget` → core `POST /internal/wifi/forget` mit `ssid`, `all`, `undo`, Vormerkung nur im RAM von core). Pro Eintrag gibt es „Entfernen“/„Rückgängig“ und dazu „Alle entfernen“/„Alle Vormerkungen aufheben“. Solange etwas vorgemerkt ist, zeigt die Leiste unten (`#save-bar`, gemeinsam mit den Sendern) „Netzwerkänderungen werden erst nach einem Neustart übernommen“ und den Button **„Übernehmen & neu starten“** (`name=apply_network` im Formular `#presets`). `presetsSave` speichert zuerst die Sender (ungültig → kein Neustart) und ruft dann core `POST /internal/wifi/apply` auf: alle vorgemerkten Profile in einem Schritt entfernen, eine Sicherung anlegen, neu starten. `app.js` wartet auf den Neustart (`waitForDevice(..., reboot=true)` zählt erst, nachdem das Gerät weg war). Tests: `TestWifiForget`, `TestWlanAsync`.
>
> Recherche-Ergebnis: Die TAP-Konsole 17000 kennt `wifi …` nicht („Command not found“, auch `help`). NetManager hat zwar die Konsolenbefehle `wifi profiles add|info|clear`, aber keinen zum Entfernen eines einzelnen Profils. Port 40018 spricht Protobuf-IPC. Shepherd startet bei Absturz von NetManager das ganze Gerät neu (`recovery="reboot"` in `/opt/Bose/etc/Shepherd-spotty.xml`). Der Zeitstempel von `NetworkProfiles.xml` (12:48) blieb über den harten Neustart erhalten, NetManager schreibt die Datei also wohl nur bei Änderungen.
>
> **Im Test prüfen:** Ist das Profil nach dem Neustart wirklich weg (`wifiProfileCount` in `/networkInfo`), sind die übrigen Profile unverändert, und funktioniert ein übriges WLAN ohne LAN-Kabel noch? Falls NetManager die Datei beim Herunterfahren zurückschreibt: Sicherung aus `backup/` zurückspielen und als Alternative die Datei erst schreiben, wenn NetManager schon beendet ist (z. B. per Skript beim Shutdown).

- **Anzeigen:** `core` liest `/mnt/nv/BoseApp-Persistence/1/NetworkProfiles.xml` (core läuft als root). Die SSIDs stehen im Klartext:
  ```xml
  <WiFiProfiles>
    <profile SSID="…" priority="0" security="wpa_or_wpa2" passphrase="…" wepKey="…" encrypted="true" lastConnected="…" />
  </WiFiProfiles>
  ```
  Nur `SSID`, `security`, `priority` und `lastConnected` übernehmen. **`passphrase` und `wepKey` nie lesen oder weitergeben.** Neuer Endpunkt `GET /internal/wifi/profiles`. In der UI (`index.html`, Kachel „Gespeicherte WLANs“ und `#netzwerk`) eine Liste mit SSID, ggf. „aktiv“ und einen Löschen-Button pro Eintrag (mit Bestätigung, CSRF wie bei den anderen Formularen).
- **Löschen: Recherche (Stand vor der Umsetzung, siehe oben).** Die HTTP-API auf :8090 hat keinen Endpunkt zum Entfernen eines Profils. Gefundene Spuren:
  - `NetManager` (IPC auf 127.0.0.1:40018, Protobuf): Strings `SetProfiles`, `DeleteProfiles`, `Remove profile '%s'`, `REMOVE_NETWORK`, `%s: SSID |%s| not found in current profiles`, `EVT_NETMANAGER_GET_WIRELESS_PROFILES`. Die Profile sind ein PDO (`CPdoImpl<NetManager::Protobuf::WiFiProfiles>`, `PbPersistable`) und werden in `NetworkProfiles.xml` gespeichert. `Remove profile` und `REMOVE_NETWORK` gehören vermutlich zum Abgleich mit wpa_supplicant, wenn sich die Liste ändert.
  - `BoseApp`, TAP-Konsole (127.0.0.1:17000): Befehle `airplay clear wifi profiles` („Clear all the wifi profiles on BCO and the SCM.“) und `airplay print wifi profiles`, außerdem `EVT_AIRPLAY_CLEAR_WIFI_PROFILE` (Einzahl). `help` über `nc 127.0.0.1 17000` antwortet nur mit „Command not found“. Für die TAP-Konsole gilt laut `research/04-risiken.md`: keine schreibenden Befehle ohne Rücksprache (`demo enter`, `sys configuration`, `envswitch` sind gefährlich).
  - Möglicher Weg A (bevorzugt prüfen): TAP-Befehle `getpdo`/`setpdo` für das PDO der WLAN-Profile (Name herausfinden, z. B. über `strings /opt/Bose/NetManager | grep -i pdo`). Mit `getpdo` lesen, ein Profil entfernen, mit `setpdo` zurückschreiben. NetManager gleicht dann wpa_supplicant ab.
  - Möglicher Weg B: `NetworkProfiles.xml` bearbeiten (vorher sichern), danach NetManager neu starten lassen (shepherdd startet ihn neu). Risiko: NetManager schreibt beim Beenden seinen Speicherstand zurück; die Passwörter sind verschlüsselt (`encrypted="true"`) und müssen unverändert bleiben.
  - Vor jedem Versuch: `scripts/backup.sh` laufen lassen (Backup von `/mnt/nv`) und den Versuch mit LAN-Kabel machen, damit das Gerät erreichbar bleibt.
- Neue Profile beim Hinzufügen nicht zusätzlich selbst speichern. Die Firmware-Datei ist die einzige Quelle, so passen Anzeige und Wirklichkeit immer zusammen.

### 6. ✅ Kein „Passwort speichern?“ beim WLAN-Test

> Rückmeldung nach dem Umbau auf `fetch`: Beim Anlegen des WLANs bot der Browser wieder an, das Passwort zu speichern. Behoben: Das Feld heißt jetzt `wkey` statt `password` (`wlanConnect` liest `wkey`), und `sendAsync()` leert alle `input.masked` direkt nach dem Auslesen, bevor die Anfrage rausgeht. Der Test prüft zusätzlich, dass kein `name="password"` auf der Seite steht. Vom Nutzer auf dem Gerät bestätigt (2026-10-27).

## Danach: physischer Test (mit dem Nutzer)

> 2026-10-27: Entfernen (einzeln, alle, rückgängig, gesammelt übernehmen inkl. Sender) hat der Nutzer getestet: funktioniert.

> Stand 2026-10-27 13:35: Version mit vorgemerktem Entfernen installiert und committet. Davor, 13:18: Punkte 1–5 sind umgesetzt, alle Go-Tests grün, Version `idle-matrix-uhr-v1-13-ga7e7491-dirty` ist per `scripts/install.sh` installiert, aber **noch nicht committet**. Auf dem Gerät geprüft: `strev-fw.sh input` → rc 0, `GET /internal/wifi/profiles` liefert 3 SSIDs. **Offen: die Tests 1–5 unten.**

Ablauf siehe Memory „Testablauf einhalten“: kurz anleiten, nicht zwischendurch deployen, vor dem Test den aktuellen Zugangscode frisch vom Gerät lesen und nennen.

1. Hotspot hinzufügen, während das LAN-Kabel steckt. Erwartet: Wartebildschirm sofort, Countdown, danach lädt sich die Seite selbst neu und zeigt das Ergebnis.
2. Direkt danach: Oberfläche über LAN erreichbar, Radio spielt, `iptables -S INPUT` enthält die ACCEPT-Zeile für eth0.
3. `/mnt/nv/strev/wifitest.log` lesen.
4. Ein Profil einzeln löschen. Erwartet: verschwindet aus der Liste, `wifiProfileCount` sinkt, die anderen Profile bleiben erhalten.
5. `docs/TESTPROTOKOLL.md` ergänzen.

## Betroffene Dateien

- `src/internal/core/core.go`: `runWifiTest`, `waitEthDisconnected`, neuer Profile-Endpunkt, Firewall-Prüfung
- `src/internal/bose/bose.go`: ggf. Löschen über PDO/TAP
- `src/internal/web/web.go`, `templates/index.html`, `static/app.js`, `static/style.css`: Wartebildschirm, Liste und Löschen
- `src/device/strev-boot.sh`: Wächter für INPUT-Regeln
- `docs/ARCHITEKTUR.md`, `docs/TESTPROTOKOLL.md`: Doku nachziehen
