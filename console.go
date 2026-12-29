package main

import (
	"cmp"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	inverse = "\x1b[7m"
	bold    = "\x1b[1m"
	dim     = "\x1b[2m"
	red     = "\x1b[31m"
	green   = "\x1b[32m"
	yellow  = "\x1b[33m"
	cyan    = "\x1b[36m"
	reset   = "\x1b[0m"
)

var sortNames = []string{"Baum", "CPU", "Speicher"}

type view struct {
	sort    int // Index in sortNames
	scroll  int
	helpers bool
	scripts bool // auch Skripte ohne KI zeigen
	compact bool // Gruppen ausgeblendet, mehr Platz für Prozesse
	color   bool

	cursor   int     // markierte Zeile
	selected procKey // ihr Prozess; die Markierung folgt ihm, wenn er in der Liste wandert
	detail   *Proc   // gesetzt, solange die Detailseite offen ist
	names    *resolver
}

func runConsole(s *Sampler) error {
	restore, err := openTerminal()
	if err != nil { // Pipe oder Datei: eine Momentaufnahme als reiner Text
		v := view{cursor: -1}
		snap := s.snapshot()
		procs, hidden := v.visible(snap)
		header, rows := render(snap, v, procs, hidden, 200)
		fmt.Println(strings.Join(append(header, rows...), "\n"))
		return nil
	}
	fmt.Print("\x1b[?1049h\x1b[?25l") // eigener Bildschirm, Cursor aus
	defer func() {
		fmt.Print("\x1b[?25h\x1b[?1049l")
		restore()
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	keys := make(chan string)
	go func() {
		buf := make([]byte, 64)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				close(keys)
				return
			}
			keys <- string(buf[:n])
		}
	}()

	v := view{color: true, names: &s.names}
	ticker := time.NewTicker(s.interval)
	for {
		page := draw(s.snapshot(), &v)
		select {
		case <-quit:
			return nil
		case <-ticker.C:
		case k, ok := <-keys:
			if !ok || k == "q" || k == "\x03" || (k == "\x1b" && v.detail == nil) {
				return nil
			}
			v.press(k, page)
		}
	}
}

func (v *view) press(key string, page int) {
	// Schnelles Tippen kann mehrere Pfeiltasten in einem Lesevorgang liefern.
	move := strings.Count(key, "\x1b[B") - strings.Count(key, "\x1b[A")
	switch key {
	case "\x1b[5~":
		move = -page
	case "\x1b[6~", " ":
		move = page
	}
	if v.detail != nil {
		v.scroll += move
		if key == "\r" || key == "\n" || key == "\x1b" {
			v.detail, v.scroll = nil, 0
		}
		return
	}
	if move != 0 {
		v.cursor += move
		v.selected = procKey{}
	}
	switch key {
	case "\r", "\n":
		v.detail, v.scroll = &Proc{key: v.selected}, 0
	case "s":
		v.sort, v.cursor, v.selected = (v.sort+1)%len(sortNames), 0, procKey{}
	case "h":
		v.helpers = !v.helpers
	case "a":
		v.scripts = !v.scripts
	case "g":
		v.compact = !v.compact
	}
}

// draw zeichnet den Bildschirm und liefert die Zahl der sichtbaren Zeilen unter dem Kopf.
func draw(snap Snapshot, v *view) int {
	width, height := terminalSize()
	header, rows, footer := v.list(snap, width)
	if v.detail != nil {
		header, rows, footer = v.details(snap, width)
	}
	page := max(1, height-len(header)-1)
	if v.detail == nil { // Markierung im Bild halten
		v.scroll = max(v.cursor-page+1, min(v.scroll, v.cursor))
	}
	v.scroll = max(0, min(v.scroll, len(rows)-page))
	visible := rows[v.scroll:min(len(rows), v.scroll+page)]
	lines := append(append(header, visible...), dim+cut(footer, width-1)+reset)
	fmt.Print("\x1b[H" + strings.Join(lines, "\x1b[K\r\n") + "\x1b[K\x1b[J")
	return page
}

// list liefert die Prozessliste und merkt sich, welcher Prozess markiert ist.
func (v *view) list(snap Snapshot, width int) (header, rows []string, footer string) {
	procs, hidden := v.visible(snap)
	if i := slices.IndexFunc(procs, func(p Proc) bool { return p.key == v.selected }); i >= 0 && v.cursor > 0 {
		v.cursor = i
	}
	v.cursor = max(0, min(v.cursor, len(procs)-1))
	if len(procs) > 0 {
		v.selected = procs[v.cursor].key
	}
	header, rows = render(snap, *v, procs, hidden, width)
	return header, rows, fmt.Sprintf("↑↓ Auswahl  Enter Details  s Sortierung: %s  g Gruppen  h Hilfsprozesse  a Skripte ohne KI  q Ende   %d von %d",
		sortNames[v.sort], v.cursor+1, len(procs))
}

