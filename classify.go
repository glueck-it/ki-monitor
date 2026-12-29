package main

import (
	"path"
	"regexp"
	"strings"
)

// class ist das Ergebnis der Erkennung aus Name und Kommandozeile. Leere Felder heißen: nicht erkannt.
type class struct {
	AI     string // Name des KI-Programms oder Editors
	Form   string // CLI, Desktop-App, Editor, Modell-Server oder der Gastgeber; "" = aus dem Baum zu bestimmen
	Lang   string // Sprache oder Shell
	DB     string // Datenbanksystem
	Helper bool   // technischer Hilfsprozess ohne eigene Aussage
}

// Formen, in denen ein KI-Programm läuft. Bei Erweiterungen und eingebetteten Programmen steht hier
// stattdessen der Name des Gastgebers, z. B. "VS Code" oder "Claude Desktop".
const (
	formCLI     = "CLI"
	formDesktop = "Desktop-App"
	formEditor  = "Editor"
	formServer  = "Modell-Server"
)

type program struct{ AI, Form string }

// Neue KI-Programme hier eintragen: Prozessname klein, ohne .exe und ohne Versionsnummer am Ende.
// Ohne Form wird sie aus Pfad und Elternprozess bestimmt (siehe formOf).
var aiNames = map[string]program{
	"claude":          {"Claude Code", ""},
	"codex":           {"Codex", ""},
	"gemini":          {"Gemini", ""},
	"copilot":         {"Copilot", ""},
	"copilot-runtime": {"Copilot", ""},
	"opencode":        {"OpenCode", ""},
	"aider":           {"Aider", ""},
	"agy":             {"Antigravity", formCLI},
	"cursor-agent":    {"Cursor", formCLI},
	"chatgpt":         {"ChatGPT", formDesktop},
	"copilotapp":      {"Copilot", formDesktop},
	"copilotapphost":  {"Copilot", formDesktop},
	"lm studio":       {"LM Studio", formDesktop},
	"lm-studio":       {"LM Studio", formDesktop},
	"code":            {"VS Code", formEditor},
	"code - insiders": {"VS Code", formEditor},
	"code-insiders":   {"VS Code", formEditor},
	"antigravity":     {"Antigravity", formEditor},
	"cursor":          {"Cursor", formEditor},
	"windsurf":        {"Windsurf", formEditor},
	"kiro":            {"Kiro", formEditor},
	"ollama":          {"Ollama", formServer},
	"ollama app":      {"Ollama", formServer},
	"llama-server":    {"llama.cpp", formServer},
	"llama-cli":       {"llama.cpp", formCLI},
	"koboldcpp":       {"KoboldCpp", formServer},
	"vllm":            {"vLLM", formServer},
	"llama":           {"llama.cpp", formServer},
	"strata":          {"Strata", formServer},
	"strata-desktop":  {"Strata", formDesktop},
	"rustingstrata":   {"RustingStrata", formServer},
	"llmster":         {"LM Studio", formServer},
	"jan":             {"Jan", formDesktop},
	"jan-desktop":     {"Jan", formDesktop},
	"anythingllm":     {"AnythingLLM", formDesktop},
	"cherry studio":   {"Cherry Studio", formDesktop},
	"cherrystudio":    {"Cherry Studio", formDesktop},
	"msty":            {"Msty", formDesktop},
	"msty-local":      {"Msty", formServer},
	"local-ai":        {"LocalAI", formServer},
	"lemond":          {"Lemonade", formServer},
	"lemonadeserver":  {"Lemonade", formServer},
	"lemonade-server": {"Lemonade", formServer},
	"lemonade-app":    {"Lemonade", formDesktop},
	"lemonade":        {"Lemonade", formCLI},
	"llamafile":       {"llamafile", formServer},
	"llama-swap":      {"llama-swap", formServer},
	"mistralrs":       {"mistral.rs", formServer},
	"sglang":          {"SGLang", formServer},
	"ramalama":        {"RamaLama", formServer},
	"litellm":         {"LiteLLM", formServer},

	"com.docker.llama-server": {"Docker Model Runner", formServer},
	"inference.service.agent": {"Foundry Local", formServer},
}

// Programme, deren Dateiname Variante, Version oder Plattform trägt, z. B. "koboldcpp-linux-x64" oder "strata-vision".
var aiPrefixes = []string{"strata", "rustingstrata", "koboldcpp", "local-ai", "llamafile"}

