// Package config verwaltet die Preset-Belegung (/mnt/nv/strev/data/config.json).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"soundtouch-revive/internal/validate"
)

const Slots = 6

// Preset ist eine Tastenbelegung.
type Preset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Config ist der gespeicherte Zustand.
type Config struct {
	Version int           `json:"version"`
	Presets [Slots]Preset `json:"presets"`
}

// Defaults ist die Standardbelegung (offizielle Stream-Adressen, geprüft am 26.10.2026).
func Defaults() Config {
	return Config{Version: 1, Presets: [Slots]Preset{
		{"Radio Duisburg", "https://frontend.streamonkey.net/wf-radioduisburg/stream/mp3"},
		{"Radio Oberhausen", "https://frontend.streamonkey.net/wf-radiooberhausen/stream/mp3"},
		{"Radio Hamburg", "https://rhh.streamabc.net/rhh-rhhlive-mp3-192-9338172"},
		{"1LIVE", "https://wdr-1live-live.icecastssl.wdr.de/wdr/1live/live/mp3/128/stream.mp3"},
		{"1LIVE diggi", "https://wdr-1live-diggi.icecastssl.wdr.de/wdr/1live/diggi/mp3/128/stream.mp3"},
		{"Simulator Radio", "https://simulatorradio.stream/320"},
	}}
}

// SlotError ist ein Validierungsfehler für eine Taste (1-basiert).
type SlotError struct {
	Slot  int
	Field string // "name" oder "url"
	Err   error
}

func (e SlotError) Error() string { return fmt.Sprintf("Taste %d: %v", e.Slot, e.Err) }

// Validate prüft alle Presets und liefert alle Fehler.
func (c Config) Validate() []SlotError {
	var errs []SlotError
	for i, p := range c.Presets {
		if err := validate.Name(p.Name); err != nil {
			errs = append(errs, SlotError{i + 1, "name", err})
		}
		if err := validate.URL(p.URL); err != nil {
			errs = append(errs, SlotError{i + 1, "url", err})
		}
	}
	return errs
}

// Load liest die Konfiguration. Fehlt die Datei, gelten die Defaults.
func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Defaults(), nil
	}
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("config.json ungültig: %w", err)
	}
	if errs := c.Validate(); len(errs) > 0 {
		return Config{}, fmt.Errorf("config.json ungültig: %v", errs[0])
	}
	return c, nil
}

// Save schreibt die Konfiguration atomar (tmp + fsync + rename).
func Save(path string, c Config) error {
	if errs := c.Validate(); len(errs) > 0 {
		return errs[0]
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return WriteAtomic(path, append(b, '\n'), 0o600)
}

// WriteAtomic schreibt eine Datei atomar.
func WriteAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}