// details liefert die Seite zu einem Prozess: Aufruf, Verlauf, lauschende Ports und Ziel jeder Verbindung.
func (v *view) details(snap Snapshot, width int) (header, rows []string, footer string) {
	ended := true
	for _, p := range snap.Procs {
		if p.key == v.detail.key {
			*v.detail, ended = p, false
		}
	}
	p := *v.detail
	add := func(code, s string) { rows = append(rows, paintLine(v.color, width-1, segment{code, s})) }
	wrap := func(indent, s string) {
		r, n := []rune(s), max(10, width-1-utf8.RuneCountInString(indent))
		for ; len(r) > n; r = r[n:] {
			add("", indent+string(r[:n]))
		}
		add("", indent+string(r))
	}
	title := fmt.Sprintf("%s  PID %d  %s", p.Name, p.PID, p.Info)
	if ended {
		title += "  – beendet, letzter Stand"
	}
	header = []string{paintLine(v.color, width-1, segment{bold, title}), ""}

	started := time.UnixMilli(p.Start).Format("02.01.2006 15:04:05")
	wrap("", "Gruppe: "+p.Group+"   Sprache: "+cmp.Or(p.Lang, "–")+"   Gestartet: "+started)
	peak := slices.Max(append([]float64{0}, p.CPUHist...))
	rows = append(rows, "",
		paintLine(v.color, width-1, segment{"", fmt.Sprintf("CPU %7s %% eines Kerns  ", num(p.CPU))}, segment{loadColor(p.CPU), bar(p.CPU, 10)},
			segment{"", "  "}, segment{loadColor(peak), spark(p.CPUHist, 100)}, segment{"", fmt.Sprintf("  Spitze %s %%", num(peak))}),
		paintLine(v.color, width-1, segment{"", fmt.Sprintf("RAM %9s %23s", size(p.Mem), "")}, segment{cyan, spark(p.MemHist, slices.Max(append([]float64{1}, p.MemHist...)))}))
	add("", "")
	add(dim, "Kommandozeile")
	wrap("  ", cmp.Or(p.Cmd, "ohne Administrator- oder root-Rechte nicht lesbar"))
	add("", "")
	if !p.NetKnown {
		add("", "Netzwerkverbindungen sind ohne Administrator- oder root-Rechte nicht lesbar.")
	} else {
		add(dim, "Lauscht auf")
		for _, l := range p.Listen {
			wrap("  ", l)
		}
		if len(p.Listen) == 0 {
			add("", "  –")
		}
		add("", "")
		add(dim, "Verbindungen (→ baut dieser Prozess auf, ← kommen herein)")
		for _, c := range p.Conns {
			text := fmt.Sprintf("%3d× %s", c.Count, c.Text)
			if c.IP != "" {
				if name := v.names.cached(c.IP); name != "" {
					text += " · " + name
				}
			}
			wrap("  ", text)
		}
		if len(p.Conns) == 0 {
			add("", "  –")
		}
	}
	return header, rows, "↑↓ Blättern  Enter oder Esc zurück  q Ende"
}

// visible liefert die Prozesse in der gewählten Sortierung und nennt die ausgeblendeten.
func (v *view) visible(snap Snapshot) (procs []Proc, hidden string) {
	helpers, scripts := 0, 0
	for _, p := range snap.Procs {
		switch {
		case p.Group == groupScripts && !v.scripts:
			scripts++
		case p.Helper && !v.helpers:
			helpers++
		default:
			procs = append(procs, p)
		}
	}
	var parts []string
	if helpers > 0 {
		parts = append(parts, fmt.Sprintf("%d Hilfsprozesse", helpers))
	}
	if scripts > 0 {
		parts = append(parts, fmt.Sprintf("%d Skripte ohne KI", scripts))
	}
	if parts != nil {
		hidden = "Ausgeblendet: " + strings.Join(parts, ", ")
	}
	switch sortNames[v.sort] {
	case "CPU":
		slices.SortStableFunc(procs, func(a, b Proc) int { return cmp.Compare(b.CPU, a.CPU) })
	case "Speicher":
		slices.SortStableFunc(procs, func(a, b Proc) int { return cmp.Compare(b.Mem, a.Mem) })
	}
	return procs, hidden
}

