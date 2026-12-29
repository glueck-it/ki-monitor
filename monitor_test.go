package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		name, cmd string
		want      class
	}{
		{"claude.exe", `C:\Users\x\.vscode\extensions\anthropic.claude-code-2.1.358\claude.exe`, class{AI: "Claude Code", Form: "VS Code"}},
		{"claude.exe", `"C:\Program Files\WindowsApps\Claude_20.3\app\claude.exe" --type=gpu-process`, class{AI: "Claude Desktop", Form: formDesktop}},
		{"claude.exe", `C:\Users\x\AppData\Local\Claude-Data\claude_x\claude-code\2.1.358\30b\claude.exe`, class{AI: "Claude Code", Form: "Claude Desktop"}},
		{"claude", `/home/x/.local/bin/claude`, class{AI: "Claude Code"}},
		{"Code.exe", ``, class{AI: "VS Code", Form: formEditor}},
		{"node", `/home/x/.vscode-server/bin/abc/node out/server-main.js`, class{AI: "VS Code", Form: formEditor, Lang: "Node.js"}},
		{"Antigravity.exe", `C:\x\Antigravity.exe C:\y\dist\mcp_entry.cjs`, class{AI: "Antigravity", Form: formEditor, Lang: "Node.js"}},
		{"node.exe", `node C:\npm\node_modules\@openai\codex\bin\codex.js`, class{AI: "Codex", Lang: "Node.js"}},
		{"node.exe", `node server.js`, class{Lang: "Node.js"}},
		{"cmd.exe", `cmd /c node_modules\@openai\codex\bin\codex.js`, class{Lang: "CMD"}}, // ruft Codex nur auf
		{"python3.12", `/usr/bin/python3 -m aider --model gpt`, class{AI: "Aider", Lang: "Python"}},
		{"python3", `python3 /home/x/raider.py`, class{Lang: "Python"}},
		{"php-fpm8.2", ``, class{Lang: "PHP"}},
		{"pwsh.exe", ``, class{Lang: "PowerShell"}},
		{"postgres", `postgres: checkpointer`, class{DB: "PostgreSQL"}},
		{"java", `java -cp x org.elasticsearch.bootstrap.Elasticsearch`, class{Lang: "Java", DB: "Elasticsearch"}},
		{"conhost.exe", ``, class{Helper: true}},
		{"notepad.exe", `notepad claude.js`, class{}},
		{"strata-desktop.exe", ``, class{AI: "Strata", Form: formDesktop}},
		{"strata-vision.exe", ``, class{AI: "Strata", Form: formServer}},
		{"python.exe", `C:\Programs\Strata\control\python\python.exe -m strata_control.runtime --host app-1`, class{AI: "Strata", Form: formServer, Lang: "Python"}},
		{"python3", `python3 /home/x/strata_control_test/a.py`, class{Lang: "Python"}},
		{"Jan-Desktop", ``, class{AI: "Jan", Form: formDesktop}},
		{"koboldcpp-linux-x64", ``, class{AI: "KoboldCpp", Form: formServer}},
		{"local-ai-v5.3.1-linux-amd64", ``, class{AI: "LocalAI", Form: formServer}},
		{"Inference.Service.Agent.exe", ``, class{AI: "Foundry Local", Form: formServer}},
		{"com.docker.llama-server.exe", ``, class{AI: "Docker Model Runner", Form: formServer}},
		{"chat.exe", `"C:\Users\x\gpt4all\bin\chat.exe"`, class{AI: "GPT4All", Form: formDesktop}},
		{"chat.exe", `C:\x\chat.exe`, class{}},
		{"python", `/opt/text-generation-webui/installer_files/env/bin/python server.py --api`, class{AI: "TextGen", Form: formServer, Lang: "Python"}},
		{"python", `python -m sglang.launch_server --model-path x`, class{AI: "SGLang", Form: formServer, Lang: "Python"}},
	}
	for _, tt := range tests {
		if got := classify([]string{tt.name}, tt.cmd); got != tt.want {
			t.Errorf("%s %s: %+v, erwartet %+v", tt.name, tt.cmd, got, tt.want)
		}
	}
	// Linux: Der Hauptname sagt nichts, die Programmdatei schon.
	if got := classify([]string{"worker", "node"}, ""); got.Lang != "Node.js" {
		t.Errorf("Programmdatei nicht berücksichtigt: %+v", got)
	}
}

