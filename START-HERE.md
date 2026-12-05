# Start here

This repo is a **playbook**: an AI agent (e.g. Claude Code) or a person works through it step by step to make a Bose SoundTouch fully usable again after the end of the Bose cloud. There is no script that converts the device at the push of a button. What it does and what you need: [`README.md`](README.md).

The playbooks are written in **German**. Agents: read them as they are and talk to the user in the user's language.

## For the AI agent (mandatory)

1. **First ask which device should be revived**, with exactly these options:
   1. **SoundTouch 20** (display, LAN port, USB-A port)
   2. **SoundTouch 10** (no display, no LAN port, only a Micro-USB "Service" port)
   3. **another model** (SoundTouch 30/300 or similar)

   If the user is unsure: the ST10 is the small speaker without a display and with a single Micro-USB port at the back.
2. **Only read the files for the chosen device** and follow them:

   | Device | Playbook (procedure) | additionally if needed |
   |---|---|---|
   | SoundTouch 20 | [`docs/DREHBUCH-ST20.md`](docs/DREHBUCH-ST20.md) | [`docs/USB-STICK.md`](docs/USB-STICK.md), [`docs/RESTORE.md`](docs/RESTORE.md), [`docs/DISPLAY.md`](docs/DISPLAY.md) |
   | SoundTouch 10 | [`docs/DREHBUCH-ST10.md`](docs/DREHBUCH-ST10.md) | [`docs/USB-STICK.md`](docs/USB-STICK.md), [`docs/RESTORE.md`](docs/RESTORE.md), [`research/05-soundtouch10.md`](research/05-soundtouch10.md) |
   | another model | [`docs/DREHBUCH-ST20.md`](docs/DREHBUCH-ST20.md), section 12 (model notes) | untested: tell the user clearly before starting |

3. **Before the first command**, tell the user in a few lines what to have ready (section "Voraussetzungen" in the playbook) and point out the disclaimer in the [`README.md`](README.md#disclaimer).
4. From then on, the rules in section 0 of the chosen playbook apply: one physical step per message, check before continuing, a verified backup before any installation, never use port 17000, never write to the device's root file system. Where the playbook says to speak German, use the user's language instead.

## For people
Work through the playbook for your device (table above) from top to bottom. Every step says what you should see if it worked and what to do if it didn't.

## Development (not part of the conversion)
Architecture and security concept: [`docs/ARCHITEKTUR.md`](docs/ARCHITEKTUR.md) · open items: [`docs/TODO.md`](docs/TODO.md) · test logs: [`docs/TESTPROTOKOLL.md`](docs/TESTPROTOKOLL.md) · regenerate screenshots: `scripts/screenshots.sh`.