// render liefert Kopf und Prozesszeilen, jede höchstens width-1 Zeichen breit.
func render(snap Snapshot, v view, procs []Proc, hidden string, width int) (header, rows []string) {
	line := func(code, s string) string { return paintLine(v.color, width-1, segment{code, s}) }

	memPct := float64(snap.MemUsed) / float64(max(1, snap.MemTotal)) * 100
	header = append(header,
		line(bold, fmt.Sprintf("KI-Monitor "+version+"  %s   CPU gesamt %s %s %%   RAM %s %s von %s", snap.Host,
			bar(snap.CPU, 12), num(snap.CPU), bar(memPct, 12), size(snap.MemUsed), size(snap.MemTotal))))
	if snap.Error != "" {
		header = append(header, line(bold, "Messung fehlgeschlagen: "+snap.Error))
	}
	if !v.compact {
		header = append(header, renderGroups(snap, v.scripts, line)...)
	}

	// Feste Spalten zuerst, der Rest teilt sich auf Name, Netzwerk und Erkennung auf.
	const barWidth = 6
	histWidth := 12
	if width < 100 {
		histWidth = 0
	}
	free := width - 48 - barWidth - histWidth
	nameWidth := max(20, min(44, free*2/5))
	netWidth := max(12, min(60, (free-nameWidth)*3/5))
	title := fmt.Sprintf("%7s %-*s %-11s %6s %-*s %-*s %8s %-*s %s", "PID", nameWidth, "Prozess", "Sprache",
		"% Kern", barWidth, "CPU", histWidth, cut("Verlauf", histWidth), "RAM", netWidth, "Netzwerk", "Erkannt als")
	header = append(header, line(dim, hidden), line(dim, title))
	for i, p := range procs {
		name := p.Name
		if v.sort == 0 {
			name = strings.Repeat("  ", p.Depth) + name
		}
		code := ""
		if p.AI != "" {
			code = cyan
		}
		left := code
		if i == v.cursor {
			left = inverse
		}
		hist := p.CPUHist[max(0, len(p.CPUHist)-histWidth):]
		peak := slices.Max(append([]float64{0}, hist...))
		rows = append(rows, paintLine(v.color, width-1,
			segment{left, fmt.Sprintf("%7d %-*s %-11s", p.PID, nameWidth, cut(name, nameWidth), cut(p.Lang, 11))},
			segment{code, fmt.Sprintf(" %6s ", num(p.CPU))},
			segment{loadColor(p.CPU), bar(p.CPU, barWidth)},
			segment{loadColor(peak), fmt.Sprintf(" %*s", histWidth, spark(hist, 100))},
			segment{code, fmt.Sprintf(" %8s %-*s %s", size(p.Mem), netWidth, cut(p.Net, netWidth), p.Info)}))
	}
	return header, rows
}

func renderGroups(snap Snapshot, scripts bool, line func(code, s string) string) []string {
	out := []string{"", line(dim, fmt.Sprintf("%-32s %8s %7s %9s %12s  %s", "Gruppe", "Prozesse", "Kerne", "RAM", "Verbindungen", "CPU-Verlauf"))}
	for _, g := range snap.Groups {
		if g.Name == groupScripts && !scripts {
			continue
		}
		var values []float64
		for _, p := range snap.History[max(0, len(snap.History)-30):] {
			values = append(values, p.CPU[g.Name])
		}
		out = append(out, line("", fmt.Sprintf("%-32s %8d %7s %9s %12d  %s",
			g.Name, g.Procs, strings.Replace(fmt.Sprintf("%.2f", g.CPU/100), ".", ",", 1), size(g.Mem), g.Conns, spark(values, slices.Max(append([]float64{10}, values...))))))
	}
	return out
}

type segment struct{ code, text string }

// paintLine setzt eine Zeile aus Farbabschnitten zusammen und kürzt sie auf width sichtbare Zeichen.
func paintLine(color bool, width int, segments ...segment) string {
	var b strings.Builder
	for _, s := range segments {
		text := cut(s.text, width)
		width -= utf8.RuneCountInString(text)
		if color && s.code != "" {
			text = s.code + text + reset
		}
		b.WriteString(text)
	}
	return b.String()
}

func loadColor(pct float64) string {
	switch {
	case pct >= 90:
		return red
	case pct >= 50:
		return yellow
	}
	return green
}

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	if n <= 0 {
		return ""
	}
	return string([]rune(s)[:n-1]) + "…"
}

func num(f float64) string {
	return strings.Replace(fmt.Sprintf("%.1f", f), ".", ",", 1)
}

func size(b uint64) string {
	if b >= 1<<30 {
		return num(float64(b)/(1<<30)) + " GB"
	}
	return fmt.Sprintf("%d MB", (b+1<<19)>>20)
}

func bar(pct float64, width int) string {
	halves := max(0, min(2*width, int(pct/100*float64(2*width)+0.5)))
	s := strings.Repeat("█", halves/2) + strings.Repeat("▌", halves%2)
	return s + strings.Repeat("░", width-halves/2-halves%2)
}

// spark zeichnet einen Verlauf; top ist der Wert für volle Höhe.
func spark(values []float64, top float64) string {
	levels := []rune("▁▂▃▄▅▆▇█")
	var b strings.Builder
	for _, v := range values {
		b.WriteRune(levels[int(min(1, v/top)*float64(len(levels)-1)+0.5)])
	}
	return b.String()
}
