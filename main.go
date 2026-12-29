// KI-Monitor zeigt KI-Programme, die von ihnen gestarteten Prozesse, Skriptprozesse und Datenbanken
// mit CPU, Arbeitsspeicher und Netzwerkverbindungen, im Browser oder in der Konsole.
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"time"
)

const version = "1.2.0"

const about = "KI-Monitor " + version + ` – zeigt, was KI-Programme auf diesem Rechner starten und wohin sie sich verbinden.
Produktseite: https://dozent.net/produkte/ki-monitor
Quelltext:    https://github.com/glueck-it/ki-monitor
Impressum:    https://dozent.net/informationen/impressum
Copyright (c) 2026 Frank Glück (Glück IT), MIT-Lizenz
`

func main() {
	konsole := flag.Bool("konsole", false, "Ansicht im Terminal (in einer Pipe: einmalige Textausgabe)")
	web := flag.Bool("web", false, "Ansicht im Browser (Standard, außer auf Linux ohne grafische Oberfläche)")
	port := flag.Int("port", 0, "fester Port der Browser-Ansicht, z. B. für einen SSH-Tunnel (0 = freier Port)")
	interval := flag.Duration("intervall", 2*time.Second, "Abstand der Messungen, mindestens 500ms")
	showVersion := flag.Bool("version", false, "Version, Produktseite und Lizenz anzeigen")
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), about, "\nSchalter:\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Print(about)
		return
	}
	if flag.NArg() > 0 || (*konsole && *web) || *interval < 500*time.Millisecond {
		flag.Usage()
		os.Exit(2)
	}

	s := newSampler(*interval)
	if err := s.start(); err != nil {
		fail(err)
	}
	var err error
	if *konsole || (!*web && !hasDesktop()) {
		err = runConsole(s)
	} else {
		err = runWeb(s, *port)
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "Fehler:", err)
	os.Exit(1)
}

func hasDesktop() bool {
	return runtime.GOOS == "windows" || os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}