func TestForm(t *testing.T) {
	claude, shell := class{AI: "Claude Code"}, class{Lang: "PowerShell"}
	code := class{AI: "VS Code", Form: formEditor}
	for _, tt := range []struct {
		what  string
		c     class
		chain []class
		want  string
	}{
		{"direkt gestartet", claude, nil, formCLI},
		{"im Terminal von VS Code", claude, []class{shell, code}, formCLI},
		{"von VS Code gestartet", class{AI: "Copilot"}, []class{{}, code}, "VS Code"},
		{"Unterprozess erbt", claude, []class{{AI: "Claude Code", Form: "Claude Desktop"}}, "Claude Desktop"},
		{"npm-Starter", class{AI: "Codex"}, []class{{AI: "Codex", Lang: "Node.js"}, {Lang: "CMD"}, code}, formCLI},
	} {
		if got := formOf(tt.c, tt.chain); got != tt.want {
			t.Errorf("%s: %q, erwartet %q", tt.what, got, tt.want)
		}
	}
}

func TestModel(t *testing.T) {
	for _, tt := range []struct {
		c         class
		cmd, want string
	}{
		{class{AI: "Claude Code"}, `claude.exe --model claude-opus-5-6 -p`, "claude-opus-5-6"},
		{class{AI: "llama.cpp"}, `llama-server -m "C:\a b\x.gguf" -c 4`, `C:\a b\x.gguf`},
		{class{AI: "Aider"}, `python -m aider`, ""}, // -m ist hier das Python-Modul
		{class{AI: "Strata"}, `strata.exe --serve --pack D:\p --native D:\m\Qwen-00001-of-00002.gguf --ple-gguf D:\m\b.gguf`, `D:\m\Qwen-00001-of-00002.gguf`},
		{class{}, `neuer-server --model "/a b/x.GGUF"`, "/a b/x.GGUF"},
		{class{}, `curl -o x.gguf https://example.org/x.gguf`, ""},
		{class{}, `werkzeug --model fast`, ""},
		{class{Lang: "Bash"}, `bash -c "llama-server -m x.gguf"`, ""}, // ruft nur auf
	} {
		if got := modelArg(tt.c, tt.cmd); got != tt.want {
			t.Errorf("%s: %q", tt.cmd, got)
		}
	}
	if got := modelLabel(`D:\m\Qwen3.8-IQ3_S-00001-of-00002.gguf`); got != "Qwen3.8-IQ3_S" {
		t.Errorf("GGUF-Modell: %q", got)
	}
	dir := t.TempDir()
	m := filepath.Join(dir, "manifests", "registry.ollama.ai", "library", "gemma")
	os.MkdirAll(m, 0o755)
	os.WriteFile(filepath.Join(m, "4b"), []byte(`{"layers":[{"mediaType":"application/vnd.ollama.image.model","digest":"sha256:abc"}]}`), 0o644)
	if got := modelLabel(filepath.Join(dir, "blobs", "sha256-abc")); got != "gemma:4b" {
		t.Errorf("Ollama-Modell: %q", got)
	}
}

// build ruft buildProcs mit Prozessen auf, deren Name zugleich die Kommandozeile ist.
func build(raws []rawProc, conns map[int][]rawConn) []Proc {
	table := netTable{conns, map[uint16]bool{}}
	for _, list := range conns {
		for _, c := range list {
			if c.Listen {
				table.listening[c.Local.Port()] = true
			}
		}
	}
	metas := map[procKey]meta{}
	for _, r := range raws {
		metas[procKey{r.PID, r.Start}] = meta{name: r.Name, class: classify([]string{r.Name}, "")}
	}
	return buildProcs(raws, metas, table, nil, nil)
}

