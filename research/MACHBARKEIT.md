# Machbarkeitstest (Phase 3, 26.10.2026)

Gerät: SoundTouch 20, FW 27.0.1, per LAN am Mac (192.168.2.2). Testaufbau: `strev core -spike` (Go 1.27.3, statisch, ARMv7) unter `/mnt/nv/strev/bin/strev`, gestartet aus `rc.local` → `strev-boot.sh`. `/mnt/nv/OverrideSdkPrivateCfg.xml` = Original mit nur geänderter `bmxRegistryUrl=http://127.0.0.1:8181/bmx/registry/v1/services`.

## Ergebnisse

| # | Prüfung | Ergebnis |
|---|---|---|
| M0 | Go-Binary auf Kernel 3.14 | läuft, 7,1 MB, RSS 3,3–4,4 MB |
| M3.1 | BoseApp ruft die Registry ab | ja, kurz nach dem Boot: `GET /bmx/registry/v1/services`, UA `Bose_Lisa/27.0.1` |
| M3.2 | `/sources` | `LOCAL_INTERNET_RADIO status="READY"` (vorher nicht gelistet) |
| M3.3 | `POST /storePreset` mit `LOCAL_INTERNET_RADIO`, **relativer** Location `/station?data=<b64>` | angenommen, Preset in der Antwort enthalten |
| M3.4 | `/key PRESET_6` | `GET …/orion/station?data=…` (UA `Bose_Lisa/27.0.1`), **kein Token-Abruf**; `now_playing`: `PLAY_STATE`, `stationName` = itemName |
| M3.5 | physisch (Nutzer) | Ton ja; Display zeigt den itemName („1LIVE PROXY“); Tasten 4/5/6 am Gerät **und** auf der Fernbedienung spielen den richtigen Sender mit richtigem Namen |
| M3.5 | langes Drücken (Taste 3, 1LIVE Proxy lief) | Piepton, Display „3 Preset erstellt“, Preset 3 = exakte Kopie des laufenden ContentItems (Location mit derselben streamUrl) |
| M3.6 | absolute Location | nicht nötig (relativ funktioniert) |
| M3.7 | HTTPS direkt (1LIVE `icecastssl.wdr.de` → 302 `rndfnk.com`) | spielt (`PLAY_STATE`, Ton bestätigt). Andere Sender (z. B. mit Let's-Encrypt-Kette) nicht einzeln getestet, wegen des Proxys nicht nötig |
| M3.8 | Proxy-Ziel `http://127.0.0.1:8181/teststream` | spielt; der Player (UA `Bose/7.22.0`) ruft die lokale URL ab, Ton bestätigt |
| M3.9 | `/performWirelessSiteSurvey` bei gestecktem LAN | `<PerformWirelessSiteSurveyResponse error="ethernetConnected"/>`: **verweigert** |
| M3.9b | eigener Scan: `ip link set wlan0 up; iw dev wlan0 scan; ip link set wlan0 down` bei LAN | **funktioniert** (9 Netze mit SSID, Signal, RSN); LAN bleibt verbunden |
| M3.9c | `POST /addWirelessProfile` bei LAN | Wurzelelement muss **`<AddWirelessProfile timeout="30">`** heißen (klein → `1019 CLIENT_XML_ERROR`). NetManager testet die Verbindung wirklich (`AddProfile(), m_mode=1` → `AddProfileComplete(0, SSID_NOT_FOUND)` nach ≈32 s). Fehlschlag → `1035 WIFI_PROFILE_SETUP_FAILED` mit Grund im Text (`SSID_NOT_FOUND`, laut Strings auch `AUTHENTICATION_FAILED`, `AUTHENTICATION_TIMEOUT`, `INCORRECT_SECURITY_SETTINGS`, …); kein Profil gespeichert (`wifiProfileCount` bleibt 2, `NetworkProfiles.xml` unverändert). Die Fehlerantwort enthält in `<ancillary>` die gespeicherten SSIDs → **nie an die UI weitergeben** |
| M3.9d | Wiedergabe nach WLAN-Test | `now_playing` danach `INVALID_SOURCE`, Ursache vermutlich AddProfile → in Phase 5 prüfen, in der UI darauf hinweisen |
| M3.10 | Ressourcen `strev core` | RSS 4,4 MB, CPU 0 % im Leerlauf |

## Folgerungen für die Umsetzung
- Relative Orion-Location, kein Token-Endpunkt nötig (bleibt trotzdem drin, falls andere Abläufe ihn brauchen).
- Proxy-Weg funktioniert. Damit ist die Isolation über Egress-Firewall + Proxy umsetzbar.
- **Langes Drücken** kopiert den laufenden Inhalt auf die Taste. Da die Station-Antwort nur für konfigurierte URLs eine Proxy-URL liefert, spielt die kopierte Taste denselben Sender. `core` setzt beim nächsten Boot oder Speichern die Web-Belegung wieder.
- **WLAN-Seite:** Scan über eigenen `iw`-Scan (Interface kurz hoch und wieder runter), Profil hinzufügen und testen über `<AddWirelessProfile timeout="30"><profile ssid password securityType/></AddWirelessProfile>`. Das klappt auch bei gestecktem LAN, ein Erfolg bedeutet dann, dass das Profil gespeichert und die Verbindung getestet ist.
- Die alten TuneIn-Presets werden komplett durch offizielle Sender-URLs ersetzt (Wunsch des Nutzers: keine TuneIn-Links).