// KI-Programme, die als Node- oder Python-Skript laufen, verrät nur die Kommandozeile.
var aiCommands = []struct {
	re *regexp.Regexp
	program
}{
	{regexp.MustCompile(`@anthropic-ai/claude-code/`), program{"Claude Code", ""}},
	{regexp.MustCompile(`@openai/codex/`), program{"Codex", ""}},
	{regexp.MustCompile(`@google/gemini-cli/`), program{"Gemini", ""}},
	{regexp.MustCompile(`@github/copilot/`), program{"Copilot", ""}},
	{regexp.MustCompile(`/opencode-ai/`), program{"OpenCode", ""}},
	{regexp.MustCompile(`(-m |/bin/|/scripts/)aider\b`), program{"Aider", ""}},
	{regexp.MustCompile(`(-m |/bin/|/scripts/)vllm\b`), program{"vLLM", formServer}},
	{regexp.MustCompile(`(/bin/|/scripts/)open-webui\b`), program{"Open WebUI", formServer}},
	{regexp.MustCompile(`(-m |/)strata(_control|_cli|\.py)\b`), program{"Strata", formServer}},
	{regexp.MustCompile(`(-m |/bin/|/scripts/)sglang\b`), program{"SGLang", formServer}},
	{regexp.MustCompile(`(/bin/|/scripts/)ramalama\b`), program{"RamaLama", formServer}},
	{regexp.MustCompile(`(/bin/|/scripts/)litellm\b`), program{"LiteLLM", formServer}},
	{regexp.MustCompile(`/(text-generation-webui|textgen)[^/ ]*/.*\bserver\.py`), program{"TextGen", formServer}},
	{regexp.MustCompile(`/tabbyapi/.*\b(main|start)\.py`), program{"TabbyAPI", formServer}},
	{regexp.MustCompile(`/comfyui/main\.py`), program{"ComfyUI", formServer}},
	{regexp.MustCompile(`/\.vscode-server(-insiders)?/`), program{"VS Code", formEditor}}, // Remote-SSH, WSL
}

var langNames = map[string]string{
	"cmd":        "CMD",
	"powershell": "PowerShell",
	"pwsh":       "PowerShell",
	"bash":       "Bash",
	"sh":         "Shell",
	"dash":       "Shell",
	"zsh":        "Zsh",
	"fish":       "Fish",
	"node":       "Node.js",
	"deno":       "Deno",
	"bun":        "Bun",
	"php":        "PHP",
	"php-cgi":    "PHP",
	"php-fpm":    "PHP",
	"python":     "Python",
	"pythonw":    "Python",
	"py":         "Python",
	"ruby":       "Ruby",
	"perl":       "Perl",
	"java":       "Java",
	"javaw":      "Java",
	"dotnet":     ".NET",
	"wscript":    "Windows Script",
	"cscript":    "Windows Script",
}

var dbNames = map[string]string{
	"postgres":          "PostgreSQL",
	"postmaster":        "PostgreSQL",
	"mysqld":            "MySQL/MariaDB",
	"mariadbd":          "MariaDB",
	"sqlservr":          "SQL Server",
	"oracle":            "Oracle",
	"redis-server":      "Redis",
	"valkey-server":     "Valkey",
	"memcached":         "Memcached",
	"mongod":            "MongoDB",
	"clickhouse":        "ClickHouse",
	"clickhouse-server": "ClickHouse",
	"influxd":           "InfluxDB",
	"cockroach":         "CockroachDB",
	"firebird":          "Firebird",
	"db2sysc":           "Db2",
	"qdrant":            "Qdrant",
	"milvus":            "Milvus",
	"weaviate":          "Weaviate",
	"etcd":              "etcd",
}

// Datenbanken, die in einer fremden Laufzeit (Java, Erlang) laufen.
var dbCommands = map[string]string{
	"org.elasticsearch.":     "Elasticsearch",
	"org.opensearch.":        "OpenSearch",
	"org.apache.cassandra.":  "Cassandra",
	"org.neo4j.":             "Neo4j",
	"com.neo4j.":             "Neo4j",
	"couchdb/releases":       "CouchDB",
	"site-packages/chromadb": "Chroma",
}

// Üblicher Port einer Datenbank: für einen lauschenden Prozess nur ein Indiz, deshalb „vermutlich“.
var dbPorts = map[uint16]string{
	1433: "SQL Server", 1521: "Oracle", 3050: "Firebird", 3306: "MySQL/MariaDB", 5432: "PostgreSQL",
	5433: "PostgreSQL", 5984: "CouchDB", 6333: "Qdrant", 6379: "Redis", 7687: "Neo4j", 8086: "InfluxDB",
	9042: "Cassandra", 9200: "Elasticsearch", 11211: "Memcached", 19530: "Milvus", 26257: "CockroachDB",
	27017: "MongoDB",
}

var (
	versionSuffix = regexp.MustCompile(`[-.\d]+$`)
	jsFile        = regexp.MustCompile(`\.[cm]?js\b`)
	desktopClaude = regexp.MustCompile(`/windowsapps/claude_|/anthropicclaude/|/claude-desktop/`)
	// Von einem Editor oder von Claude Desktop mitgebrachte Programme verrät der Installationsort.
	extensionPath  = regexp.MustCompile(`/\.(vscode|cursor|windsurf|antigravity|kiro)[\w-]*/extensions/`)
	desktopBundled = regexp.MustCompile(`/claude(-data/[^/]+)?/claude-code/\d`)
	modelLong      = regexp.MustCompile(`\s--model[= ](?:"([^"]+)"|(\S+))`)
	modelShort     = regexp.MustCompile(`\s-m (?:"([^"]+)"|(\S+))`)
	// Eine geladene GGUF-Datei verrät auch einen Modell-Server, dessen Namen die Tabellen nicht kennen.
	modelFile = regexp.MustCompile(`(?i)\s--?(?:m|model[\w-]*|native|gguf[\w-]*)[= ](?:"([^"]+\.gguf)"|(\S+\.gguf))`)
	gpt4all   = regexp.MustCompile(`^"?[^"]*/gpt4all/bin/chat(\.exe)?("|\s|$)`)
)

