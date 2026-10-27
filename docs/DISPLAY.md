# Display-Overwrites: wie eigene Inhalte ins SoundTouch-Display kommen

Dieses Dokument beschreibt, wie soundtouch-revive eigene Bildschirme (Text, Layouts, Bilder, Animationen) über die Anzeige der Bose-Firmware legt, ohne die Firmware zu verändern. Dazu kommen die Regeln, die man dabei einhalten muss, damit das Panel nicht abstürzt.

Code: `src/internal/display/` (Framebuffer, Renderer, Overlay, Effekte), `src/internal/core/display.go` (Szenen, API, Boot-Bildschirm), `src/cmd/strev/display.go` (Befehl `strev display`), `scripts/display.sh` (Mac).

---

## 1. Hardware und wie Bose zeichnet

| | |
|---|---|
| Panel | OLED, **128 × 100 Pixel**, Graustufen |
| Treiber | `ssdspi` (SPI-Bus), Framebuffer `/dev/fb0`, 8 bit pro Pixel (0 = schwarz, 255 = hell), Stride 128 |
| Übertragung | Deferred I/O: Der Treiber sammelt Änderungen am Framebuffer-Speicher und überträgt sie verzögert gebündelt per SPI ans Panel |
| Bose-Oberfläche | BoseApp zeichnet über **DirectFB 1.6** und bildet `/dev/fb0` dafür per **mmap** in seinen Speicher ab |
| Panel-Einstellungen | `/sys/class/graphics/fb0/device/` (u. a. `contrast`, `grayscale_table`). **Nicht** verändern |

**Wie Bose sich verhält (gemessen):**
- Im Standby zeichnet Bose das komplette Bild **mehrmals pro Sekunde** neu (gezählt: ≈8 Neuzeichnungen/s während einer Szene).
- Die Standby-Uhr verschiebt sich alle 2–5 s um einige Pixel (Einbrennschutz).
- Ist die Uhr abgeschaltet (`POST :8090/clockDisplay` mit `userEnable="false"`), wechselt Bose in den Zustand `StandbyNoClock`, zeichnet einen schwarzen „Off screen“ (Grauwert 1) und zeichnet **trotzdem weiter** alle 2–3 s neu. Die Uhr abzuschalten hilft also nicht und bleibt deshalb an.
- Bose schaltet das Panel im Standby nach einiger Zeit **ab**. Der Framebuffer enthält dann weiterhin ein Bild, man sieht nur nichts. Ein Tastendruck (z. B. Power) weckt es.
- Nach dem Stromlos-Schalten steht die Geräteuhr bis zur Zeitsynchronisation (PTB-NTP) auf 2015. Bis dahin zeichnet Bose keine Uhr.

## 2. Das Grundprinzip: Overlay im Speicher

Weil Bose ständig neu zeichnet, reicht es nicht, einmal ein Bild zu schreiben: Bose übermalt es nach Sekundenbruchteilen. soundtouch-revive arbeitet deshalb genau wie Bose:

1. `strev core` öffnet `/dev/fb0` und bildet ihn per **`mmap`** ab (`FB.Map()`), dieselbe Methode wie DirectFB.
2. Eine Szene schreibt ihr Bild **nur in diesen Speicher** (`copy()`), nie per `write()`.
3. Ein **Wächter** (`Overlay.watchMem`) prüft alle **4 ms**:
   - eine Stichprobe aus jedem 16. Byte (`FB.QuickDiffers`, 800 von 12 800 Bytes; das reicht, weil Bose immer das ganze Bild schreibt)
   - alle ~50 ms zusätzlich das vollständige Bild (`FB.Matches`)
4. Hat Bose gezeichnet, kopiert der Wächter **sofort** unser Bild zurück. Das passiert vor der verzögerten SPI-Übertragung des Treibers. Ans Panel geht dann nur unser Bild, und es entstehen **keine zusätzlichen Übertragungen**. Der Treiber bündelt weiterhin.
5. `core` läuft dafür mit leicht erhöhter Priorität (`nice -5`), damit das Zurückkopieren das Rennen gewinnt.

