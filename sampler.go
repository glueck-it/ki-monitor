package main

import (
	"cmp"
	"math"
	"net/netip"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	groupDB      = "Datenbanken"
	groupScripts = "Skripte ohne KI"
	maxHistory   = 150
	maxProcHist  = 60
	maxEvents    = 200
	maxEnded     = 300 // beendete Verbindungen
	maxCmd       = 1000
)

// Was die Plattformdateien (proc_windows.go, proc_linux.go) liefern.
type rawProc struct {
	PID, PPID int
	Name      string
	CPU       time.Duration // verbrauchte Rechenzeit seit Start
	Mem       uint64        // privater Arbeitsspeicher in Byte
	Start     int64         // Unix-Millisekunden
}

type sysInfo struct {
	Busy, Total       uint64 // CPU-Zeit in beliebiger, gleicher Einheit
	MemUsed, MemTotal uint64
}

// Was die Ansichten bekommen.
type Proc struct {
	PID      int       `json:"pid"`
	Depth    int       `json:"depth"`
	Name     string    `json:"name"`
	Cmd      string    `json:"cmd"`
	AI       string    `json:"ai,omitempty"` // gesetzt, wenn der Prozess selbst ein KI-Programm oder Editor ist
	Form     string    `json:"form,omitempty"`
	Model    string    `json:"model,omitempty"`
	Group    string    `json:"group"`
	Lang     string    `json:"lang,omitempty"`
	DB       string    `json:"db,omitempty"`
	DBGuess  bool      `json:"dbGuess,omitempty"` // nur am Port erkannt
	Helper   bool      `json:"helper,omitempty"`
	CPU      float64   `json:"cpu"` // 100 = ein Kern voll ausgelastet, mehrere Kerne entsprechend mehr
	Mem      uint64    `json:"mem"`
	CPUHist  []float64 `json:"cpuHist"`
	MemHist  []float64 `json:"memHist"` // in MB
	Start    int64     `json:"start"`
	Info     string    `json:"info"`     // erkannt als
	Net      string    `json:"net"`      // Kurzfassung der Verbindungen
	NetKnown bool      `json:"netKnown"` // false: Verbindungen ohne Rechte nicht lesbar
	Listen   []string  `json:"listen"`
	Conns    []Conn    `json:"conns"`

	key    procKey
	links  []liveConn
	parent int // Index des nächsten angezeigten Vorfahren, -1 = keiner
}

type Group struct {
	Name  string  `json:"name"`
	Procs int     `json:"procs"`
	CPU   float64 `json:"cpu"`
	Mem   uint64  `json:"mem"`
	Conns int     `json:"conns"`
}

// Point ist eine Messung im Verlauf der Gruppen.
type Point struct {
	T     int64              `json:"t"`
	CPU   map[string]float64 `json:"cpu"`
	Conns map[string]int     `json:"conns"` // offene Verbindungen
	Rate  map[string]float64 `json:"rate"`  // empfangen und gesendet, Byte je Sekunde
	AI    AILoad             `json:"ai"`
}

// AILoad fasst alle KI-Programme zusammen. Beim Netz zählt nur, was den Rechner verlässt; Verbindungen zwischen
// zwei KI-Programmen auf demselben Rechner stünden sonst doppelt in der Summe.
type AILoad struct {
	CPU   float64 `json:"cpu"`
	Conns int     `json:"conns"`
	Rate  float64 `json:"rate"`
}

func isAIGroup(name string) bool { return name != groupDB && name != groupScripts }

type Event struct {
	T      int64  `json:"t"`
	Start  bool   `json:"start"`
	PID    int    `json:"pid"`
	Name   string `json:"name"`
	Group  string `json:"group"`
	Parent string `json:"parent,omitempty"`
	Cmd    string `json:"cmd"`
}

type Snapshot struct {
	T        int64   `json:"t"`
	Interval int64   `json:"interval"` // Millisekunden zwischen zwei Messungen
	Version  string  `json:"version"`
	Host     string  `json:"host"`
	OS       string  `json:"os"`
	Cores    int     `json:"cores"`
	CPU      float64 `json:"cpu"` // Prozent der gesamten Rechenleistung
	MemUsed  uint64  `json:"memUsed"`
	MemTotal uint64  `json:"memTotal"`
	Total    int     `json:"total"` // alle Prozesse des Rechners
	Procs    []Proc  `json:"procs"` // in Baumreihenfolge
	Groups   []Group `json:"groups"`
	History  []Point `json:"history"`
	Events   []Event `json:"events"` // neueste zuerst
	Links    []Link  `json:"links"`  // offene und zuletzt beendete Verbindungen
	Error    string  `json:"error,omitempty"`
}

