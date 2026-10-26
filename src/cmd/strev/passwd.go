package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"soundtouch-revive/internal/auth"
	"soundtouch-revive/internal/config"
)

// runPasswd erzeugt ein neues Passwort, speichert den PBKDF2-Hash für die Weboberfläche
// und den SHA-512-crypt-Hash als root-Passwort (eigene shadow-Datei, per Bind-Mount über /etc/shadow).
func runPasswd(args []string) {
	fs := flag.NewFlagSet("passwd", flag.ExitOnError)
	target := fs.Duration("target", time.Second, "Rechenzeit pro Passwortprüfung")
	_ = fs.Parse(args)
	if os.Getuid() != 0 {
		log.Fatal("strev passwd muss als root laufen")
	}

	pw, err := auth.Generate()
	if err != nil {
		log.Fatal(err)
	}
	iter := auth.Calibrate(*target)
	rec, err := auth.NewRecord(pw, iter)
	if err != nil {
		log.Fatal(err)
	}
	b, _ := json.MarshalIndent(rec, "", "  ")
	authPath := filepath.Join(baseDir, "data/auth.json")
	if err := config.WriteAtomic(authPath, append(b, '\n'), 0o640); err != nil {
		log.Fatalf("auth.json: %v", err)
	}
	if err := os.Chown(authPath, 0, nogroup); err != nil {
		log.Fatalf("auth.json chown: %v", err)
	}
	if err := os.Chmod(filepath.Dir(authPath), 0o750); err != nil {
		log.Fatal(err)
	}
	if err := os.Chown(filepath.Dir(authPath), 0, nogroup); err != nil {
		log.Fatal(err)
	}

	if err := writeShadow(pw); err != nil {
		log.Fatalf("root-Passwort: %v", err)
	}
	fmt.Println()
	fmt.Println("  Neues Passwort (Weboberfläche und SSH):")
	fmt.Println()
	fmt.Println("      " + pw)
	fmt.Println()
	fmt.Println("  Es wird nur jetzt angezeigt und nirgends im Klartext gespeichert.")
	fmt.Printf("  (PBKDF2-SHA256, %d Iterationen; root: SHA-512-crypt)\n\n", iter)
}

func randomSalt(n int) (string, error) {
	out := make([]byte, n)
	max := big.NewInt(int64(len(auth.SaltChars)))
	for i := range out {
		k, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = auth.SaltChars[k.Int64()]
	}
	return string(out), nil
}

func writeShadow(pw string) error {
	orig, err := os.ReadFile(filepath.Join(baseDir, "etc/orig/shadow"))
	if err != nil {
		return fmt.Errorf("Original-shadow fehlt: %w", err)
	}
	salt, err := randomSalt(16)
	if err != nil {
		return err
	}
	hash := auth.SHA512Crypt(pw, salt, 100_000)
	var lines []string
	found := false
	for _, l := range strings.Split(strings.TrimRight(string(orig), "\n"), "\n") {
		f := strings.Split(l, ":")
		if len(f) >= 2 && f[0] == "root" {
			f[1] = hash
			l = strings.Join(f, ":")
			found = true
		}
		lines = append(lines, l)
	}
	if !found {
		return errors.New("kein root-Eintrag in shadow")
	}
	path := filepath.Join(baseDir, "etc/shadow")
	if err := config.WriteAtomic(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	// Der Bind-Mount hängt am alten Inode → neu einhängen, falls aktiv
	mounts, _ := os.ReadFile("/proc/mounts")
	if strings.Contains(string(mounts), " /etc/shadow ") {
		if out, err := exec.Command("/bin/umount", "/etc/shadow").CombinedOutput(); err != nil {
			return fmt.Errorf("umount: %v %s", err, out)
		}
	}
	if out, err := exec.Command("/bin/mount", "-o", "bind", path, "/etc/shadow").CombinedOutput(); err != nil {
		return fmt.Errorf("mount: %v %s", err, out)
	}
	return nil
}