Das allein reicht aber **nicht**: Der Kernel (3.14, `PREEMPT_NONE`, HZ 100) weckt den Wächter teils erst nach 40–46 ms, selbst mit Echtzeit-Priorität. In ~20 % der Fälle startet die SPI-Übertragung, bevor zurückkopiert ist, und das Bose-Bild blitzt kurz auf (sichtbar v. a. beim Boot-Bildschirm). Ein eigener Wächter-Prozess mit `SCHED_FIFO` half nicht und wurde vom Bose-Kernel abgeschossen (`RT Watchdog Timeout`).

### Bose anhalten statt überdecken (`display.BoseHold`)

> **⚠ Standardmäßig AUS (27.10.2026):** Nach rund 30 min mit angehaltenem Thread während der Wiedergabe hing BoseApp: Die API (`/volume`, `/now_playing`) antwortete nicht mehr, Tasten und Fernbedienung reagierten nicht. Vermutlich wartet ein anderer Thread irgendwann synchron auf `ViewManagerTask`. Nach dem Freigeben lief BoseApp sofort wieder (ohne Neustart). Kurze Tests (5 min Standby, 40 s Wiedergabe) waren unauffällig. Einschalten für alle Szenen nur zum Testen: `strev core -bose-hold`. Ausnahme: Der Boot-/Einrichtungs-Bildschirm (30 s, nur im Standby) hält Bose immer an. Ohne Anhalten gilt wieder der Wächter und damit gelegentliches Flackern.
Gezeichnet wird in BoseApp ausschließlich vom Thread **`ViewManagerTask`** (gemessen: hält man ihn an, ändert sich der Framebuffer nicht mehr; vorher 257 Neuzeichnungen in 31 s, angehalten 0). Solange eine Szene läuft, hält strev **nur diesen einen Thread** per `ptrace` an (`PTRACE_SEIZE` + `PTRACE_INTERRUPT`, kein Signal an den Prozess):
- Bose zeichnet dann gar nicht mehr → kein Rennen, **kein Flackern**.
- BoseApp läuft sonst normal weiter: Audio, API, Tasten, Lautstärke, Senderwechsel (geprüft: 300 s im Standby, 40 s während der Wiedergabe; PID, Speicher unverändert).
- Nach dem Ende der Szene (plus 400 ms, damit ein Szenenwechsel keine Lücke hat) wird der Thread freigegeben und Bose zeichnet sofort weiter. Zeichnet Bose binnen 2 s nicht, leert strev das Display.
- **Absturzsicher:** Endet strev (auch per `SIGKILL`), gibt der Kernel den Thread automatisch frei.
- Startet BoseApp neu, wird der neue Thread binnen 5 s erneut angehalten.
- Der Wächter läuft als Sicherheitsnetz weiter, bei angehaltenem Bose nur alle 50 ms (≈0 % CPU statt ≈8 %).

Nebenwirkung: Bose zeigt während einer Szene auch keine eigenen Einblendungen (Lautstärke, Stumm). Die Senderanzeige zeichnet diese deshalb selbst.

### Warum nicht anders (Lektionen)
| Ansatz | Ergebnis |
|---|---|
| Bild einmal per `write()` schreiben | wird nach Sekundenbruchteilen von Bose übermalt |
| Prüfen alle 250 ms und per `write()` zurückschreiben | sichtbares Flackern (Uhr und eigenes Bild im Wechsel) |
| Prüfen alle 10–50 ms und per `write()` zurückschreiben | **OLED-Controller stürzt ab**: Das Display bleibt schwarz, bis das Gerät **stromlos** war. Ein Software-Neustart reicht nicht, weil die Panel-Versorgung dabei an bleibt. Ursache: Jedes `write()` löst eine eigene SPI-Übertragung aus, die mit denen von Bose kollidiert |
| Bose-Uhr abschalten, damit Bose nicht mehr zeichnet | Bose zeichnet stattdessen den schwarzen „Off screen“, ebenfalls laufend |
| **mmap + Wächter alle 20 ms** | kein Absturz, 4–5× Flackern in 20 s |
| **mmap + Wächter alle 4 ms (Stichprobe)** | ✅ flackerfrei, kein Absturz |