type procKey struct {
	pid   int
	start int64
}

type meta struct {
	name, cmd, model string
	class
}

type Sampler struct {
	interval time.Duration

	names resolver

	mu  sync.Mutex
	cur Snapshot

	// Ab hier nur von der Mess-Goroutine benutzt.
	prevAt  time.Time
	prevSys sysInfo
	prevCPU map[procKey]time.Duration
	metas   map[procKey]meta
	shown   map[procKey]Proc
	history []Point
	events  []Event
	links   linkTracker
}

func newSampler(interval time.Duration) *Sampler {
	// Leere Listen statt nil, denn nil käme im Browser als null an.
	return &Sampler{interval: interval, metas: map[procKey]meta{}, history: []Point{}, events: []Event{}}
}

// start misst zweimal kurz hintereinander, damit die erste Anzeige schon CPU-Werte hat, und misst dann laufend.
func (s *Sampler) start() error {
	if err := s.sample(); err != nil {
		return err
	}
	time.Sleep(300 * time.Millisecond)
	if err := s.sample(); err != nil {
		return err
	}
	go func() {
		for range time.Tick(s.interval) {
			if err := s.sample(); err != nil {
				s.mu.Lock()
				s.cur.Error = err.Error()
				s.mu.Unlock()
			}
		}
	}()
	return nil
}

func (s *Sampler) snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur
}

func (s *Sampler) sample() error {
	raws, err := readProcs()
	if err != nil {
		return err
	}
	sys, err := readSystem()
	if err != nil {
		return err
	}
	conns, err := readConns(raws)
	if err != nil {
		return err
	}
	now := time.Now()
	first := s.prevAt.IsZero()

	metas := make(map[procKey]meta, len(raws))
	cpuNow := make(map[procKey]time.Duration, len(raws))
	cpu := make(map[procKey]float64, len(raws))
	elapsed := now.Sub(s.prevAt).Seconds()
	for _, r := range raws {
		k := procKey{r.PID, r.Start}
		m, ok := s.metas[k]
		// Unter Linux ersetzt sich ein frisch abgezweigter Prozess kurz nach dem Start durch das eigentliche
		// Programm; deshalb werden junge Prozesse neu gelesen.
		if !ok || now.UnixMilli()-r.Start < 5000 {
			m = readMeta(r)
		}
		metas[k] = m
		cpuNow[k] = r.CPU
		prev, known := s.prevCPU[k]
		if !first && (known || r.Start >= s.prevAt.UnixMilli()) {
			cpu[k] = min(100*float64(runtime.NumCPU()), max(0, (r.CPU-prev).Seconds()/elapsed*100))
		}
	}

	procs := buildProcs(raws, metas, conns, cpu, s.shown)
	groups := buildGroups(procs)
	s.links.update(procs, now.UnixMilli(), elapsed, first)
	if !first {
		for i := range procs {
			p, old := &procs[i], s.shown[procs[i].key]
			p.CPUHist = appendHist(old.CPUHist, math.Round(p.CPU*10)/10)
			p.MemHist = appendHist(old.MemHist, float64(p.Mem>>20))
		}
		s.recordEvents(procs, now.UnixMilli())
		p := Point{T: now.UnixMilli(), CPU: map[string]float64{}, Conns: map[string]int{}}
		p.Rate, p.AI.Conns, p.AI.Rate = s.links.load()
		for _, g := range groups {
			p.CPU[g.Name], p.Conns[g.Name] = g.CPU, g.Conns
			if isAIGroup(g.Name) {
				p.AI.CPU += g.CPU
			}
		}
		s.history = append(s.history, p)
		s.history = s.history[max(0, len(s.history)-maxHistory):]
	}
	s.shown = make(map[procKey]Proc, len(procs))
	for _, p := range procs {
		s.shown[p.key] = p
	}

	host, _ := os.Hostname()
	snap := Snapshot{
		T: now.UnixMilli(), Interval: s.interval.Milliseconds(), Version: version, Host: host, OS: runtime.GOOS, Cores: runtime.NumCPU(),
		MemUsed: sys.MemUsed, MemTotal: sys.MemTotal, Total: len(raws),
		Procs: procs, Groups: groups,
		History: slices.Clone(s.history), Events: slices.Clone(s.events), Links: s.links.links(),
	}
	if d := sys.Total - s.prevSys.Total; !first && d > 0 {
		snap.CPU = float64(sys.Busy-s.prevSys.Busy) / float64(d) * 100
	}
	s.prevAt, s.prevSys, s.prevCPU, s.metas = now, sys, cpuNow, metas

	s.mu.Lock()
	s.cur = snap
	s.mu.Unlock()
	return nil
}

