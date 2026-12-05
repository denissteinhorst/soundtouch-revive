# soundtouch-revive – notes for AI agents (AGENTS.md, same content as CLAUDE.md)

This repo is a **playbook** for keeping a Bose SoundTouch (20 or 10) running locally after the end of the Bose cloud. There is no script that converts the device at the push of a button. You guide the user through the procedure step by step.

**If the user wants to revive or convert a device (or it is unclear what they want): first read [`START-HERE.md`](START-HERE.md) and ask which device it is.** Then only use the matching playbook:
- SoundTouch 20: [`docs/DREHBUCH-ST20.md`](docs/DREHBUCH-ST20.md)
- SoundTouch 10: [`docs/DREHBUCH-ST10.md`](docs/DREHBUCH-ST10.md)

For questions about the project: [`README.md`](README.md) (requirements, features, disclaimer), technical details in [`docs/ARCHITEKTUR.md`](docs/ARCHITEKTUR.md) and [`research/`](research/). These documents are in German.

Always: talk to the user in the user's language. Never send commands to port 17000 (TAP console), never write to the device's root file system, always make a verified backup before any installation.
