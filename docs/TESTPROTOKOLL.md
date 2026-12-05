# Testprotokoll (Referenzgerät SoundTouch 20, FW 27.0.1, 26.10.2026)

Legende: ✅ bestanden · 👤 vom Nutzer physisch bestätigt · 🤖 automatisch bzw. vom Assistenten geprüft · ⏳ offen (nur physisch möglich, Nutzer war nicht verfügbar)

## Gate und Machbarkeit
| # | Test | Ergebnis |
|---|---|---|
| B1 | Vollbackup aller 13 MTD-Partitionen + `/mnt/nv` + `/etc` + Env, `shasum -c` | ✅ 🤖 alle OK, 0 Bad Blocks, 0 ECC-Fehler |
| B2 | `uninstall.sh --dry-run`, `restore-nv.sh --dry-run` | ✅ 🤖 plausible Aktionen (vor der Installation 0 Abweichungen) |
| K1 | Notschalter (Stick-Datei → Marker → Reboot → Originalzustand → reaktivieren) | ✅ 🤖 vor und nach der Vollinstallation |
| K1.5 | BT, AUX, Fernbedienung nach mehreren Neustarts | ✅ 👤 |
| M3 | LOCAL_INTERNET_RADIO über lokale BMX/Orion, Proxy-Weg, Display-Name, Gerät + Fernbedienung | ✅ 👤 (siehe `research/MACHBARKEIT.md`) |

## Funktion
| # | Test | Ergebnis |
|---|---|---|
| 5.2 | Tasten 1–6 an Gerät **und** Fernbedienung, richtiger Sender und Displayname | ✅ 👤 mit der ersten Standardbelegung. Die neue Standardbelegung (Nutzerliste) ist am Gerät gesetzt und 🤖 abgespielt (Proxy liefert je 0,5–1,2 MB in 30 s an den Player), ⏳ Hörprobe durch den Nutzer steht noch aus |
| 5.3 | Umbenennen in der Weboberfläche wirkt sofort auf das Display | ✅ 👤 |
| 5.3b | „Testen“ zeigt „abspielbar“ | ✅ 👤 und 🤖 alle 6 Sender TLS 1.3 (`docs/STREAMS.md`) |
| 5.4 | BT, AUX, Lautstärke nach der Vollinstallation | ✅ 👤 BT/AUX/Lautstärke nach dem Machbarkeitstest bestätigt. ⏳ erneute Bestätigung nach der Vollinstallation offen |
| 5.5 | Neustart: Presets, Regeln, Mounts, Dienste | ✅ 🤖 (`reboot`, mehrfach). ⏳ Stromtrennung mit der Vollinstallation nicht erneut geprüft (Stromtrennung mit `rc.local` in K1/Runde 1 ✅) |
| 5.5b | Netzwechsel LAN → WLAN → LAN: Firewall-Regeln bleiben (Bose-Firewall bindet unsere Regeln ein) | ✅ 👤 + 🤖 |
| 5.10 | WLAN-Liste, Profil per Oberfläche bei gestecktem LAN anlegen, Kabel ziehen → Hotspot, Radio läuft, Kabel stecken → LAN | ✅ 👤 + 🤖 (Profil per Oberfläche: „Verbindung erfolgreich getestet“) |
| 5.11 | Ressourcen | ✅ 🤖 Leerlauf: core 5,7 MB + web 4,2 MB RSS, 0 % CPU. Wiedergabe 320 kbit/s: core 8,5 MB, strev 0 % CPU. 20 parallele Logins während der Wiedergabe: web bis 61 % CPU, RSS je ≈8,6 MB, **Wiedergabe ohne Unterbrechung**, Logins nacheinander (≈5 s je Login) |