// appendHist legt eine neue Liste an, weil die alte noch in ausgelieferten Momentaufnahmen steckt.
func appendHist(old []float64, v float64) []float64 {
	return append(slices.Clone(old[max(0, len(old)-maxProcHist+1):]), v)
}

func readMeta(r rawProc) meta {
	cmd, names := readCmd(r)
	cmd, names[0] = printable(cmd), printable(names[0])
	m := meta{name: names[0], cmd: cmd, class: classify(names, cmd)}
	if arg := modelArg(m.class, cmd); arg != "" {
		m.model = modelLabel(arg)
	}
	if r := []rune(m.cmd); len(r) > maxCmd {
		m.cmd = string(r[:maxCmd]) + "…"
	}
	return m
}

// printable entfernt Steuerzeichen; ein Prozessname könnte sonst das Terminal steuern.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, s)
}

// buildProcs wählt die anzuzeigenden Prozesse aus und bringt sie in Baumreihenfolge. Angezeigt werden
// KI-Programme mit allen Nachfahren, Skriptprozesse und Datenbanken. shown ist die vorige Auswahl: Endet eine Shell
// zwischen KI und Skript, reißt die Kette, und nur daraus ist noch bekannt, wohin das Skript gehört.
func buildProcs(raws []rawProc, metas map[procKey]meta, conns netTable, cpu map[procKey]float64, shown map[procKey]Proc) []Proc {
	byPID := make(map[int]rawProc, len(raws))
	for _, r := range raws {
		byPID[r.PID] = r
	}
	// parentOf schützt vor wiederverwendeten Prozessnummern: Ein Elternprozess ist nie jünger als sein Kind.
	parentOf := func(r rawProc) (rawProc, bool) {
		p, ok := byPID[r.PPID]
		return p, ok && p.PID != r.PID && p.Start <= r.Start
	}
	// ancestors ruft visit für r und seine Vorfahren auf, bis visit true liefert.
	ancestors := func(r rawProc, visit func(rawProc) bool) {
		for ok, steps := true, 0; ok && steps < 200; steps++ {
			if visit(r) {
				return
			}
			r, ok = parentOf(r)
		}
	}

	// Beide Enden einer Verbindung innerhalb des Rechners stehen in der Tabelle, nur vertauscht.
	owner := map[[2]netip.AddrPort]int{}
	for pid, list := range conns.byPID {
		for _, c := range list {
			owner[[2]netip.AddrPort{c.Local, c.Remote}] = pid
		}
	}
	peerOf := func(c rawConn) (peerInfo, bool) {
		pid, ok := owner[[2]netip.AddrPort{c.Remote, c.Local}]
		r := byPID[pid]
		m := metas[procKey{pid, r.Start}]
		return peerInfo{pid, m.name, m.DB}, ok
	}

	var procs []Proc
	index := map[int]int{}
	for _, r := range raws {
		k := procKey{r.PID, r.Start}
		m := metas[k]
		p := Proc{
			PID: r.PID, Name: m.name, Cmd: m.cmd, AI: m.AI, Model: m.model, Lang: m.Lang, DB: m.DB, Helper: m.Helper,
			CPU: cpu[k], Mem: r.Mem, Start: r.Start, key: k, parent: -1,
		}
		var list []rawConn
		list, p.NetKnown = conns.byPID[r.PID]
		for _, c := range list {
			if db := dbPorts[c.Local.Port()]; c.Listen && db != "" && p.DB == "" {
				p.DB, p.DBGuess = db, true
			}
		}

		// Die Gruppe ist das nächste KI-Programm in der Kette aus Prozess und Vorfahren.
		var chain []class
		ancestors(r, func(a rawProc) bool {
			chain = append(chain, metas[procKey{a.PID, a.Start}].class)
			return false
		})
		if i := slices.IndexFunc(chain, func(c class) bool { return c.AI != "" }); i >= 0 {
			form := formOf(chain[i], chain[i+1:])
			p.Group = chain[i].AI + " (" + form + ")"
			if i == 0 {
				p.Form = form
			}
		} else {
			ancestors(r, func(a rawProc) bool {
				if g := shown[procKey{a.PID, a.Start}].Group; isAIGroup(g) {
					p.Group = g
				}
				return p.Group != ""
			})
		}
		if p.Group == "" {
			switch {
			case p.Model != "": // unbekanntes Programm, das ein Modell geladen hat
				p.AI, p.Form = strings.TrimSuffix(p.Name, ".exe"), formServer
				p.Group = p.AI + " (" + formServer + ")"
			case p.DB != "":
				p.Group = groupDB
			case p.Lang != "":
				p.Group = groupScripts
			default:
				continue
			}
		}
		var ports []string
		ports, p.Listen = describeListen(list)
		p.links = describeConns(list, conns.listening, peerOf)
		p.Conns = mergeConns(p.links)
		p.Net = netSummary(p.Conns, ports)
		if !p.NetKnown {
			p.Net = "nicht lesbar"
		}
		p.Info = describeProc(p)
		index[r.PID] = len(procs)
		procs = append(procs, p)
	}

	for i := range procs {
		ancestors(byPID[procs[i].PID], func(a rawProc) bool {
			j, ok := index[a.PID]
			if ok && j != i {
				procs[i].parent = j
			}
			return ok && j != i
		})
	}
	return treeOrder(procs)
}