## 3. Szenen

Eine **Szene** (`display.Scene`) ist ein Einzelbild oder eine Animation:

```go
Scene{
    Name:   "boot",
    Frames: []Frame{{Img: bild1, Dur: time.Second}, …}, // ein Bild = Standbild; mehrere = Animation
    Loop:   false,            // Animation wiederholen
    Total:  60 * time.Second, // Gesamtdauer
}
```

Regeln, die `core` (`Server.ShowScene`) durchsetzt:
- Szenen laufen **nur im Standby** (`GET :8090/now_playing` → `source="STANDBY"`). Ist das Gerät an, entfällt die Szene. Ausnahme: die Senderanzeige (Abschnitt 7).
- Wird das Gerät während einer Szene **eingeschaltet** (Preset, Bluetooth, AUX …), endet die Szene innerhalb einer Sekunde, und Bose übernimmt. Wir zeichnen nie gegen eine laufende Wiedergabe-Anzeige.
- Es läuft immer nur **eine** Szene, eine neue ersetzt die alte.
- Nach dem Ende zeichnet Bose von selbst wieder, es muss nichts „zurückgeschrieben“ werden.
- `Scene.More` liefert Bilder nach (z. B. Scrollen); ein Bild, das identisch (derselbe Zeiger) noch einmal kommt, wird nicht erneut geschrieben.
- Animationen: höchstens **15 Bilder/s**.

## 4. Inhalte erzeugen

Alle Inhalte werden **auf dem Gerät** gerendert, im Graustufenbild 128 × 100.

### Schriften
| Schrift | Zweck | Lizenz |
|---|---|---|
| `/opt/Bose/Ar_WGL__.ttf` (Arial WGL) | Text, Standard | Monotype: wird nur zur Laufzeit vom Gerät gelesen, **nicht** im Repo |
| `/opt/Bose/Japanese_SC0_TC0_JP1_KR0_BOSE_053013.ttf` | Katakana für den Matrix-Regen | wie oben |
| Go Regular (eingebettet, `golang.org/x/image/font/gofont`) | Ersatz, falls die Geräteschrift fehlt | BSD |

Rasterung mit `golang.org/x/image/font/opentype` (reines Go), kantengeglättet.

### Text (`display.Text`)
Bis zu 6 Zeilen mit Größe (px) und Ausrichtung (`left|center|right`), vertikal `top|center|bottom`, optional invertiert. Zu breite Zeilen werden automatisch verkleinert (bis 6 px).

### Layouts (`display.Layout`)
Elemente werden **von oben nach unten** gestapelt. Abstände zählen ab den **sichtbaren Kanten** der Pixel, nicht ab den Zeilenmaßen der Schrift. 5 px Abstand sind also überall genau 5 sichtbare Pixel.

| Feld | Bedeutung |
|---|---|
| `elements[]` | Liste der Elemente (max. 16) |
| `valign` | `top` (Standard), `center`, `bottom` |
| `top` | Abstand oben in px |
| `invert` | dunkle Schrift auf hellem Grund |
| `countdown` | Balken am unteren Rand, der in `seconds` Sekunden auf null schrumpft (von beiden Seiten zur Mitte). Felder: `seconds`, `thickness` (Standard 4), `inset` (Standard 0 = volle Breite), `bottom` |