func TestTree(t *testing.T) {
	procs := build([]rawProc{
		{PID: 1, Name: "explorer.exe", Start: 1},
		{PID: 2, PPID: 1, Name: "claude.exe", Start: 2, Mem: 10},
		{PID: 3, PPID: 2, Name: "git.exe", Start: 3, Mem: 5},   // ohne Sprache, aber Kind einer KI
		{PID: 4, PPID: 3, Name: "php.exe", Start: 4, Mem: 1},   // Enkel
		{PID: 5, PPID: 1, Name: "node.exe", Start: 5, Mem: 99}, // ohne KI
		{PID: 6, PPID: 2, Name: "cmd.exe", Start: 1},           // älter als 2: Nummer wurde neu vergeben
		{PID: 7, PPID: 1, Name: "postgres.exe", Start: 7},
		{PID: 8, PPID: 5, Name: "tool.exe", Start: 8}, // weder KI noch Skript
		{PID: 9, PPID: 8, Name: "python.exe", Start: 9},
	}, nil)
	var got []string
	for _, p := range procs {
		parent := "-"
		if p.parent >= 0 {
			parent = procs[p.parent].Name
		}
		got = append(got, strings.Repeat(">", p.Depth)+p.Name+"|"+p.Group+"|"+parent)
	}
	want := []string{
		"claude.exe|Claude Code (CLI)|-", ">git.exe|Claude Code (CLI)|claude.exe", ">>php.exe|Claude Code (CLI)|git.exe",
		"node.exe|Skripte ohne KI|-", ">python.exe|Skripte ohne KI|node.exe",
		"cmd.exe|Skripte ohne KI|-", "postgres.exe|Datenbanken|-",
	}
	if !slices.Equal(got, want) {
		t.Errorf("\n%s\nerwartet\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	groups := buildGroups(procs)
	if len(groups) != 3 || groups[0].Name != "Claude Code (CLI)" || groups[0].Mem != 16 || groups[1].Name != groupDB {
		t.Errorf("Gruppen: %+v", groups)
	}
}

// Endet die Shell zwischen KI und Skript, bleibt das Skript samt neuen Kindern bei der KI.
func TestOrphanKeepsGroup(t *testing.T) {
	claude := rawProc{PID: 1, Name: "claude", Start: 1}
	bash := rawProc{PID: 2, PPID: 1, Name: "bash", Start: 2}
	php := rawProc{PID: 3, PPID: 2, Name: "php", Start: 3}
	child := rawProc{PID: 4, PPID: 3, Name: "sort", Start: 4}
	other := rawProc{PID: 5, PPID: 9, Name: "node", Start: 5}
	metas := map[procKey]meta{}
	for _, r := range []rawProc{claude, bash, php, child, other} {
		metas[procKey{r.PID, r.Start}] = meta{name: r.Name, class: classify([]string{r.Name}, "")}
	}
	shown := map[procKey]Proc{}
	for _, p := range buildProcs([]rawProc{claude, bash, php, other}, metas, netTable{}, nil, nil) {
		shown[p.key] = p
	}
	groups := map[string]string{}
	for _, p := range buildProcs([]rawProc{claude, php, child, other}, metas, netTable{}, nil, shown) {
		groups[p.Name] = p.Group
	}
	if groups["php"] != "Claude Code (CLI)" || groups["sort"] != "Claude Code (CLI)" || groups["node"] != groupScripts {
		t.Errorf("%v", groups)
	}
}

// TestUnknownModelServer: Ein unbekanntes Programm mit geladenem Modell bildet eine eigene Gruppe, unter einem
// KI-Programm bleibt es dagegen in dessen Gruppe.
func TestUnknownModelServer(t *testing.T) {
	metas := map[procKey]meta{
		{1, 1}: {name: "neuer-server.exe", model: "x.gguf"},
		{2, 1}: {name: "claude.exe", class: class{AI: "Claude Code", Form: formCLI}},
		{3, 2}: {name: "python.exe", model: "x.gguf", class: class{Lang: "Python"}},
	}
	raws := []rawProc{{PID: 1, Start: 1}, {PID: 2, Start: 1}, {PID: 3, PPID: 2, Start: 2}}
	groups := map[int]string{}
	for _, p := range buildProcs(raws, metas, netTable{}, nil, nil) {
		groups[p.PID] = p.Group
	}
	if groups[1] != "neuer-server (Modell-Server)" || groups[3] != "Claude Code (CLI)" {
		t.Errorf("Gruppen: %v", groups)
	}
}

func TestDatabaseByPort(t *testing.T) {
	at := netip.MustParseAddrPort
	procs := build([]rawProc{{PID: 1, Name: "docker-proxy"}, {PID: 2, Name: "php"}, {PID: 3, Name: "bash"}}, map[int][]rawConn{
		1: {{Local: at("0.0.0.0:3306"), Listen: true}},
		2: {{Local: at("127.0.0.1:50000"), Remote: at("127.0.0.1:5432")}, {Local: at("10.0.0.2:50001"), Remote: at("1.1.1.1:443")}},
	})
	byPID := map[int]Proc{}
	for _, p := range procs {
		byPID[p.PID] = p
	}
	if p := byPID[1]; p.DB != "MySQL/MariaDB" || !p.DBGuess || p.Group != groupDB {
		t.Errorf("lauschender Prozess: %+v", p)
	}
	if p := byPID[2]; p.DB != "" || p.Net != "→ PostgreSQL?, HTTPS" {
		t.Errorf("Client: %+v", p)
	}
	if byPID[3].NetKnown {
		t.Error("fehlende Verbindungsdaten müssen als unbekannt gelten")
	}
}

func TestEvents(t *testing.T) {
	s := newSampler(time.Second)
	a, b := Proc{PID: 1, Name: "a", key: procKey{1, 1}, parent: -1}, Proc{PID: 2, Name: "b", key: procKey{2, 2}, parent: 0}
	s.shown = map[procKey]Proc{a.key: a}
	s.recordEvents([]Proc{a, b}, 10)
	s.shown[b.key] = b
	s.recordEvents([]Proc{a}, 20)
	if len(s.events) != 2 || s.events[0].Start || s.events[0].PID != 2 || !s.events[1].Start || s.events[1].Parent != "a" {
		t.Errorf("%+v", s.events)
	}
}

// Misst den Testprozess selbst: echte Systemabfrage auf der Plattform, auf der der Test läuft.
func TestRealSystem(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	client, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	raws, err := readProcs()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(raws, func(r rawProc) bool { return r.PID == os.Getpid() })
	if i < 0 {
		t.Fatal("eigener Prozess fehlt")
	}
	me := raws[i]
	if me.PPID != os.Getppid() || me.Mem < 1<<20 || time.Since(time.UnixMilli(me.Start)).Abs() > 5*time.Minute {
		t.Errorf("%+v", me)
	}
	if cmd, _ := readCmd(me); !strings.Contains(cmd, baseName(os.Args[0])) {
		t.Errorf("Kommandozeile: %q", cmd)
	}
	conns, err := readConns(raws)
	if err != nil {
		t.Fatal(err)
	}
	var listen, established bool
	for _, c := range conns.byPID[me.PID] {
		listen = listen || c.Listen && c.Local.String() == ln.Addr().String()
		established = established || !c.Listen && c.Local.String() == client.LocalAddr().String() && c.Remote.String() == ln.Addr().String()
	}
	if !listen || !established {
		t.Errorf("Verbindungen: %+v", conns.byPID[me.PID])
	}

	// Ein Kern voll ausgelastet muss als 1/Kernzahl ankommen.
	busy := time.Now()
	for time.Since(busy) < time.Second {
	}
	again, err := readProcs()
	if err != nil {
		t.Fatal(err)
	}
	i = slices.IndexFunc(again, func(r rawProc) bool { return r.PID == me.PID })
	if used := again[i].CPU - me.CPU; used < 500*time.Millisecond || used > 2*time.Second {
		t.Errorf("CPU-Zeit nach 1 s Volllast: %v (%d Kerne)", used, runtime.NumCPU())
	}
	if sys, err := readSystem(); err != nil || sys.Busy >= sys.Total || sys.MemUsed >= sys.MemTotal || sys.MemUsed == 0 {
		t.Errorf("%+v %v", sys, err)
	}
}

// Auf einem ruhigen Rechner sind Listen leer; null würde die Seite abbrechen lassen.
func TestNoNull(t *testing.T) {
	s := newSampler(time.Second)
	s.recordEvents(nil, 1)
	data, err := json.Marshal(Snapshot{Procs: treeOrder(nil), Groups: buildGroups(nil), History: s.history, Events: s.events, Links: s.links.links()})
	if err != nil || strings.Contains(string(data), "null") {
		t.Errorf("%v %s", err, data)
	}
}

func TestServerToken(t *testing.T) {
	quits := 0
	h := newHandler(newSampler(time.Second), "geheim", "start-einmal", func() { quits++ })
	post := func(path, token string) int {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		r.Header.Set("X-Token", token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if post("/api/quit", "falsch") != 403 || post("/api/quit", "start-einmal") != 403 || quits != 0 || post("/api/quit", "geheim") != 200 || quits != 1 {
		t.Errorf("Beenden: %d Aufrufe", quits)
	}
	if a, b, c := post("/api/login", "geheim"), post("/api/login", "start-einmal"), post("/api/login", "start-einmal"); a != 403 || b != 200 || c != 403 {
		t.Errorf("Einmalschlüssel: %d %d %d", a, b, c)
	}
	get := func(path, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("X-Token", token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for token, want := range map[string]int{"": 403, "falsch": 403, "geheim": 200} {
		if got := get("/api/snapshot", token).Code; got != want {
			t.Errorf("Schlüssel %q: %d", token, got)
		}
	}
	if w := get("/", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "app.js") {
		t.Errorf("Startseite: %d", w.Code)
	}
}

func TestPrintable(t *testing.T) {
	if got := printable("a\x1b[2Jb\n"); got != "a [2Jb " {
		t.Errorf("%q", got)
	}
}

func TestConnections(t *testing.T) {
	at := netip.MustParseAddrPort
	db, dbClient := at("127.0.0.1:6000"), at("127.0.0.1:50000") // PostgreSQL auf unüblichem Port
	https := rawConn{Local: at("10.0.0.2:1"), Remote: at("[2607:6bc0::10]:443")}
	https2 := https
	https2.Local = at("10.0.0.2:2")
	procs := build([]rawProc{{PID: 1, Name: "postgres"}, {PID: 2, Name: "php"}}, map[int][]rawConn{
		1: {{Local: db, Listen: true}, {Local: db, Remote: dbClient}},
		2: {https, https2, {Local: dbClient, Remote: db}, {Local: at("10.0.0.2:3"), Remote: at("192.0.2.1:7777")}, {Local: at("0.0.0.0:8080"), Listen: true}},
	})
	byPID := map[int]Proc{procs[0].PID: procs[0], procs[1].PID: procs[1]}
	php := byPID[2]
	if php.Net != "→ PostgreSQL, 2× Anthropic, Port 7777  lauscht 8080" {
		t.Errorf("Kurzform: %q", php.Net)
	}
	var texts []string
	for _, c := range php.Conns {
		texts = append(texts, c.Text)
	}
	want := []string{"→ Datenbank PostgreSQL · postgres (PID 1) · 127.0.0.1:6000", "→ HTTPS · Anthropic · [2607:6bc0::10]:443", "→ 192.0.2.1:7777"}
	if !slices.Equal(texts, want) {
		t.Errorf("Ziele: %q", texts)
	}
	if pg := byPID[1]; pg.Net != "← php  lauscht 6000" || !strings.Contains(pg.Listen[0], "nur von diesem Rechner") {
		t.Errorf("Gegenseite: %+v", pg)
	}
	if !strings.Contains(php.Listen[0], "anderen Rechnern") {
		t.Errorf("offener Port: %q", php.Listen)
	}
}

func TestConsole(t *testing.T) {
	snap := Snapshot{Cores: 10, MemTotal: 1000 << 20, Procs: []Proc{
		{PID: 1, Name: "ruhig", CPU: 10, CPUHist: []float64{0, 10}, key: procKey{1, 1}},
		{PID: 2, Name: "halb", CPU: 50, CPUHist: []float64{95, 50}, key: procKey{2, 1}},
		{PID: 3, Name: "voll", CPU: 400, CPUHist: []float64{400}, key: procKey{3, 1}, NetKnown: true, Cmd: strings.Repeat("lang ", 50),
			Conns: []Conn{{Count: 2, Text: "→ HTTPS"}}},
	}}
	v := view{color: true}
	_, rows, _ := v.list(snap, 120)
	for i, want := range []string{green + "▌░░░░░", yellow + "███░░░", red + "██████"} {
		if !strings.Contains(rows[i], want+reset) {
			t.Errorf("Zeile %d: %q, erwartet %q", i, rows[i], want)
		}
	}
	if !strings.Contains(rows[1], red+strings.Repeat(" ", 11)+"█") {
		t.Errorf("frühere Spitze nicht rot: %q", rows[1])
	}

	// Die Markierung bleibt auf ihrem Prozess, auch wenn er in der Liste wandert.
	v.press("\x1b[B\x1b[B", 10)
	v.list(snap, 120)
	snap.Procs[1], snap.Procs[2] = snap.Procs[2], snap.Procs[1]
	v.list(snap, 120)
	if v.cursor != 1 || v.selected.pid != 3 {
		t.Errorf("Markierung: Zeile %d, PID %d", v.cursor, v.selected.pid)
	}
	v.press("\r", 10)
	_, rows, _ = v.details(snap, 80)
	if text := strings.Join(rows, "\n"); !strings.Contains(text, "2× → HTTPS") || !strings.Contains(text, "400,0 % eines Kerns") {
		t.Errorf("Details: %s", text)
	}
	v.press("\x1b", 10)
	if v.detail != nil {
		t.Error("Esc schließt die Details nicht")
	}

	for _, width := range []int{40, 80, 120, 200} {
		plain := view{detail: &Proc{key: procKey{3, 1}}}
		h1, r1, _ := plain.list(snap, width)
		h2, r2, _ := plain.details(snap, width)
		for _, l := range slices.Concat(h1, r1, h2, r2) {
			if n := len([]rune(l)); n > width-1 {
				t.Errorf("Breite %d: Zeile hat %d Zeichen: %q", width, n, l)
			}
		}
	}
}

func TestLinks(t *testing.T) {
	at := netip.MustParseAddrPort
	conn := func(port string, rx uint64) rawConn {
		return rawConn{Local: at("10.0.0.2:" + port), Remote: at("160.79.104.10:443"), Counted: true, Rx: rx}
	}
	var tr linkTracker
	step := func(now int64, conns ...rawConn) {
		tr.update(build([]rawProc{{PID: 1, Name: "claude", Start: 5}}, map[int][]rawConn{1: conns}), now, 2, now == 0)
	}
	step(0, conn("1", 500)) // schon da: der Stand ist der Nullpunkt
	step(2000, conn("1", 900), conn("2", 100))
	step(4000, conn("2", 40)) // 1 beendet, 2 neu mit denselben Ports
	l := tr.links()
	if len(l) != 2 || l[0].Port != 2 || l[0].Rx != 140 || l[0].RxRate != 20 || l[0].End != 0 || l[0].Older {
		t.Errorf("offene Verbindung: %+v", l)
	}
	if l[1].Rx != 400 || l[1].End != 4000 || !l[1].Older || l[1].Who != "Anthropic" || l[1].Scope != scopeInternet || l[1].Service != "HTTPS" {
		t.Errorf("beendete Verbindung: %+v", l[1])
	}
	if rates, conns, rate := tr.load(); len(rates) != 1 || rates[l[0].Group] != 20 || conns != 1 || rate != 20 {
		t.Errorf("Datenrate je Gruppe und gesamt: %v %d %v", rates, conns, rate)
	}
	tr.update(build([]rawProc{{PID: 1, Name: "claude", Start: 5}, {PID: 2, Name: "node", Start: 5}}, map[int][]rawConn{
		1: {{Local: at("127.0.0.1:3"), Remote: at("127.0.0.1:4"), Counted: true, Rx: 60}}, 2: {conn("5", 80)}}), 6000, 2, false)
	if rates, conns, rate := tr.load(); len(rates) != 2 || conns != 0 || rate != 0 {
		t.Errorf("Rechnerinterne Verbindungen und Skripte ohne KI zählen nicht zur KI-Summe: %v %d %v", rates, conns, rate)
	}
}

func TestScope(t *testing.T) {
	at := netip.MustParseAddrPort
	for remote, want := range map[string]string{
		"1.1.1.1:443": scopeInternet, "192.168.1.5:445": scopeNetwork, "[fe80::1]:80": scopeNetwork, "127.0.0.1:80": scopeHost,
	} {
		c := describeConn(rawConn{Local: at("10.0.0.2:9"), Remote: at(remote)}, false, func(rawConn) (peerInfo, bool) { return peerInfo{}, false })
		if c.Scope != want {
			t.Errorf("%s: %s, erwartet %s", remote, c.Scope, want)
		}
	}
}

// Datenmengen gibt es unter Linux immer, unter Windows nur als Administrator. Die CI läuft als Administrator.
func TestRealVolume(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0"} {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			t.Logf("%s: %v", addr, err)
			continue
		}
		defer ln.Close()
		client, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		server, err := ln.Accept()
		if err != nil {
			t.Fatal(err)
		}
		defer server.Close()
		read := func(local string) rawConn {
			conns, err := readConns([]rawProc{{PID: os.Getpid()}})
			if err != nil {
				t.Fatal(err)
			}
			list := conns.byPID[os.Getpid()]
			i := slices.IndexFunc(list, func(c rawConn) bool { return !c.Listen && c.Local.String() == local })
			if i < 0 {
				t.Fatalf("Verbindung %s fehlt", local)
			}
			return list[i]
		}
		out, in := client.LocalAddr().String(), client.RemoteAddr().String()
		out0, in0 := read(out), read(in)
		if runtime.GOOS == "windows" && !elevated() && os.Getenv("CI") == "" {
			t.Skip("Windows ohne Administratorrechte")
		}
		const amount = 300_000
		go client.Write(make([]byte, amount))
		if _, err := io.ReadFull(server, make([]byte, amount)); err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
		out1, in1 := read(out), read(in)
		if tx, rx := out1.Tx-out0.Tx, in1.Rx-in0.Rx; !out1.Counted || tx != amount || rx != amount {
			t.Errorf("%s: gesendet %d, empfangen %d, erwartet %d (%+v %+v)", addr, tx, rx, amount, out1, in1)
		}
	}
}

func TestScriptsHidden(t *testing.T) {
	snap := Snapshot{Procs: []Proc{{PID: 1, Name: "claude", Group: "Claude Code (CLI)"}, {PID: 2, Name: "pwsh", Group: groupScripts}},
		Groups: []Group{{Name: "Claude Code (CLI)"}, {Name: groupScripts}}}
	text := func(v view) string {
		h, r, _ := v.list(snap, 200)
		return strings.Join(append(h, r...), "\n")
	}
	if got := text(view{}); strings.Contains(got, "pwsh") || !strings.Contains(got, "Ausgeblendet: 1 Skripte ohne KI") {
		t.Errorf("Standard: %s", got)
	}
	v := view{}
	v.press("a", 10)
	if got := text(v); !strings.Contains(got, "pwsh") || strings.Contains(got, "Ausgeblendet") {
		t.Errorf("nach Taste a: %s", got)
	}
	js, _ := webFiles.ReadFile("web/app.js")
	if !strings.Contains(string(js), `"`+groupScripts+`"`) {
		t.Error("app.js filtert auf einen anderen Gruppennamen")
	}
}