var extensionHosts = map[string]string{
	"vscode": "VS Code", "cursor": "Cursor", "windsurf": "Windsurf", "antigravity": "Antigravity", "kiro": "Kiro",
}

// Shells, aus denen heraus ein Programm als CLI gestartet wird.
var shells = map[string]bool{
	"CMD": true, "PowerShell": true, "Bash": true, "Shell": true, "Zsh": true, "Fish": true,
}

// formOf bestimmt die Form eines KI-Programms, wenn Name und Pfad sie nicht verraten. chain sind die Vorfahren,
// der nächste zuerst: Aus einer Shell gestartet ist es eine CLI, sonst gehört es zum nächsten KI-Programm.
func formOf(c class, chain []class) string {
	if c.Form != "" {
		return c.Form
	}
	for i, a := range chain {
		if shells[a.Lang] {
			return formCLI
		}
		if a.AI == c.AI {
			return formOf(a, chain[i+1:])
		}
		if a.AI != "" {
			return a.AI
		}
	}
	return formCLI
}

// normName macht aus "python3.12", "PHP.exe" oder "php-fpm8.2" den Suchnamen der Tabellen.
func normName(name string) string {
	n := strings.TrimSuffix(strings.ToLower(name), ".exe")
	return versionSuffix.ReplaceAllString(n, "")
}

// classify erkennt einen Prozess. names sind mögliche Namen in absteigender Aussagekraft; unter Linux
// weichen Prozessname, Programmdatei und erstes Argument voneinander ab.
func classify(names []string, cmd string) class {
	var c class
	for _, name := range names {
		n := normName(name)
		if c.AI == "" {
			p := aiNames[n]
			for _, prefix := range aiPrefixes {
				if p.AI == "" && strings.HasPrefix(n, prefix+"-") {
					p = aiNames[prefix]
				}
			}
			c.AI, c.Form = p.AI, p.Form
		}
		if c.Lang == "" {
			c.Lang = langNames[n]
		}
		if c.DB == "" {
			c.DB = dbNames[n]
		}
		c.Helper = c.Helper || n == "conhost" || n == "openconsole"
	}
	low := strings.ToLower(strings.ReplaceAll(cmd, `\`, "/"))
	// Nur bei Laufzeiten: In der Kommandozeile einer Shell steht oft bloß, was sie aufruft.
	if c.AI == "" && (c.Lang == "Node.js" || c.Lang == "Bun" || c.Lang == "Deno" || c.Lang == "Python") {
		for _, r := range aiCommands {
			if r.re.MatchString(low) {
				c.AI, c.Form = r.AI, r.Form
				break
			}
		}
	}
	if c.AI == "" && c.Lang == "" && gpt4all.MatchString(low) { // heißt als Prozess nur "chat"
		c.AI, c.Form = "GPT4All", formDesktop
	}
	if c.DB == "" {
		for part, db := range dbCommands {
			if strings.Contains(low, part) && (c.Lang == "Java" || c.Lang == "Python" || strings.Contains(low, "beam.smp")) {
				c.DB = db
			}
		}
	}
	if c.AI == "Claude Code" && desktopClaude.MatchString(low) {
		c.AI, c.Form = "Claude Desktop", formDesktop
	}
	if c.AI != "" && c.Form == "" {
		if m := extensionPath.FindStringSubmatch(low); m != nil {
			c.Form = extensionHosts[m[1]]
		} else if desktopBundled.MatchString(low) {
			c.Form = "Claude Desktop"
		}
	}
	// Electron-Programme führen Skripte mit der eigenen Programmdatei als Node-Laufzeit aus.
	if c.AI != "" && c.Lang == "" && !strings.Contains(low, "--type=") && jsFile.MatchString(low) {
		c.Lang = "Node.js"
	}
	return c
}

// modelArg liest das Modell aus der Kommandozeile ("" = nicht genannt). Außerhalb der bekannten KI-Programme
// zählt nur eine GGUF-Datei, und bei Shells nichts: Dort steht oft bloß, was sie aufrufen.
func modelArg(c class, cmd string) string {
	var m []string
	if c.AI != "" {
		m = modelLong.FindStringSubmatch(cmd)
	}
	if m == nil && (c.AI == "llama.cpp" || c.AI == "KoboldCpp") {
		m = modelShort.FindStringSubmatch(cmd)
	}
	if m == nil && !shells[c.Lang] {
		m = modelFile.FindStringSubmatch(cmd)
	}
	if m == nil {
		return ""
	}
	return m[1] + m[2]
}

func baseName(p string) string {
	return path.Base(strings.ReplaceAll(p, `\`, "/"))
}