Element-Felder:
| Feld | `text` | `rule` (Linie) | `space` (Leerraum) |
|---|---|---|---|
| `text` | Inhalt (max. 64 Zeichen) | – | – |
| `size` | px (Standard 15, wird bei Platzmangel kleiner) | – | – |
| `align` | `left` / `center` / `right` | – | – |
| `gray` | Helligkeit 1–255 (Standard voll) | Helligkeit | – |
| `slashZero` | Null mit Schrägstrich (wie im Terminal) | – | – |
| `thickness` | – | Stärke in px (Standard 2) | – |
| `inset` | – | Abstand links/rechts (Standard 0 = volle Breite) | – |
| `height` | Abstand nach unten (Standard 2) | Abstand nach unten | Höhe in px |
| `bottom` | am unteren Rand verankern (über dem Countdown) | wie bei Text | – |

Beispiel, der aktuelle **Boot-Bildschirm** (`core.BootLayout`):
```json
{"top":2,"elements":[
  {"kind":"text","text":"SoundTouch-Revive","size":11,"gray":115,"height":5},
  {"kind":"text","text":"Konfiguration","size":15,"height":5},
  {"kind":"rule","thickness":4,"height":8},
  {"kind":"text","text":"https://192.168.2.2","size":15,"height":7,"slashZero":true},
  {"kind":"text","text":"1234-5678","size":15,"slashZero":true}
 ],
 "countdown":{"seconds":60,"thickness":4}}
```

### Bilder (`display.FromPNG`)
Beliebiges PNG (bis 4096 × 4096). Es wird proportional eingepasst, zentriert, in Graustufen umgerechnet (Box-Filter), schwarzer Rand. Kleine Bilder werden nicht vergrößert.

### Effekte
| Name | Beschreibung |
|---|---|
| `matrix` | Matrix-Regen: Zellen 8 × 9 px, Katakana + Ziffern, heller Kopf fällt, Schweif blendet in Graustufen aus, Zeichen wechseln zufällig. Die Zeichen werden einmal als Masken vorberechnet, die Bilder für die ganze Dauer vorab erzeugt (12 Bilder/s). Abgenommener Stand: Git-Tag `matrix-regen-v1` |

## 5. Bedienung

Vom Mac (Wartungs-Stick muss stecken):
```
scripts/display.sh text -s 30 -size 15 "Zeile 1" "Zeile 2"
scripts/display.sh layout -s 60 '{"elements":[{"kind":"text","text":"Hallo"},{"kind":"rule"}]}'
scripts/display.sh png -s 10 bild.png
scripts/display.sh effect -s 20 matrix
scripts/display.sh snapshot display.png      # aktuellen Displayinhalt als PNG holen
scripts/display.sh clear                     # laufende Szene beenden
```
Auf dem Gerät gibt es dasselbe als `strev display …`. Dahinter steht die interne API von `core` (nur Loopback, Header `X-Strev-Token`):

| Methode | Pfad | Body |
|---|---|---|
| POST | `/internal/display/text` | `{"text":{…},"seconds":10}` |
| POST | `/internal/display/layout` | `{"layout":{…},"seconds":10}` (mit `countdown` bestimmt dieser die Dauer) |
| POST | `/internal/display/png?seconds=10` | PNG |
| POST | `/internal/display/effect` | `{"name":"matrix","seconds":15,"fps":12}` |
| GET | `/internal/display/snapshot` | → PNG |
| POST | `/internal/display/clear` | – |
| POST | `/internal/session/renew` | neues Sitzungspasswort + Boot-Bildschirm |

`snapshot` liest den Framebuffer-Speicher. Er zeigt, was im Display **stehen soll**. Ob das Panel gerade an ist, sieht man daran nicht.

## 6. Boot-Bildschirm

