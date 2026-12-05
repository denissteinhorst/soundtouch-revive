#!/bin/bash
: "${STREV_HOST:=soundtouch}"   # Gerät aus scripts/ssh_config: soundtouch (ST20, LAN) oder soundtouch10 (ST10, USB)
# Sicherheitstests gegen die Weboberfläche auf dem Gerät.
# Aufruf: scripts/test-web.sh [--lockout]   (Passwort aus $STREV_PW oder ~/.soundtouch-pw bzw. $STREV_PW_FILE)
#   --lockout  testet zusätzlich die Sperre nach 5 Fehlversuchen (sperrt diesen Rechner danach 5 min!)
set -uo pipefail
cd "$(dirname "$0")/.."
HOST=$(ssh -G -F scripts/ssh_config "$STREV_HOST" | awk '$1=="hostname"{print $2}')
U="https://$HOST"
PW="${STREV_PW:-$(cat "${STREV_PW_FILE:-$HOME/.soundtouch-pw}" 2>/dev/null)}"
[[ -n "$PW" ]] || { echo "FEHLER: Passwort fehlt (STREV_PW oder ~/.soundtouch-pw)"; exit 1; }
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
pass=0; fail=0
ok()  { echo "  OK    $*"; pass=$((pass+1)); }
bad() { echo "  FEHLER $*"; fail=$((fail+1)); }
check() { if eval "$2"; then ok "$1"; else bad "$1"; fi; }

echo "== TLS"
check "TLS 1.0 abgelehnt" "! curl -sk -m 5 --tlsv1.0 --tls-max 1.0 -o /dev/null $U/login"
check "TLS 1.1 abgelehnt" "! curl -sk -m 5 --tlsv1.1 --tls-max 1.1 -o /dev/null $U/login"
check "TLS 1.2 möglich"  "curl -sk -m 5 --tlsv1.2 --tls-max 1.2 -o /dev/null $U/login"
check "TLS 1.3 möglich"  "echo | openssl s_client -tls1_3 -connect $HOST:443 2>/dev/null | grep -q 'Protocol *: *TLSv1.3'"
check "kein HTTP auf Port 80 von strev (Bose PtsServer)" "! curl -s -m 5 http://$HOST/login | grep -q Anmelden"
NA=$(echo | openssl s_client -connect "$HOST:443" 2>/dev/null | openssl x509 -noout -enddate 2>/dev/null)
check "Zertifikat läuft nie ab ($NA)" "[[ '$NA' == *9999* ]]"

echo "== Header"
curl -skI "$U/login" > "$T/h"
for h in "content-security-policy: default-src 'none'" "x-frame-options: DENY" "x-content-type-options: nosniff" "referrer-policy: same-origin" "cache-control: no-store"; do
  check "Header $h" "grep -qi \"^$h\" $T/h"
done
check "nur externes Skript, kein Inline-JS" "[[ \$(curl -sk $U/login | grep -ci '<script') == 1 ]] && curl -sk $U/login | grep -q '<script src=\"/static/login.js\"></script>'"
check "CSP script-src 'self'" "grep -qi \"script-src 'self'\" $T/h"

echo "== Zugriff ohne Anmeldung"
check "/presets → Login" "[[ \$(curl -sk -o /dev/null -w '%{http_code} %{redirect_url}' $U/presets) == '303 $U/login' ]]"
check "POST /presets ohne Sitzung → 403" "[[ \$(curl -sk -o /dev/null -w '%{http_code}' -X POST -d x=1 $U/presets) == 403 ]]"
check "Pfad-Traversal liefert keine Datei" "! curl -skL --path-as-is $U/../../etc/passwd | grep -q root: && ! curl -skL --path-as-is $U/static/../../../../etc/passwd | grep -q root:"
check "/static/../templates nicht lesbar" "! curl -sk --path-as-is $U/static/../templates/login.html | grep -q '{{'"

echo "== Login"
curl -sk -c "$T/c" "$U/login" > "$T/l"
CSRF=$(grep -o 'name="csrf" value="[^"]*"' "$T/l" | sed 's/.*value="//; s/"$//')
check "Login ohne CSRF → 303 ohne Sitzung" "[[ \$(curl -sk -b $T/c -c $T/c0 -o /dev/null -w '%{http_code}' --data-urlencode password=$PW $U/login) == 303 ]] && ! grep -q strev_sid $T/c0"
curl -sk -c "$T/c" "$U/login" > "$T/l"; CSRF=$(grep -o 'name="csrf" value="[^"]*"' "$T/l" | sed 's/.*value="//; s/"$//')
CODE=$(curl -sk -b "$T/c" -c "$T/c" -o /dev/null -w '%{http_code}' --data-urlencode "csrf=$CSRF" --data-urlencode "password=$PW" "$U/login")
check "Login mit Passwort → 303" "[[ $CODE == 303 ]]"
check "Session-Cookie HttpOnly+Secure+SameSite=Strict" "grep -q '#HttpOnly_$HOST.*TRUE.*__Host-strev_sid' $T/c"
P=$(curl -sk -b "$T/c" "$U/presets")
SC=$(echo "$P" | grep -o 'name="csrf" value="[^"]*"' | head -1 | sed 's/.*value="//; s/"$//')
check "Presets-Seite nach Login" "echo \"\$P\" | grep -q 'Taste 6'"

