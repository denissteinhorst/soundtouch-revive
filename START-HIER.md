# Start hier

Dieses Repo ist ein **Drehbuch**: Ein KI-Agent (z. B. Claude Code) oder ein Mensch arbeitet es Schritt für Schritt ab, um einen Bose SoundTouch nach dem Ende der Bose-Cloud wieder voll nutzbar zu machen. Es gibt kein Skript, das das Gerät auf Knopfdruck umbaut. Was es kann und was du brauchst: [`README.md`](README.md).

## Für den KI-Agenten (verbindlich)

1. **Zuerst fragen, welches Gerät umgebaut werden soll**, mit genau diesen Antwortmöglichkeiten:
   1. **SoundTouch 20** (Display, LAN-Buchse, USB-A-Buchse)
   2. **SoundTouch 10** (kein Display, keine LAN-Buchse, nur Micro-USB „Service“)
   3. **anderes Modell** (SoundTouch 30/300 o. Ä.)

   Ist der Nutzer unsicher: Das ST10 ist der kleine Lautsprecher ohne Display mit nur einer Micro-USB-Buchse hinten.
2. **Nur die Dateien zum gewählten Gerät lesen** und danach arbeiten:

   | Gerät | Drehbuch (Ablauf) | zusätzlich bei Bedarf |
   |---|---|---|
   | SoundTouch 20 | [`docs/DREHBUCH-ST20.md`](docs/DREHBUCH-ST20.md) | [`docs/USB-STICK.md`](docs/USB-STICK.md), [`docs/RESTORE.md`](docs/RESTORE.md), [`docs/DISPLAY.md`](docs/DISPLAY.md) |
   | SoundTouch 10 | [`docs/DREHBUCH-ST10.md`](docs/DREHBUCH-ST10.md) | [`docs/USB-STICK.md`](docs/USB-STICK.md), [`docs/RESTORE.md`](docs/RESTORE.md), [`research/05-soundtouch10.md`](research/05-soundtouch10.md) |
   | anderes Modell | [`docs/DREHBUCH-ST20.md`](docs/DREHBUCH-ST20.md), Abschnitt 12 (Modellhinweise) | ungetestet: dem Nutzer das vorher klar sagen |

3. **Vor dem ersten Befehl** dem Nutzer in wenigen Zeilen sagen, was er bereitlegen muss (Abschnitt „Voraussetzungen“ im jeweiligen Drehbuch), und auf den Haftungsausschluss in der [`README.md`](README.md#haftungsausschluss) hinweisen.
4. Ab dann gelten die Regeln in Abschnitt 0 des gewählten Drehbuchs: Deutsch, ein Handgriff pro Nachricht, erst prüfen, dann weiter, hartes Backup-Gate, nie Port 17000, nie das Root-Dateisystem beschreiben.

## Für Menschen
Das Drehbuch zu deinem Gerät (Tabelle oben) von oben nach unten abarbeiten. Jeder Schritt sagt, was du siehst, wenn er geklappt hat, und was zu tun ist, wenn nicht.

## Weiterentwicklung (nicht Teil des Umbaus)
Aufbau und Sicherheitskonzept: [`docs/ARCHITEKTUR.md`](docs/ARCHITEKTUR.md) · offene Punkte: [`docs/TODO.md`](docs/TODO.md) · Testprotokolle: [`docs/TESTPROTOKOLL.md`](docs/TESTPROTOKOLL.md) · Screenshots neu erzeugen: `scripts/screenshots.sh`.
