# Offene Punkte (Stand 26.10.2026, spätabends)

Reihenfolge der Display-Arbeiten nach Vorgabe des Nutzers: **1. Boot-Bildschirm ✅ → 2. Idle-Bildschirm → 3. Senderanzeige → 4. Bose-Texte ersetzen.**

## Display
| # | Aufgabe | Stand / Hinweise |
|---|---|---|
| D1 | **Idle-Bildschirm** (Standby): eigene Uhr bzw. eigenes Layout statt der Bose-Uhr | offen. Der Inhalt muss noch mit dem Nutzer abgestimmt werden. Technisch: Szene dauerhaft im Standby, endet beim Einschalten. Bose zeichnet im Standby alle paar 100 ms neu, der mmap-Wächter kostet ≈8 % CPU → für den Dauerbetrieb effizienter machen (z. B. nur in den Zeitfenstern nach Bose-Neuzeichnungen engmaschig prüfen). Bose schaltet das Panel im Standby nach einiger Zeit ab, ein Tastendruck weckt es. Klären, ob und wie wir das Panel eingeschaltet halten. Einbrennschutz (Inhalt regelmäßig ein paar Pixel verschieben) |
| D2 | **Senderanzeige beim Abspielen** gestalten | offen. Während der Wiedergabe zeichnet Bose den Now-Playing-Bildschirm, Szenen laufen derzeit nur im Standby |
| D3 | **Bose-Meldung ersetzen:** „Wählen Sie ein Preset oder erkunden Sie Musik in der SoundTouch® App“ (erscheint z. B. nach einem Preset-Fehler; die App gibt es nicht mehr) | offen |
| D4 | **Auslöser über Bose-Ereignisse** (WebSocket Port 8080: Preset gewählt, Quellenwechsel BT/AUX/AirPlay, Lautstärke, Ein/Aus, Netzwerkstatus, Fehler) | offen, Grundlage für D1–D3 |
| D5 | Matrix-Regen fein einstellen (Tempo, Dichte, Zeichen, Helligkeit) | optional. Abgenommener Stand: Tag `matrix-regen-v1` |
| D6 | Idee des Nutzers: Uhrzeit aus Matrix-Zeichen im Regen (wie Beispielbild) | nicht umgesetzt |
| D7 | Seite „Display“ in der Weboberfläche (Layouts/Effekte ohne SSH steuern) | Idee |
| D8 | Sitzungspasswort erneut anzeigen ohne Neustart, z. B. per Tastenkombination am Gerät | Idee (heute: Neustart oder `scripts/passwort-neu.sh` mit Stick) |

## Physische Tests (nur der Nutzer kann sie durchführen)
| # | Test | Stand |
|---|---|---|
| T1 | Hörprobe aller 6 Standard-Sender an Gerät und Fernbedienung (neue Adressen) | teilweise, Taste 1 zuletzt bestätigt |
| T2 | Bluetooth und AUX nach der Vollinstallation | offen (vorher ✅) |
| T3 | Netzstecker ziehen mit Vollinstallation → alles startet wieder, Boot-Bildschirm erscheint | ✅ mehrfach im Rahmen der Display-Arbeiten |
| T4 | Isolationsmitschnitt am Mac (`scripts/capture.sh`, braucht `sudo`) inkl. DNS-Anfragen | offen (Gerätemessung ✅: nur Sender + PTB, DROP-Zähler 0) |
| T5 | WLAN über die Weboberfläche nach dem letzten Fix (WLAN-Passwortfeld war kurz falsch verdrahtet) | erneut prüfen |

## Endzustand
| # | Aufgabe |
|---|---|
| E1 | Heim-WLAN in der Weboberfläche hinterlegen (das Hotspot-Profil „iPhone …“ ist gespeichert und lässt sich nicht einzeln löschen) oder das Gerät per Kabel an den Router hängen |
| E2 | LAN-Kabel vom Mac trennen, macOS-Internetfreigabe ausschalten, `scripts/ssh_config` auf die neue IP setzen |
| E3 | Wartungs-Stick abziehen (SSH und Telnet aus) und als Wartungs- bzw. Notschalter-Stick aufbewahren (`docs/USB-STICK.md`) |

## Repository / Doku
| # | Aufgabe |
|---|---|
| R1 | Git-Historie ist bereinigt (Force-Push). GitHub kann alte Commit-IDs noch eine Weile ausliefern → bei Bedarf den GitHub-Support kontaktieren oder das Repo neu anlegen, bevor es öffentlich wird |
| R2 | Drehbuch um einen Abschnitt „Display“ ergänzen (Boot-Bildschirm prüfen, `scripts/display.sh`, Regel max. 15–20 Bilder/s, nie per `write()` gegen Bose anschreiben) |
| R3 | Testprotokoll nach T1–T5 aktualisieren |