Ablauf beim Start (`core.BootScreen`):
1. Warten, bis die Bose-API antwortet und `networkInfo` eine IP für `eth0` oder `wlan0` meldet (höchstens 3 min).
2. Das Sitzungspasswort existiert bereits: Beim Start von `core` wird es neu erzeugt bzw. nach einem reinen `core`-Neustart aus `/var/volatile/strev/session` übernommen.
3. Layout rendern und als Szene zeigen (ein Bild pro Sekunde, schrumpfender Balken), Dauer **30 s** (`core.BootSeconds`, auch bei `strev passwd`).
4. Nach einem reinen `core`-Neustart (gleicher Gerätestart) gibt es **keinen** erneuten Boot-Bildschirm, das Passwort bleibt gleich.
5. Während des Boot-Bildschirms hält strev Bose an (`Scene.Hold`, siehe BoseHold oben): kurz, nur im Standby, deshalb unbedenklich und flackerfrei.

**Erneut anzeigen ohne Neustart:** Im Standby **Lauter + Leiser gleichzeitig** kurz drücken (`core/keys.go`). Die Tasten erreichen Linux nicht als Eingabegerät (`/dev/input` hat nur `mice`), nur BoseApp. `core` liest deshalb das Syslog mit (`logread -f`): BoseApp meldet zwei gleichzeitig gedrückte Tasten nacheinander (`HandleMessage(EVT_VOLUME_UP) >> Standby`, dann `…EVT_VOLUME_DOWN…`). Folgen beide binnen 600 ms aufeinander, erscheint der Boot-Bildschirm mit dem aktuellen Passwort für 30 s. Im Standby verwirft BoseApp beide Tasten („UnHandled Msg“), die Lautstärke ändert sich nicht. Bei eingeschaltetem Gerät wirkt die Kombination bewusst nicht: Dort verstellt sie die Lautstärke, gehalten sogar um viele Stufen nach unten.

Option: `strev core -boot-screen 0` schaltet den Boot-Bildschirm ab.

## 7. Senderanzeige (während der Wiedergabe)

`core.RadioLoop` fragt jede Sekunde `now_playing` ab. Läuft ein eigener Sender (`LOCAL_INTERNET_RADIO`, `PLAY_STATE`/`BUFFERING_STATE`), ersetzt die Szene `radio` die Bose-Anzeige:

Alles steht als ein Block **vertikal mittig** (nach sichtbaren Kanten, von der Oberkante Uhr/Datum bis zur Grundlinie des Titels; der Uhrbereich ist so hoch wie das größere von Uhrzeit und Datum, damit beim Wechsel nichts springt):

| Zeile | Inhalt | Größe / Helligkeit |
|---|---|---|
| oben | im Wechsel alle 15 s: Uhrzeit `HH:MM` bzw. Wochentag + Datum („Dienstag“ / „27. Oktober 2026“). Vor der Zeitsynchronisation leer | Uhr 30 px weiß, Datum 13 px Grau 200 |
| | Sendername (`stationName` von Bose), 16 px unter dem Uhrbereich | 11 px, Grau 150 |
| Linie | 1 px, 24 px Rand, 4 px unter dem Sendernamen | Grau 90 |
| | Interpret, 8 px unter der Linie | 11 px, Grau 200 |
| unten | Titel, 8 px unter dem Interpreten | 17 px, weiß |

Alles zentriert. Gibt es nur eine der beiden Zeilen (meist: kein Interpret), steht sie vertikal mittig im Bereich von Interpret und Titel; der Rest des Blocks bleibt an seinem Platz. Sie stammen aus den **ICY-Metadaten** des Streams: Der Proxy fordert sie beim Sender immer an (`Icy-MetaData: 1`), liest `StreamTitle='Interpret - Titel'` und entfernt die Metadaten, bevor der Stream an Bose geht (Bose selbst meldet bei unseren Sendern als `track` nur den Sendernamen). Ohne „ - “ gilt alles als Titel; nicht-UTF-8 wird als Latin-1 gelesen.

**Ladekreisel:** Solange noch kein Interpret/Titel da ist (Start, Senderwechsel), dreht sich an ihrer Stelle ein Kreis aus 8 Punkten (10 Bilder/s). Metadaten gelten nur, wenn ihr Stream nach dem Senderwechsel begonnen hat, alte Titel bleiben also nicht stehen. Sendet ein Sender keine Metadaten, steht nach 20 s nur der Sendername.

