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

Ergebnis: **flackerfrei**, vom Nutzer bestätigt (20 s ohne ein einziges Flackern bei 163 überdeckten Bose-Neuzeichnungen). Kosten: ≈8 % CPU, solange eine Szene läuft. Im Leerlauf ohne Szene: 0 %.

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
- Szenen laufen **nur im Standby** (`GET :8090/now_playing` → `source="STANDBY"`). Ist das Gerät an, entfällt die Szene.
- Wird das Gerät während einer Szene **eingeschaltet** (Preset, Bluetooth, AUX …), endet die Szene innerhalb einer Sekunde, und Bose übernimmt. Wir zeichnen nie gegen eine laufende Wiedergabe-Anzeige.
- Es läuft immer nur **eine** Szene, eine neue ersetzt die alte.
- Nach dem Ende zeichnet Bose von selbst wieder, es muss nichts „zurückgeschrieben“ werden.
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
3. Layout rendern und als Szene mit 61 Bildern zeigen (ein Bild pro Sekunde, schrumpfender Balken), Dauer 60 s.
4. Nach einem reinen `core`-Neustart (gleicher Gerätestart) gibt es **keinen** erneuten Boot-Bildschirm, das Passwort bleibt gleich.

Option: `strev core -boot-screen 0` schaltet den Boot-Bildschirm ab.

## 7. Eigene Bildschirme hinzufügen (für Entwickler)

1. **Layout entwerfen:** Am Gerät mit `scripts/display.sh layout -s 60 '<json>'` ausprobieren und mit `scripts/display.sh snapshot` prüfen. Snapshot vergrößern: `sips -z 400 512 display.png --out gross.png`. Abstände misst man am einfachsten über die hellen Zeilen im Snapshot.
2. **Im Code verankern:** wie `core.BootLayout` eine Funktion schreiben, die ein `display.Layout` liefert. Rendern mit `s.Fonts.RenderLayout(...)`, anzeigen mit `s.ShowScene(display.Scene{...})`. Für Animationen eine Liste von `display.Frame` mit `Dur` erzeugen.
3. **Auslöser:** zurzeit nur der Start. Geplant sind Bose-Ereignisse über den WebSocket von Port 8080 (siehe [`TODO.md`](TODO.md), D4).
4. **Testen:** Unit-Tests in `src/internal/display/*_test.go` arbeiten mit einer Datei statt `/dev/fb0` (ohne mmap), sie prüfen Rand, Abstände, Countdown und Overlay-Verhalten.

## 8. Sicherheitsregeln (verbindlich)

1. **Nie per `write()` gegen Bose anschreiben.** Auf dem Gerät nur über mmap (`FB.Map()`) schreiben. `FB.Write` nutzt automatisch mmap, sobald es eingerichtet ist.
2. **Animationen höchstens 15 Bilder/s.** Der Wächter kopiert nur zurück, wenn Bose gezeichnet hat.
3. **Nur im Standby** anzeigen und beim Einschalten sofort aufhören (`ShowScene`).
4. Panel-Register unter `/sys/class/graphics/fb0/device/` (`contrast`, `dpower`, `reset`, `grayscale_table` …) **nicht** beschreiben.
5. **Display schwarz** und kein Tastendruck hilft: Gerät **15 s stromlos** machen. Ein Software-Neustart setzt den OLED-Controller nicht zurück. Im Zweifel vorher den Notschalter setzen (`docs/USB-STICK.md`), damit beim Start kein eigener Code läuft.
6. Bose-Schriften nie ins Repo kopieren (Monotype-Lizenz), nur zur Laufzeit von `/opt/Bose` lesen.
