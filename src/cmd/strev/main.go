// strev – soundtouch-revive: lokaler Ersatz für die Bose-Cloud auf dem SoundTouch.
package main

import (
	"fmt"
	"os"
)

var version = "dev"

func usage() {
	fmt.Fprintln(os.Stderr, "Aufruf: strev core|version [Optionen]")
	os.Exit(2)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "core":
		runCore(os.Args[2:])
	case "version":
		fmt.Println(version)
	default:
		usage()
	}
}