form() { # baut ein gültiges Formular aus der aktuellen Seite, ersetzt optional ein Feld
  local f=(--data-urlencode "csrf=$1")
  for i in 1 2 3 4 5 6; do
    local n u
    n=$(echo "$P" | grep -o "name=\"name$i\" value=\"[^\"]*\"" | sed 's/.*value="//; s/"$//' | python3 -c 'import html,sys; print(html.unescape(sys.stdin.read().strip()))')
    u=$(echo "$P" | grep -o "name=\"url$i\" value=\"[^\"]*\"" | sed 's/.*value="//; s/"$//' | python3 -c 'import html,sys; print(html.unescape(sys.stdin.read().strip()))')
    [[ "name$i" == "$2" ]] && n="$3"; [[ "url$i" == "$2" ]] && u="$3"
    f+=(--data-urlencode "name$i=$n" --data-urlencode "url$i=$u")
  done
  printf '%s\0' "${f[@]}"
}
post() { local args=(); while IFS= read -r -d '' a; do args+=("$a"); done < <(form "$1" "$2" "$3"); curl -sk -b "$T/c" -o "$T/r" -w '%{http_code}' "${@:4}" "${args[@]}" "$U/presets"; }

echo "== CSRF / Origin"
check "POST mit falschem CSRF → 403" "[[ \$(post falsch x x) == 403 ]]"
check "POST mit Origin https://evil.example → 403" "[[ \$(post $SC x x -H 'Origin: https://evil.example') == 403 ]]"
check "POST mit Origin null → 403" "[[ \$(post $SC x x -H 'Origin: null') == 403 ]]"

echo "== Bösartige Eingaben (dürfen nichts ändern)"
BEFORE=$(curl -s "http://$HOST:8090/presets" | md5)
while IFS= read -r payload; do
  for field in name3 url3; do
    # Als Name ist Text aus erlaubten Zeichen harmlos (escaped, nie als URL benutzt) und wird gespeichert
    if [[ $field == name3 ]] && LC_ALL=en_US.UTF-8 grep -qxE "[A-Za-z0-9ÄÖÜäöüß .,:!?&'()+/-]+" <<<"$payload" && [[ "$payload" != *"  "* ]]; then continue; fi
    c=$(post "$SC" "$field" "$payload" -H "Origin: $U")
    curl -sk -b "$T/c" -o "$T/r" "$U/presets" # Post/Redirect/Get: Fehler stehen auf der Folgeseite
    if [[ $c == 303 ]] && grep -q 'markierten Felder' "$T/r" && ! grep -q '<script>alert\|<svg onload' "$T/r"; then ok "$field=$(printf %q "$payload" | cut -c1-40) → abgelehnt"; else bad "$field=$(printf %q "$payload" | cut -c1-40) → $c"; fi
  done
done <<'EOF'
; rm -rf /
$(id)
`id`
| cat /etc/shadow
<script>alert(1)</script>
"><svg onload=alert(1)>
]]>&xxe;
javascript:alert(1)
JaVaScRiPt:alert(1)
file:///etc/passwd
data:text/html,<b>x</b>
ftp://example.com/x
http://user:pw@example.com/stream
http:///nohost
HTTP://example.com/stream
EOF
for payload in $'Radio\r\nSet-Cookie: x=y' $'http://a.de/x\r\nX: y' "$(printf 'A%.0s' {1..600})"; do
  for field in name3 url3; do
    c=$(post "$SC" "$field" "$payload" -H "Origin: $U"); curl -sk -b "$T/c" -o "$T/r" "$U/presets"
    check "$field=Sonderfall → abgelehnt" "[[ $c == 303 ]] && grep -q 'markierten Felder' $T/r"
  done
done
AFTER=$(curl -s "http://$HOST:8090/presets" | md5)
check "Presets am Gerät unverändert" "[[ $BEFORE == $AFTER ]]"

post "$SC" none none -H "Origin: $U" >/dev/null # Ausgangsbelegung wiederherstellen

echo "== Logout"
curl -sk -b "$T/c" -o /dev/null --data-urlencode "csrf=$SC" "$U/logout"
check "Sitzung nach Logout ungültig" "[[ \$(curl -sk -b $T/c -o /dev/null -w '%{http_code}' $U/presets) == 303 ]]"

if [[ "${1:-}" == "--lockout" ]]; then
  echo "== Sperre nach Fehlversuchen (dieser Rechner ist danach 5 min gesperrt)"
  for i in 1 2 3 4 5; do
    curl -sk -c "$T/c2" "$U/login" > "$T/l"; C2=$(grep -o 'name="csrf" value="[^"]*"' "$T/l" | sed 's/.*value="//; s/"$//')
    c=$(curl -sk -b "$T/c2" -c "$T/c2" -o /dev/null -w '%{http_code}' --data-urlencode "csrf=$C2" --data-urlencode "password=0000-000$i" "$U/login")
    check "Fehlversuch $i → abgelehnt" "[[ $c == 303 ]] && curl -sk -b $T/c2 $U/login | grep -q 'Passwort falsch'"
  done
  curl -sk -c "$T/c2" "$U/login" > "$T/l"; C2=$(grep -o 'name="csrf" value="[^"]*"' "$T/l" | sed 's/.*value="//; s/"$//')
  c=$(curl -sk -b "$T/c2" -c "$T/c2" -o /dev/null -w '%{http_code}' --data-urlencode "csrf=$C2" --data-urlencode "password=$PW" "$U/login")
  curl -sk -b "$T/c2" -o "$T/r" "$U/login"
  check "6. Versuch mit RICHTIGEM Passwort → gesperrt" "[[ $c == 303 ]] && ! grep -q strev_sid $T/c2 && grep -q 'Zu viele Fehlversuche' $T/r"
fi

echo "== Ergebnis: $pass bestanden, $fail fehlgeschlagen"
[[ $fail == 0 ]]
