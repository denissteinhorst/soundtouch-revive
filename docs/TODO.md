# Offene Punkte (Stand 27.10.2026)

Reihenfolge der Display-Arbeiten nach Vorgabe des Nutzers: **1. Boot-Bildschirm ✅ → 2. Idle-Bildschirm (zurückgestellt, Bose-Uhr) → 3. Senderanzeige (umgesetzt, Test durch Nutzer) → 4. Bose-Texte ersetzen.**

## Display
| # | Aufgabe | Stand / Hinweise |
|---|---|---|
| D1 | **Idle-Bildschirm** (Standby) | zurückgestellt: Im Standby zeigt wieder die Bose-Uhr. Die Matrix-Uhr liegt auf Branch `feature/matrix-uhr` (inkl. Versuch mit externem Wächter-Prozess). Für einen Neuanfang: `BoseHold` nutzen (Abschnitt 2 in `DISPLAY.md`), dann flackert nichts mehr |
| D2 | **Senderanzeige beim Abspielen** | umgesetzt (`DISPLAY.md`, Abschnitt 7), Abnahme durch den Nutzer offen: Tasten/Fernbedienung während der Anzeige, Scrollen, Lautstärke, längerer Betrieb (stundenlang angehaltener `ViewManagerTask`) |
| D3 | **Bose-Meldung ersetzen:** „Wählen Sie ein Preset oder erkunden Sie Musik in der SoundTouch® App“ (erscheint z. B. nach einem Preset-Fehler; die App gibt es nicht mehr) | offen |
| D4 | **Auslöser über Bose-Ereignisse** (WebSocket Port 8080: Preset gewählt, Quellenwechsel BT/AUX/AirPlay, Lautstärke, Ein/Aus, Netzwerkstatus, Fehler) | offen, Grundlage für D1–D3 |
| D5 | Matrix-Regen fein einstellen (Tempo, Dichte, Zeichen, Helligkeit) | optional. Abgenommener Stand: Tag `matrix-regen-v1` |
| D6 | Uhrzeit aus Matrix-Zeichen im Regen | auf Branch `feature/matrix-uhr` archiviert |
| D9 | Einblendungen, die Bose während einer Szene nicht mehr zeigt (z. B. „Preset gespeichert“), bei Bedarf selbst zeichnen | offen |
| D7 | Seite „Display“ in der Weboberfläche (Layouts/Effekte ohne SSH steuern) | Idee |
| D8 | Sitzungspasswort erneut anzeigen ohne Neustart, z. B. per Tastenkombination am Gerät | Idee (heute: Neustart oder `scripts/passwort-neu.sh` mit Stick) |

## Physische Tests (nur der Nutzer kann sie durchführen)
| # | Test | Stand |
|---|---|---|
| T1 | Hörprobe aller 6 Standard-Sender an Gerät und Fernbedienung (neue Adressen) | teilweise, Taste 1 zuletzt bestätigt |
| T2 | Bluetooth und AUX nach der Vollinstallation | offen (vorher ✅) |
| T3 | Netzstecker ziehen mit Vollinstallation → alles startet wieder, Boot-Bildschirm erscheint | ✅ mehrfach im Rahmen der Display-Arbeiten |
| T4 | Isolationsmitschnitt am Mac (`scripts/capture.sh`, braucht `sudo`) inkl. DNS-Anfragen | offen (Gerätemessung ✅: nur Sender + PTB, DROP-Zähler 0) |
| T5 | WLAN über die Weboberfläche (Anlegen bei gestecktem LAN, Entfernen gesammelt mit Neustart) | ✅ 27.10.2026, siehe Testprotokoll |

## Endzustand
| # | Aufgabe |
|---|---|
| E1 | Heim-WLAN in der Weboberfläche hinterlegen (nicht mehr benötigte Profile lassen sich dort entfernen) oder das Gerät per Kabel an den Router hängen |
| E2 | LAN-Kabel vom Mac trennen, macOS-Internetfreigabe ausschalten, `scripts/ssh_config` auf die neue IP setzen |
| E3 | Wartungs-Stick abziehen (SSH und Telnet aus) und als Wartungs- bzw. Notschalter-Stick aufbewahren (`docs/USB-STICK.md`) |

## Repository / Doku
| # | Aufgabe |
|---|---|
| R1 | Git-Historie ist bereinigt (Force-Push). GitHub kann alte Commit-IDs noch eine Weile ausliefern → bei Bedarf den GitHub-Support kontaktieren oder das Repo neu anlegen, bevor es öffentlich wird |
| R2 | Drehbuch um einen Abschnitt „Display“ ergänzen (Boot-Bildschirm prüfen, `scripts/display.sh`), Verweis auf [`DISPLAY.md`](DISPLAY.md) |
| R3 | Testprotokoll nach T1, T2 und T4 aktualisieren (T5 ✅ eingetragen) |

## SoundTouch 10 (Stand 05.12.2026)
| # | Aufgabe | Stand / Hinweise |
|---|---|---|
| S10-1 | Stromtrennung mit Vollinstallation testen | ✅ 05.12.2026 |
| S10-2 | Notschalter per OTG-Stick mit `strev_aus` testen | ✅ 05.12.2026 |
| S10-3 | WLAN-Test über die Weboberfläche (ohne `eth0`, über USB) | ✅ Anlegen; Entfernen über die Oberfläche offen |
| S10-4 | Isolation | ✅ auf dem Gerät (Verbindungen, DROP-Zähler); DNS-Mitschnitt offen |
| S10-5 | Ein/Aus direkt nach einer Ansage am Gerät nachprüfen | ✅ |
| S10-6 | Mac als Rechner für den ST10 (USB-Netz CDC-ECM/RNDIS) | ungetestet |
| S10-7 | LED-Farben (weiß ist hardwareseitig kaum sichtbar, daher orange) bei Bedarf anders belegen, Werkzeug: `/var/volatile/strev/ledfix.conf` | Idee |
| S10-8 | Lauter + Leiser wurde einmal erst beim zweiten Versuch erkannt | beobachten; ggf. Zeitfenster vergrößern |
| S10-9 | BT-LED nach Kaltstart an bis zum ersten Tastendruck | beobachten (vermutlich Bose-Ausgangszustand) |
