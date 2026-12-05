# soundtouch-revive

Brings the **6 preset buttons** of a Bose SoundTouch back to life after Bose shut down its cloud on 2026-05-06. Everything runs locally on the speaker, without Bose servers and without the Bose app.

## What this repo is (and what it isn't)

**This repo is a playbook for an AI agent** (tested with [Claude Code](https://claude.com/claude-code)). The agent reads the playbook, runs the commands on your computer, checks every result and walks you through the physical steps on the device: plugging in a USB stick, swapping cables, pressing buttons, typing something into the browser.

**There is no "magic script" that patches the speaker at the push of a button.** The conversion is a guided procedure with a backup, checkpoints and a way back. The scripts in `scripts/` are building blocks that the agent uses step by step according to the playbook. A person with some Linux/macOS experience can just as well work through the playbook on their own.

| Device | Playbook | Status |
|---|---|---|
| **SoundTouch 20** (series I/II, with display and LAN port) | [`docs/DREHBUCH-ST20.md`](docs/DREHBUCH-ST20.md) | fully tested (firmware 27.0.1, macOS) |
| **SoundTouch 10** (no display, no LAN, Micro-USB "Service" port) | [`docs/DREHBUCH-ST10.md`](docs/DREHBUCH-ST10.md) | tested (firmware 27.0.1, Linux) |
| SoundTouch 30/300 | like the ST20, notes in section 12 of the ST20 playbook | untested |

> **Language:** The playbooks and most documents in `docs/` are written in **German**, and so are the web interface and the voice announcement. The AI agent reads them for you and can talk to you in your own language.

### Getting started
1. Clone the repo and open the folder in Claude Code (desktop app or terminal).
2. Tell the agent: *"I'd like to revive my SoundTouch."* Claude Code automatically reads [`CLAUDE.md`](CLAUDE.md) when the folder is opened (other agents read [`AGENTS.md`](AGENTS.md)) and is sent to the entry point **[`START-HERE.md`](START-HERE.md)**. The agent then asks whether you have a SoundTouch 20 or 10 and only reads the matching playbook.
3. Follow the instructions. After each physical step the agent asks what you see and only then continues. Plan for 1–3 hours.

Questions about the project? Point your AI agent at this repo and ask it, the answers are in the documents.

## What it looks like
The web interface is **the same on the SoundTouch 20 and the SoundTouch 10**. The screenshots use made-up sample data (created with `scripts/screenshots.sh`, no device needed).

### Login
| Desktop | Mobile |
|---|---|
| ![Login on desktop](docs/screenshots/anmelden.png) | ![Login on mobile](docs/screenshots/anmelden-handy.png) |

### Stations and network
| Desktop | Mobile |
|---|---|
| ![Stations and network on desktop](docs/screenshots/einstellungen.png) | ![Stations and network on mobile](docs/screenshots/einstellungen-handy.png) |

The only difference: on the SoundTouch 10 there is no LAN entry, and the hints refer to the USB cable instead of LAN ([screenshot](docs/screenshots/st10-einstellungen.png)).

## What you need

### For both models
- **Computer:** Linux or macOS. Windows is **untested** (the scripts are Bash scripts, so WSL is more likely to work; the USB stick can be prepared with `diskpart`, see [`docs/USB-STICK.md`](docs/USB-STICK.md)).
- **AI agent:** [Claude Code](https://claude.com/claude-code) (desktop app or terminal) with a **Claude subscription** (Pro or Max) or API access. Other agents with terminal access should work but are untested.
- **An empty USB stick** (1–256 GB, all data on it will be lost). The only thing that goes on it is an **empty file named `remote_services`**. `scripts/prepare-usb-stick.sh` creates it (macOS), or a few commands from [`docs/USB-STICK.md`](docs/USB-STICK.md) (Linux/Windows). For the emergency off switch, an additional empty file `strev_aus`. There are no other files for the stick, not in the repo either.
- **Software on the computer:** `git`, `bash`, `ssh`/`scp`, `curl`, `python3`, `xmllint`, `openssl`, `shasum` and **Go ≥ 1.27** (macOS: `brew install go`; Linux without root: tarball from go.dev into `~/.local/go`). The agent checks this at the start.
- **Root rights** on the computer only for preparing the stick (and possibly for installing packages).
- **Internet radio addresses** of your stations (direct MP3/AAC streams). Six sample stations are preset.

### Additionally for the SoundTouch 20 (or 30/300)
- **LAN cable** and a computer with an **Ethernet port** (built in or a USB Ethernet adapter). Alternative: connect the speaker to your home router.
- macOS: `brew install nmap mtools`.

### Additionally for the SoundTouch 10
- **Micro-USB data cable** from the computer (USB-A or USB-C) to the **"Service"** port on the speaker. Important: a data cable, not a charge-only cable. Setup and maintenance run over it, and the speaker always has the address `203.0.113.1` there.
- **OTG adapter** (Micro-USB plug → USB-A socket) to plug the stick into the same port once.
- A **Wi-Fi network** (2.4 or 5 GHz, WPA/WPA2) for normal operation. The computer does **not** need to reach the speaker there, maintenance runs over the USB cable.
- Only if you change the source code for the LEDs or the voice announcement: `gcc-arm-linux-gnueabihf` or `python3-venv` (the built files are in the repo).

## What you get
- The buttons on the speaker and on the remote each play an internet radio station of your choice. ST20: the station name is shown on the display.
- A small **HTTPS web interface** (German, password protected) to change the stations and set up Wi-Fi.
- **Fully isolated:** The speaker no longer connects anywhere except to the selected radio station and the time servers of the PTB (German national metrology institute). It no longer contacts Bose servers.
- Bluetooth, AUX, AirPlay (local) and the remote work as before. Spotify Connect and Alexa need internet services and are therefore disabled.
- **ST10 without a display:** Volume up + volume down in standby **reads out the address and the password** (German voice announcement). The LEDs show: left orange = connected to Wi-Fi (dimmed in standby), right orange = radio is playing.
- The firmware's root file system is **not modified**. Everything lives on the writable partition `/mnt/nv` and can be switched off instantly with the emergency off stick.

## What is changed and why
| Change | Purpose |
|---|---|
| `/mnt/nv/rc.local` | The firmware's official autostart hook (called by `/etc/init.d/shelby_local`) |
| `/mnt/nv/OverrideSdkPrivateCfg.xml` | Redirects the cloud addresses (BMX, marge, stats, updates) to the local service |
| `/mnt/nv/strev/` | The `strev` program, scripts, configuration, certificate, password hash |
| Bind mounts over `/etc/hosts`, `/etc/ntpservers.txt`, `/etc/init.d/Firewalls/update_iptables` | Block cloud host names, PTB time servers, keep our own firewall rules (at runtime only, root FS unchanged) |
| iptables chain OUTPUT/STREV_OUT | Outgoing traffic is limited to what radio playback needs |
| ST10 only: `sshd` permanently on, ports 22/23 only via `usb0` | Maintenance access over the USB cable (stick and cable share one port) |
| ST10 only: NAT rule port 80 → 8088 on `wlan0` | `http://<IP>/` from Wi-Fi opens the web interface instead of Bose's Wi-Fi setup page |
| ST10 only: bind mount over `/opt/Bose/Rhino` (start script with `ledfix`) | Visible LEDs (Bose's white LEDs on the left and right are barely visible), with protection against boot loops |

Open items: [`docs/TODO.md`](docs/TODO.md) · Details: [`docs/ARCHITEKTUR.md`](docs/ARCHITEKTUR.md) · Stations and tests: [`docs/STREAMS.md`](docs/STREAMS.md) · Test log: [`docs/TESTPROTOKOLL.md`](docs/TESTPROTOKOLL.md) · ST10 findings: [`research/05-soundtouch10.md`](research/05-soundtouch10.md)

## Installation (SoundTouch 20 in short)
The [playbook](docs/DREHBUCH-ST20.md) has the full procedure with all checkpoints. The SoundTouch 10 is covered by [`docs/DREHBUCH-ST10.md`](docs/DREHBUCH-ST10.md).
1. Prepare the maintenance stick: `sudo bash scripts/prepare-usb-stick.sh diskN` (MBR, FAT32, boot flag, empty file `remote_services`).
2. Plug the stick into the SoundTouch's USB-A port, connect the LAN cable to the Mac, turn on macOS Internet Sharing, power-cycle the speaker.
3. Find the IP and enter it in `scripts/ssh_config` (`HostName`). Check with `ssh -F scripts/ssh_config soundtouch id`.
4. Backup: `scripts/backup.sh` (before every change, with checksums).
5. Install: `scripts/install.sh`. After the reboot the **boot screen** is shown on the display for 30 s: the address `https://<IP>` and the **session password** `NNNN-NNNN`. Missed it? In standby press **volume up + volume down at the same time**, and it is shown again (same password).
6. Open the address in a browser, accept the certificate warning (compare the fingerprint: `ssh … /mnt/nv/strev/bin/strev fingerprint`) and enter the session password into the 8 digit fields.

**Reinstalling after a factory reset:** plug in the maintenance stick, then steps 3 and 5.

All scripts address the SoundTouch 20 by default (`soundtouch` in `scripts/ssh_config`). For the SoundTouch 10: `STREV_HOST=soundtouch10 scripts/<script>.sh`.

## Using the web interface
- **Stations:** For each button, enter a name (display, max. 32 characters) and a stream URL (http/https, MP3/AAC) and click **Save**. The new assignment works immediately on the speaker and the remote. **Test** checks a URL from the speaker (format, bit rate, TLS, redirects) without saving.
- **Wi-Fi:** **Search Wi-Fi** lists the networks in range. Choose a network, enter the password, click **Connect & test**. The test takes about 1–2 minutes. ST20: because the firmware does not store profiles while LAN is plugged in, LAN is switched off during the test; the page shows a waiting dialog and reloads once the speaker responds again. The network is only saved if the test succeeds. **LAN always takes priority**: without a cable the speaker connects to a saved Wi-Fi network. ST10: the interface stays reachable over the USB cable during the test.
- **Saved Wi-Fi networks** are listed by name. **Remove** or **Remove all** only marks them (can be undone). The changes are applied together via the bar at the bottom with **Apply & restart**. Changed stations are saved along with them, then the speaker restarts once.
- **Session:** The login is valid for the browser tab you logged in from. Reloading (F5) and navigating keep it; closing the tab or window logs you out (a new tab requires a new login). While the tab is open, a heartbeat keeps the session alive (at most 8 h). **Log out** ends it immediately.
- All forms use Post/Redirect/Get: F5 does not resubmit anything. Browsers don't offer to save passwords (digit fields or a masked text field instead of `type=password`).

## Login: session password
- On **every start** the speaker generates a new random 8-digit password (`NNNN-NNNN`). It is valid until the next restart. There are no permanent passwords.
- **ST20:** After a start, the password is shown on the display for 30 s (zeros with a slash), together with the address of the web interface. Missed it? In standby briefly press **volume up + volume down at the same time**: the boot screen appears again with the same password.
- **ST10:** In standby press **volume up + volume down at the same time**: the speaker reads out the address and password slowly and twice (just under a minute) and then returns to standby. This only works once the speaker is on Wi-Fi. Over the USB cable, the interface is always available at `https://203.0.113.1`.
- Login page: 8 digit fields. The cursor starts in the first field, each digit jumps to the next, backspace deletes backwards, pasting 8 digits fills all fields.
- Alternatively restart the speaker (unplug it) or run `scripts/passwort-neu.sh` (ST20 with maintenance stick: new password on the display; ST10 via USB: read out loud).
- Only a PBKDF2 hash is stored, the plain text exists in memory only. Brute-force protection: 5 failed attempts per IP → 5 min lockout (doubling up to 1 h), globally 20 in 15 min → 5 min.

## Display (SoundTouch 20)
The display (128 × 100 OLED) can show custom content (`scripts/display.sh text|layout|png|snapshot|clear`). The boot screen is the first use, an idle screen and a station display follow. How the display overrides work: [`docs/DISPLAY.md`](docs/DISPLAY.md).

## Maintenance via SSH
- **ST20:** SSH is **only available while the maintenance stick is plugged in** and **without a password** (deliberate decision: physical access with the stick means full access anyway). Only from the local network, never from the internet. Without the stick, only HTTPS is open on the home network.
- **ST10:** SSH runs permanently, but is **only reachable over the USB cable** (`ssh -F scripts/ssh_config soundtouch10`, no password). Ports 22 and 23 are blocked from Wi-Fi. Same reasoning as for the ST20: whoever can plug in the cable has physical access anyway.
- Telnet is always terminated immediately. Preparing the stick: [`docs/USB-STICK.md`](docs/USB-STICK.md).
- `scripts/status.sh` shows the current state (processes, memory, firewall, mounts, presets, logs).

## Rollback / restore
| Level | When | How |
|---|---|---|
| 1 Uninstall | normal case | `scripts/uninstall.sh --dry-run`, then `scripts/uninstall.sh` |
| 2 Emergency off switch | no password, speaker misbehaves | Additionally put an empty file `strev_aus` on the maintenance stick and plug it in (also while running; ST10 via the OTG adapter). The speaker restarts within ≤5 s and runs in its original state. To undo: `rm /mnt/nv/strev_aus /media/sda1/strev_aus; reboot` |
| 3 Restore `/mnt/nv` | Bose settings damaged | `scripts/restore-nv.sh --dry-run`, then without `--dry-run`. Only uses backups with the device ID of the connected speaker |
| 4 Factory reset | last resort | Hold button 1 + volume down while plugging in. Reinstall afterwards if needed |

In detail: [`docs/RESTORE.md`](docs/RESTORE.md), backup: [`docs/BACKUP.md`](docs/BACKUP.md).

## Known limitations and risks
- **Browser warning:** The certificate is self-signed, accept it once on first access. It never expires.
- **Login takes 1–5 s** (PBKDF2 on a 600 MHz ARM, intentional).
- **ST20, session password only visible for 30 s:** missed it → in standby press volume up + volume down at the same time.
- **ST20, display:** Custom screens are only visible as long as Bose doesn't switch off the panel in standby. While a custom screen is shown, `core` uses about 8 % CPU.
- **ST10, announcement:** needs Wi-Fi (without a network the firmware doesn't load the local radio service). Connect to Wi-Fi first via Bose's setup page `http://203.0.113.1/`, see the ST10 playbook.
- **ST10, LEDs:** Bose's white LEDs on the left and right are barely visible on the device, so `ledfix` uses orange. Can be disabled with `touch /mnt/nv/strev/etc/ledfix-aus`.
- **Wi-Fi:** WPA/WPA2 (ST20: 2.4 GHz only, ST10: also 5 GHz). ST20: during the test the speaker is unreachable via LAN for about a minute, and playback stops. Removing saved networks requires a restart (the firmware only reads the profiles at start-up).
- **Streams:** no HLS, no pure SHOUTcast v1 servers.
- **Long-pressing** a preset button stores the current station on that button. After the next restart or save, the assignment from the web interface applies again.
- **Spotify Connect and Alexa** are off because of the isolation.
- **Telnet** is started by the firmware while the stick is plugged in; the watchdog stops it within 30 s. Unplug the stick after maintenance.
- **Factory reset:** whether it deletes `/mnt/nv/strev` has not been tested. You can always reinstall.
- **Firmware updates** no longer exist after the cloud shutdown anyway. The isolation blocks them as well.
- Tested on a **SoundTouch 20** and a **SoundTouch 10** (both firmware 27.0.1). The SoundTouch 30/300 are built very similarly, but untested.

## Project structure
```
START-HERE.md  entry point (choose your device); CLAUDE.md/AGENTS.md send AI agents there
src/        Go source code (strev, strev-demo for screenshots) and device files (src/device, ST10: src/device/ledfix)
scripts/    prepare-usb-stick, backup, build, install, uninstall, restore-nv, passwort-neu, status, display, test-web, capture, askpass, sprachschnipsel, screenshots
docs/       playbooks (ST20, ST10), screenshots, architecture, backup, restore, streams, test log, plan (German)
research/   research, device analysis, feasibility test, SoundTouch 10 findings (German)
backup/     device backups (not in Git)
```

## Disclaimer
- **No affiliation with Bose.** This is a private, independent project. It is not affiliated with, endorsed or reviewed by Bose Corporation. "Bose" and "SoundTouch" are trademarks of their respective owners and are used here only to identify the devices.
- **No Bose software in this repo.** The repo contains no firmware, programs or keys from Bose. The firmware on the device is neither modified nor redistributed. soundtouch-revive places its own files on the writable partition of your own device and uses access mechanisms the firmware itself provides. Its sole purpose is to keep using your own device privately after the cloud services ended. It is not intended to infringe anyone's rights or to harm anyone.
- **Use at your own risk.** If you apply the playbook, you are responsible for your device. Modifying it can render the device unusable, affect warranty or guarantee claims against third parties and change data on the device. That is why the playbook requires a complete backup and a way back before any change.
- **No warranty, no liability.** The content was written to the best of my knowledge and tested on one SoundTouch 20 and one SoundTouch 10 (firmware 27.0.1). There is no guarantee that it is free of errors, works with other devices or firmware versions, or that a converted device will keep working in the long run. Liability for damage, data loss or defects is excluded to the extent permitted by law (liability for intent, gross negligence and injury to life, body or health remains unaffected).
- **AI agents don't always behave the same.** The playbooks were written and run through with Claude Code and the models Claude Opus 5.5 and Sonnet 5.5 (as of 12/2026). Other or later models may interpret steps differently. Read what the agent proposes before you confirm anything.

## License
[0BSD](LICENSE) (Zero-Clause BSD): do whatever you want with it, no attribution required. The voice clips in `src/internal/announce/clips` were generated with the Piper voice "Thorsten", which is released as CC0.

## Why this project exists
I paid €349 for the SoundTouch 20 and €99 for the SoundTouch 10. Technically both work perfectly, but after Bose shut down its servers in May 2026 and shipped its last update, the preset buttons and the app were no longer usable. I found that a shame for devices in this price range.

If the manufacturer no longer supports a device, I'll take care of it myself. With this repo I keep using both devices privately, without depending on third-party servers or services. They have been running almost daily for many weeks now, without errors or outages so far (as of 12/2026). The software is deliberately small: little memory and CPU time, no connections except to the selected radio stations and the PTB time servers, and nothing it isn't supposed to do.

Whether you do something like this with your own device is up to you.