## Sicherheit (`scripts/test-web.sh --lockout` gegen das Gerät: 61/61 bestanden)
| Bereich | Geprüft |
|---|---|
| TLS | 1.0/1.1 abgelehnt, 1.2/1.3 möglich, Zertifikat `notAfter=Dec 31 23:59:59 9999 GMT` |
| Header | CSP `default-src 'none'`, `frame-ancestors 'none'`, XFO DENY, nosniff, Referrer-Policy same-origin, no-store, kein `<script>` |
| Zugriff | ohne Sitzung → Login bzw. 403, Pfad-Traversal liefert keine Datei |
| Login | ohne CSRF → 403, richtig → 303 + Cookie `__Host-` HttpOnly/Secure/SameSite=Strict, Sperre nach 5 Fehlversuchen (auch richtiges Passwort → 429) |
| CSRF/Origin | falsches Token, fremder Origin und `Origin: null` → 403 |
| Eingaben | Shell-Metazeichen, `$(id)`, Backticks, Pipes, `<script>`, Attribut-Ausbruch, `]]>&xxe;`, CRLF/Header-Injection, `javascript:`/`JaVaScRiPt:`/`file:`/`data:`/`ftp:`, Userinfo, fehlender Host, Großbuchstaben-Schema, 600 Zeichen → alle 422, Ausgabe escaped, Presets am Gerät unverändert |
| Sitzung | Logout macht das Cookie ungültig. Leerlauf- und Absolut-Timeout per Unit-Test |
| Unit-Tests | `go test ./...`: SHA-512-crypt (Spezifikations-Vektoren + Abgleich mit BusyBox `cryptpw`), PBKDF2, Passwortformat + χ²-Verteilung, Sessions, Rate-Limit, Validierung, XML-Escaping, Orion nur für konfigurierte URLs, interne API nur mit Token, Cloud-Stubs, WLAN-Parser |
| SSH | ohne bzw. mit leerem Passwort abgelehnt, mit Passwort ok (`$6$rounds=100000$…`), Telnet geschlossen (Wächter), Kern-Port 8181 von außen geschlossen, nur 22 (mit Stick) und 443 offen |
| Rechte | `strev web` läuft als uid 65534 (nobody) |

## Isolation (am Gerät gemessen, 12 min inkl. Wiedergabe aller 6 Tasten und Standby)
- Externe Verbindungen ausschließlich zu Stream-Servern, TCP 443: `edgeNN.streamonkey.net` (Duisburg/Oberhausen), `rhh.streamabc.net`/Hetzner (Hamburg), `rndfnk.com` (WDR), `simulatorradio.stream`. Im Standby keine.
- DROP-Zähler der Egress-Firewall: **0**. Kein Prozess versuchte, ein nicht erlaubtes Ziel zu erreichen (`hosts`-Sperre + Override fangen die Bose-Dienste lokal ab: 109 Anfragen an die lokalen Stubs `/marge`, `/stats`).
- NTP: 1 Anfrage an `ptbtime1.ptb.de` (192.53.103.108), Geräteuhr sekundengenau.
- ⏳ **Ergänzend offen:** Mitschnitt am Mac (`scripts/capture.sh`, braucht `sudo`) über einen Kaltstart, um auch die DNS-Anfragen zu sehen. Erwartung: nur Sender- und PTB-Namen.

## Offene Punkte für den Nutzer
1. ✅ Passwortkonzept umgestellt (Nutzerentscheidung): Sitzungspasswort `NNNN-NNNN` pro Start im Display, SSH ohne Passwort nur mit Stick. Kein dauerhaftes Passwort mehr nötig.
2. ⏳ Hörprobe der neuen Standard-Sender (Tasten 1–6), BT/AUX nach der Vollinstallation, einmal Netzstecker ziehen.
3. ⏳ Optional: Mitschnitt am Mac (siehe oben).
4. ⏳ Endzustand: Heim-WLAN in der Oberfläche hinterlegen (oder am Router per Kabel), LAN vom Mac trennen, Wartungs-Stick abziehen, Internetfreigabe aus.