**Scrollen:** Ist eine Zeile breiter als das Display (abzüglich 4 px Rand), steht sie zuerst linksbündig (3 s), scrollt dann einmal bis zum Ende (30 px/s, 15 Bilder/s), bleibt dort 2 s, springt zurück und scrollt nach **15 s** erneut. Stehen beide Zeilen über, scrollen sie gleichzeitig. Der Text wird einmal gerastert und pro Bild nur verschoben. Ohne Scrollen wird das Bild nicht neu geschrieben.

**Lautstärke/Stumm:** Ändert sich die Lautstärke (Abfrage alle 300 ms), stehen 2,5 s lang „Lautstärke N“ und ein Balken an Stelle von Interpret/Titel; bei Stummschaltung dauerhaft „Stumm“.

Die Szene endet, sobald die Wiedergabe endet, die Quelle wechselt (Bluetooth, AUX …) oder das Gerät in den Standby geht; dann zeichnet wieder Bose. CPU: ≈6 % für strev während der Wiedergabe (inkl. Stream-Proxy).

## 8. Eigene Bildschirme hinzufügen (für Entwickler)

1. **Layout entwerfen:** Am Gerät mit `scripts/display.sh layout -s 60 '<json>'` ausprobieren und mit `scripts/display.sh snapshot` prüfen. Snapshot vergrößern: `sips -z 400 512 display.png --out gross.png`. Abstände misst man am einfachsten über die hellen Zeilen im Snapshot.
2. **Im Code verankern:** wie `core.BootLayout` eine Funktion schreiben, die ein `display.Layout` liefert. Rendern mit `s.Fonts.RenderLayout(...)`, anzeigen mit `s.ShowScene(display.Scene{...})`. Für Animationen eine Liste von `display.Frame` mit `Dur` erzeugen.
3. **Auslöser:** zurzeit nur der Start. Geplant sind Bose-Ereignisse über den WebSocket von Port 8080 (siehe [`TODO.md`](TODO.md), D4).
4. **Testen:** Unit-Tests in `src/internal/display/*_test.go` arbeiten mit einer Datei statt `/dev/fb0` (ohne mmap), sie prüfen Rand, Abstände, Countdown und Overlay-Verhalten.

## 9. Sicherheitsregeln (verbindlich)

1. **Nie per `write()` gegen Bose anschreiben.** Auf dem Gerät nur über mmap (`FB.Map()`) schreiben. `FB.Write` nutzt automatisch mmap, sobald es eingerichtet ist.
2. **Animationen höchstens 15 Bilder/s.** Der Wächter kopiert nur zurück, wenn Bose gezeichnet hat.
3. **Nur im Standby** anzeigen und beim Einschalten sofort aufhören (`ShowScene`). Einzige Ausnahme ist die Senderanzeige, die nur während der Wiedergabe eigener Sender läuft.
7. Bose nur über `BoseHold` anhalten (nur `ViewManagerTask`, nie den ganzen Prozess, kein `SIGSTOP`), und nur solange eine Szene läuft. Keine Echtzeit-Priorität (`SCHED_FIFO`): Der Bose-Kernel beendet solche Prozesse (`RT Watchdog Timeout`).
4. Panel-Register unter `/sys/class/graphics/fb0/device/` (`contrast`, `dpower`, `reset`, `grayscale_table` …) **nicht** beschreiben.
5. **Display schwarz** und kein Tastendruck hilft: Gerät **15 s stromlos** machen. Ein Software-Neustart setzt den OLED-Controller nicht zurück. Im Zweifel vorher den Notschalter setzen (`docs/USB-STICK.md`), damit beim Start kein eigener Code läuft.
6. Bose-Schriften nie ins Repo kopieren (Monotype-Lizenz), nur zur Laufzeit von `/opt/Bose` lesen.
