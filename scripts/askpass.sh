#!/bin/sh
# SSH_ASKPASS-Helfer: liefert das Gerätepasswort aus einer Datei außerhalb des Repos.
# Nutzung (z. B. für einen LLM-Assistenten, der nach dem Setzen des Passworts weiter per SSH arbeitet):
#   printf '%s' 'XXXXX-XXXX-XXXXX' > ~/.soundtouch-pw && chmod 600 ~/.soundtouch-pw
#   export SSH_ASKPASS="$PWD/scripts/askpass.sh" SSH_ASKPASS_REQUIRE=force
# Optional anderer Pfad: STREV_PW_FILE=/pfad/zur/datei
# Immer mit Zeilenumbruch ausgeben: Eine leere Ausgabe wertet ssh als Abbruch (leeres Passwort braucht "\n").
printf '%s\n' "$(cat "${STREV_PW_FILE:-$HOME/.soundtouch-pw}" 2>/dev/null)"