## Nachtrag 26.10.2026 abends: Display und Sitzungspasswort
| Test | Ergebnis |
|---|---|
| Boot-Bildschirm (Marke, Konfiguration, Linie, `https://<IP>`, Sitzungspasswort mit Null-Schrägstrich, Countdown 60 s) | ✅ 👤 flackerfrei, korrekt abgelaufen |
| Display-Overlay per write() mit 10/50 ms Korrektur | ❌ OLED-Controller hängt (schwarz bis stromlos) → ersetzt durch mmap-Wächter |
| mmap-Wächter 20 ms / 4 ms | 20 ms: 4–5× Flackern in 20 s; 4 ms: ✅ 👤 kein Flackern, ≈8 % CPU |
| Web-Login mit Sitzungspasswort (Ziffernfelder bzw. Feld `password`) | ✅ 🤖 (`303`), Unit-Tests für das Zusammensetzen der Felder |
| SSH ohne Passwort nur mit Stick | ✅ 🤖 nach Neuinstallation |
| Notschalter-Stick (`--notschalter`) als Rettungsweg | ✅ 👤 + 🤖 (Gerät im Originalzustand, SSH ohne Passwort, Datei per SSH entfernt) |

## Nachtrag 27.10.2026: WLAN-Test und gespeicherte WLANs
Anlass: Beim Anlegen eines Hotspot-Profils hing die Seite, danach lief Radio, die Oberfläche war aber erst nach einem harten Neustart wieder erreichbar. Ursache (per Protokoll bestätigt): Durch das schnelle Ab- und Einschalten von eth0 verpasste die Bose-Firewall (`/opt/Bose/Firewall` → `update_iptables`) eine Adressänderung, die INPUT-Regel `-s <Subnetz> -i eth0 -j ACCEPT` fehlte, neue Verbindungen aus dem LAN wurden verworfen.

| Test | Ergebnis |
|---|---|
| Hotspot bei gestecktem LAN anlegen: Wartefenster sofort, Seite lädt sich nach dem Test selbst neu, Ergebnis sichtbar, Radio spielt danach | ✅ 👤 |
| Protokoll `/mnt/nv/strev/wifitest.log`: „LAN wieder verbunden nach 24 s“, „INPUT-Regel für eth0 fehlte, update_iptables ausgeführt“ → Oberfläche danach erreichbar | ✅ 🤖 (Ursache bestätigt und automatisch behoben) |
| Kein Browser-Dialog „Passwort speichern?“ beim WLAN-Test (Feld `wkey`, wird vor dem Absenden geleert) | ✅ 👤 |
| Gespeicherte WLANs mit SSID in der Liste (nur SSID/Sicherheit aus `NetworkProfiles.xml`, keine Passwörter) | ✅ 👤 + 🤖 |
| Entfernen eines Profils per Datei + Neustart: Profil weg, `wifiProfileCount` sinkt, übrige Profile unverändert | ✅ 🤖 |
| Entfernen/Alle entfernen/Rückgängig nur vorgemerkt (kein Neustart), „Übernehmen & neu starten“ speichert geänderte Sender mit und startet einmal neu | ✅ 👤 |
| Unit-Tests: `TestParseProfiles`, `TestRemoveProfile`, `TestWifiForget`, `TestWlanAsync` | ✅ 🤖 |

---

# Testprotokoll SoundTouch 10 (FW 27.0.1, `variant=rhino`, 05.12.2026, Rechner: Linux/Debian 13)

Legende wie oben. Ablauf: [`DREHBUCH-ST10.md`](DREHBUCH-ST10.md), Befunde: [`research/05-soundtouch10.md`](../research/05-soundtouch10.md).