// describeProc nennt, als was ein Prozess erkannt wurde.
func describeProc(p Proc) string {
	var parts []string
	if p.AI != "" {
		parts = append(parts, p.AI+" ("+p.Form+")")
	}
	if p.Model != "" {
		parts = append(parts, "Modell "+p.Model)
	}
	if p.DBGuess {
		parts = append(parts, "vermutlich Datenbank "+p.DB)
	} else if p.DB != "" {
		parts = append(parts, "Datenbank "+p.DB)
	}
	return strings.Join(parts, " · ")
}

// treeOrder sortiert Geschwister nach dem Speicher ihres Teilbaums; Bäume mit KI stehen oben.
func treeOrder(procs []Proc) []Proc {
	children := map[int][]int{}
	for i, p := range procs {
		children[p.parent] = append(children[p.parent], i)
	}
	mem := make([]uint64, len(procs))
	hasAI := make([]bool, len(procs))
	var sum func(i int)
	sum = func(i int) {
		mem[i], hasAI[i] = procs[i].Mem, procs[i].AI != ""
		for _, c := range children[i] {
			sum(c)
			mem[i] += mem[c]
			hasAI[i] = hasAI[i] || hasAI[c]
		}
	}
	for _, i := range children[-1] {
		sum(i)
	}
	out := make([]Proc, 0, len(procs))
	var walk func(parent, depth int)
	walk = func(parent, depth int) {
		list := children[parent]
		slices.SortFunc(list, func(a, b int) int {
			if hasAI[a] != hasAI[b] {
				if hasAI[a] {
					return -1
				}
				return 1
			}
			return cmp.Or(cmp.Compare(mem[b], mem[a]), cmp.Compare(procs[a].PID, procs[b].PID))
		})
		at := len(out)
		for _, i := range list {
			p := procs[i]
			p.Depth = depth
			p.parent = at - 1
			out = append(out, p)
			walk(i, depth+1)
		}
	}
	walk(-1, 0)
	return out
}

// buildGroups summiert je Gruppe. Jeder Prozess gehört zu genau einer, die Summen überschneiden sich also nicht.
func buildGroups(procs []Proc) []Group {
	idx := map[string]int{}
	groups := []Group{}
	for _, p := range procs {
		i, ok := idx[p.Group]
		if !ok {
			i = len(groups)
			idx[p.Group] = i
			groups = append(groups, Group{Name: p.Group})
		}
		g := &groups[i]
		g.Procs++
		g.CPU += p.CPU
		g.Mem += p.Mem
		for _, c := range p.Conns {
			g.Conns += c.Count
		}
	}
	// Erst die KI-Programme nach Namen, dann Datenbanken, dann Skripte ohne KI.
	rank := func(name string) int {
		return slices.Index([]string{groupDB, groupScripts}, name)
	}
	slices.SortFunc(groups, func(a, b Group) int {
		return cmp.Or(cmp.Compare(rank(a.Name), rank(b.Name)), cmp.Compare(a.Name, b.Name))
	})
	return groups
}

func (s *Sampler) recordEvents(procs []Proc, now int64) {
	fresh := []Event{}
	add := func(p Proc, start bool, parent string) {
		if !p.Helper {
			fresh = append(fresh, Event{T: now, Start: start, PID: p.PID, Name: p.Name, Group: p.Group, Parent: parent, Cmd: p.Cmd})
		}
	}
	alive := make(map[procKey]bool, len(procs))
	for _, p := range procs {
		alive[p.key] = true
		if _, known := s.shown[p.key]; !known {
			parent := ""
			if p.parent >= 0 {
				parent = procs[p.parent].Name
			}
			add(p, true, parent)
		}
	}
	for k, p := range s.shown {
		if !alive[k] {
			add(p, false, "")
		}
	}
	s.events = append(fresh, s.events...)
	s.events = s.events[:min(len(s.events), maxEvents)]
}
