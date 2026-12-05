#!/bin/bash
# Erzeugt die Sprachschnipsel für die Ansage des SoundTouch 10 (src/internal/announce/clips/*.mp3).
# Nur nötig, wenn sich Texte oder Stimme ändern: Die fertigen MP3-Dateien liegen im Repo.
#
# Stimme: Piper (offline), deutsche Stimme „Thorsten“ (CC0, https://huggingface.co/rhasspy/piper-voices).
# Kodierung: MP3, MPEG-2 Layer III, 22050 Hz, mono, 64 kbit/s CBR (alle Schnipsel gleich, damit sie
# aneinandergehängt eine gültige Datei ergeben).
#
# Voraussetzungen: python3 mit venv (Debian: sudo apt install python3-venv; Mac: vorhanden),
# Internet für den einmaligen Download (piper-tts, lameenc, Stimme ~60 MB). Alles landet in build/tts/.
# Aufruf: scripts/sprachschnipsel.sh
set -euo pipefail
cd "$(dirname "$0")/.."

T=build/tts
VOICE=de_DE-thorsten-medium
VURL=https://huggingface.co/rhasspy/piper-voices/resolve/v1.0.0/de/de_DE/thorsten/medium
OUT=src/internal/announce/clips
mkdir -p "$T" "$OUT"

if [[ ! -x "$T/venv/bin/python" ]]; then
  python3 -m venv "$T/venv" || { echo "FEHLER: python3-venv fehlt (Debian: sudo apt install python3-venv)"; exit 1; }
fi
# auch nach einem abgebrochenen Lauf (z. B. Netzwerkfehler) erneut installieren
if ! "$T/venv/bin/python" -I -c "import lameenc; import piper_tts" 2>/dev/null && ! "$T/venv/bin/python" -I -c "import lameenc; import piper" 2>/dev/null; then
  "$T/venv/bin/pip" install -q piper-tts lameenc || { echo "FEHLER: pip install piper-tts lameenc fehlgeschlagen (Internet/Firewall?)"; exit 1; }
fi
for f in "$VOICE.onnx" "$VOICE.onnx.json"; do
  [[ -s "$T/$f" ]] || curl -fsSL -o "$T/$f" "$VURL/$f"
done
echo "Stimme: $(sha256sum "$T/$VOICE.onnx" 2>/dev/null || shasum -a 256 "$T/$VOICE.onnx")"

"$T/venv/bin/python" -I - "$T/$VOICE.onnx" "$OUT" <<'PY'
import array, io, sys, wave
import lameenc
try:  # Paket heißt ab piper-tts 1.4 „piper_tts“, „piper“ entfällt mit 2.0
    import piper_tts as piper
except ImportError:
    import piper
PiperVoice = piper.PiperVoice

model, out = sys.argv[1:]
RATE = 22050
TEXTS = {
    "0": "null", "1": "eins", "2": "zwei", "3": "drei", "4": "vier",
    "5": "fünf", "6": "sechs", "7": "sieben", "8": "acht", "9": "neun",
    "punkt": "Punkt", "adresse": "Adresse:", "passwort": "Passwort:",
    "kein-wlan": "Kein WLAN verbunden.", "noch-einmal": "Noch einmal.",
}
LENGTH_SCALE = 1.15  # etwas langsamer als normal

voice = PiperVoice.load(model)
if voice.config.sample_rate != RATE:
    sys.exit(f"Stimme hat {voice.config.sample_rate} Hz, erwartet {RATE}")

def synth(text):
    buf = io.BytesIO()
    with wave.open(buf, "wb") as wf:
        if hasattr(voice, "synthesize_wav"):  # piper-tts ≥ 1.3
            voice.synthesize_wav(text, wf, syn_config=piper.SynthesisConfig(length_scale=LENGTH_SCALE))
        else:
            voice.synthesize(text, wf, length_scale=LENGTH_SCALE)
    buf.seek(0)
    with wave.open(buf, "rb") as wf:
        assert wf.getnchannels() == 1 and wf.getsampwidth() == 2 and wf.getframerate() == RATE
        return array.array("h", wf.readframes(wf.getnframes()))

def trim(pcm, thr=300, pad=int(0.06 * RATE)):
    idx = [i for i, v in enumerate(pcm) if abs(v) > thr]
    if not idx:
        return pcm
    return pcm[max(0, idx[0] - pad): idx[-1] + pad]

def mp3(pcm):
    enc = lameenc.Encoder()
    enc.set_bit_rate(64)
    enc.set_in_sample_rate(RATE)
    enc.set_channels(1)
    enc.set_quality(2)
    return bytes(enc.encode(pcm.tobytes()) + enc.flush())

for name, text in TEXTS.items():
    data = mp3(trim(synth(text)))
    open(f"{out}/{name}.mp3", "wb").write(data)
    print(f"{name:12s} {len(data):6d} Byte  „{text}“")
data = mp3(array.array("h", [0] * int(0.3 * RATE)))  # 300 ms Stille
open(f"{out}/pause.mp3", "wb").write(data)
print(f"{'pause':12s} {len(data):6d} Byte  (300 ms Stille)")
PY

echo "--- Prüfen (Format, Vollständigkeit, Länge der Ansage)"
command -v go >/dev/null || PATH="$HOME/.local/go/bin:/usr/local/go/bin:$PATH"
(cd src && go test ./internal/announce/ -run Eingebettete -v | grep -E "längste|ok|FAIL")
echo "OK: Schnipsel in $OUT"