| # | Test | Ergebnis |
|---|---|---|
| S1 | USB-Netz über Buchse „Service“ (Rechner `203.0.113.2/30`, Gerät `.1`), `/info` | ✅ 🤖 |
| S2 | Root-Zugang: Stick per OTG 60 s, abziehen, Kabel an → `sshd` läuft weiter, `uid=0` | ✅ 👤 🤖 |
| S3 | Backup ohne Stick (SSH-Stream), Prüfsummen Gerät vs. Rechner, 0 Bad Blocks, 0 ECC-Fehler | ✅ 🤖 alle OK |
| S4 | `install.sh` mit `STREV_HOST=soundtouch10`, Prüfsummen, Neustart, HTTP 200 über USB | ✅ 🤖 |
| S5 | `sshd` nach dem Neustart nur über `usb0` (INPUT-DROP für 22/23 auf allen anderen Schnittstellen) | ✅ 🤖 |
| S6 | WLAN über Boses Setup-Seite `http://203.0.113.1/` (ohne Login), danach `LOCAL_INTERNET_RADIO` READY | ✅ 👤 🤖 (5 GHz) |
| S7 | Lauter + Leiser → Sprachansage Adresse + Passwort, verständlich, danach Standby | ✅ 👤 (auch aus `INVALID_SOURCE`) |
| S8 | Ansage ohne WLAN | erwartungsgemäß nicht möglich (`UNKNOWN_SOURCE_ERROR`), im Drehbuch berücksichtigt |
| S9 | `http://<WLAN-IP>/` leitet auf `https://<WLAN-IP>/`, Login-Seite | ✅ 👤 |
| S10 | Tasten 1–6, Ein/Aus, Lauter/Leiser, Ein/Aus setzt letzten Sender fort | ✅ 👤 🤖 (Log `station: Taste 1…6`) |
| S11 | Bluetooth und AUX | ✅ 👤 |
| S12 | LEDs mit `ledfix`: links orange (Standby gedimmt), rechts orange nur bei Radio, BT/AUX unverändert | ✅ 👤 |
| S13 | `ledfix`-Schutz vor Startschleifen (Neustart vor der Bestätigung → nächster Start ohne `ledfix`) | ✅ 🤖 (ungewollt ausgelöst, verhielt sich wie vorgesehen) |
| S14 | Neustarts per `reboot` (über 10×): Dienste, Mounts, `ledfix`, Presets | ✅ 🤖 |
| S15 | Ein/Aus direkt nach einer Ansage → zuletzt gespielter Sender (statt Stille) | ✅ 👤 🤖 (Log `station: Ansage vorbei, setze mit Taste 1 fort`) |
| S16 | Stromtrennung (Netzstecker) mit Vollinstallation | ✅ 👤 🤖 Dienste, Mounts, SSH nur USB, `ledfix` bestätigt, WLAN, Radioquelle bereit. Beobachtung: Nach dem Kaltstart leuchtete die BT-LED bis zum ersten Tastendruck (Ausgangszustand der LEDs, `Rhino` schaltet sie beim ersten Ereignis aus; `ledfix` fasst Bluetooth nicht an) |
| S17 | Notschalter per OTG-Stick mit `strev_aus` | ✅ 👤 🤖 Neustart binnen Sekunden, `Notschalter aktiv`, kein `strev`, keine Mounts, Override entfernt, SSH über USB (Stick beim Start erkannt). Rückweg `rm /mnt/nv/strev_aus; reboot` → alles wieder aktiv |
| S18 | WLAN anlegen über die Weboberfläche (über USB) | ✅ 👤 🤖 „Verbindung erfolgreich getestet“ nach 8 s, Oberfläche über USB durchgehend erreichbar, danach alle Firewall-Regeln vollständig. Entfernen über die Oberfläche nicht geprüft |
| S19 | Isolation | ✅ 🤖 auf dem Gerät gemessen (18 min mit Radio, Ansage, Tasten): einzige Verbindung nach außen zum Sender (443), `DROP`-Zähler 0, Sperrliste deckt alle 18 Cloud-Namen ab. DNS-Mitschnitt nicht möglich (Rechner nicht im selben WLAN) |
| S20 | Fernbedienung | ⏳ (keine vorhanden) |
| S21 | Beobachtung: Lauter + Leiser einmal erst beim zweiten Versuch erkannt | Ursache nicht mehr nachvollziehbar (Syslog-Puffer nach der Ansage überschrieben). Falls häufiger: Zeitfenster von 600 ms vergrößern |
