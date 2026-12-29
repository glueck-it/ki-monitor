# KI-Monitor — sehen, was Claude Code, Codex, Copilot und Ollama auf deinem Rechner starten

[English](README.md) · **Deutsch**

Zeigt, welche KI-Programme auf einem Rechner laufen, was sie starten und wie viel Rechenleistung das braucht: Prozessbaum, Sprache, CPU,
Arbeitsspeicher, Netzwerkverbindungen und Datenbanken. Eine Programmdatei für Windows oder Linux, ohne Installation und
ohne Adminrechte.

![Prozessansicht: oben die belegten Kerne und der Arbeitsspeicher, darunter je KI-Programm eine Zeile mit CPU-Verlauf und der Prozessbaum von Claude Code](assets/ki-monitor-processes.png)

## Start

Datei von der [Release-Seite](https://github.com/glueck-it/ki-monitor/releases) laden und starten:

| System | Datei |
|---|---|
| Windows (x64) | `ki-monitor-windows-amd64.exe` |
| Linux (x64) | `ki-monitor-linux-amd64` |
| Linux (ARM64) | `ki-monitor-linux-arm64` |

Die Windows-Datei ist nicht signiert, Windows kann deshalb beim ersten Start warnen. Die Prüfsumme aus `SHA256SUMS.txt` lässt sich mit
`Get-FileHash .\ki-monitor-windows-amd64.exe` vergleichen, unter Linux mit `sha256sum -c --ignore-missing SHA256SUMS.txt`.

Unter Linux vorher einmal `chmod +x` ausführen. Ohne Schalter öffnet sich die Ansicht im Browser, auf einem Linux-Server
ohne grafische Oberfläche die Konsolenansicht.

Beenden: in der Browser-Ansicht mit dem Knopf „Monitor beenden“, sonst mit `Strg+C` oder durch Schließen des
Konsolenfensters, in der Konsolenansicht mit `q`. Den Browser zu schließen genügt nicht.

| Schalter | Wirkung |
|---|---|
| `-konsole` | Ansicht im Terminal; in einer Pipe einmalige Textausgabe |
| `-web` | Ansicht im Browser erzwingen |
| `-port 8777` | fester Port der Browser-Ansicht |
| `-intervall 5s` | Abstand der Messungen (Standard 2s) |
| `-version` | Version, Produktseite und Lizenz |

Tasten in der Konsole: `↑` `↓` `Bild↑` `Bild↓` Prozess wählen, `Enter` Details, `Esc` zurück, `s` Sortierung, `g` Gruppen, `h` Hilfsprozesse,
`a` Skripte ohne KI, `q` Ende.

Browser-Ansicht eines Servers: dort `./ki-monitor-linux-amd64 -web -port 8777` starten, auf dem eigenen Rechner
`ssh -L 8777:127.0.0.1:8777 <server>` und dann die ausgegebene Adresse öffnen.

Farbe steht für Last: Bei einem Prozess werden CPU-Wert und Verlauf ab 50 % eines Kerns gelb, ab 90 % rot. In der Browser-Ansicht
richtet sich die Farbe einer Programmzeile nach allen Kernen des Rechners: gelb ab 50 %, rot ab 90 %. Ihre volle Höhe ist die eigene Spitze,
mindestens ein Kern.

## Was angezeigt wird

Dieselbe Ansicht dunkel; sie richtet sich nach der Einstellung deines Systems.

![KI-Monitor in der dunklen Ansicht: belegte Kerne und Arbeitsspeicher, je KI-Programm eine Zeile mit CPU-Verlauf](assets/ki-monitor-dark.png)

- **Belegte Kerne und Arbeitsspeicher** oben in der Browser-Ansicht, aufgeteilt nach Programmen. Daneben laufen CPU und Netz aller
  KI-Programme zusammen; beim Netz zählt dort nur, was den Rechner verlässt.
- **Je Programm eine Zeile** mit dem Verlauf der letzten 150 Messungen (in der Grundeinstellung 5 Minuten), alle auf derselben Zeitachse.
- **KI-Programme** mit den Prozessen, die sie starten: Claude Code, Claude Desktop, Codex, ChatGPT, Copilot, Gemini,
  Antigravity, Cursor, Windsurf, Kiro, VS Code, OpenCode und Aider.
- **Lokale Modelle:** Ollama, Strata, RustingStrata, llama.cpp, LM Studio, Jan, GPT4All, AnythingLLM, Cherry Studio, Msty, KoboldCpp,
  LocalAI, Lemonade, llamafile, llama-swap, mistral.rs, vLLM, SGLang, TextGen, TabbyAPI, RamaLama, LiteLLM, Foundry Local,
  Docker Model Runner, Open WebUI und ComfyUI. Jedes andere Programm, das mit einer GGUF-Modelldatei gestartet wurde,
  erscheint unter seinem eigenen Namen.
- **Form** in Klammern: `CLI`, `Desktop-App`, `Editor`, `Modell-Server` oder das Programm, in dem es steckt. „Claude Code
  (VS Code)“ ist die Erweiterung, „Claude Code (CLI)“ der Aufruf in einem Terminal, auch in dem von VS Code.
- **Skriptprozesse** ohne KI (Node.js, PHP, Python, CMD, PowerShell, Bash, Java, .NET und weitere). Sie sind ausgeblendet, bis im
  Browser „Skripte ohne KI“ angehakt oder in der Konsole `a` gedrückt wird.
- **Datenbanken**: „Datenbank PostgreSQL“ ist am Programm erkannt, „vermutlich Datenbank PostgreSQL“ nur am üblichen Port. In der
  Netzwerkspalte steht dafür ein Fragezeichen: „→ PostgreSQL?“.
- **Netzwerk**: womit ein Prozess verbunden ist und auf welchen Ports er lauscht, z. B. „→ PostgreSQL, 14× Anthropic
  lauscht 11434 Ollama“. Die Details nennen je Verbindung Dienst, Gegenstelle und Adresse; auf demselben Rechner ist die
  Gegenstelle der andere Prozess. Im Browser genügt es, mit der Maus auf die Netzwerkspalte zu gehen;
  ein Klick darauf öffnet den Reiter „Netzwerk“ für diesen Prozess.

Jeder Prozess zählt in genau einer Gruppe, nämlich beim nächsten KI-Programm über ihm.

### Reiter „Netzwerk“

Er dreht die Sicht um. Die Programmzeilen zeigen dann das Netz statt der CPU: die Datenrate, wenn das System sie freigibt, sonst die Zahl
der offenen Verbindungen. Darunter steht eine Zeile je Ziel, dazu die Prozesse, die es ansprechen, offene und zuletzt beendete Verbindungen (höchstens 300)
und ein Verlauf. Filtern lässt sich nach Gruppe, Prozess, Suchtext und Art des Ziels (Internet, eigenes Netz, dieser Rechner, Datenbanken). Ein
Klick auf eine Zeile zeigt jede einzelne Verbindung. Erfasst sind die Prozesse, die der KI-Monitor verfolgt (KI-Programme und was sie starten,
Skripte, Datenbanken), nicht alle Programme des Rechners. In der Konsole gibt es den Reiter nicht.

![Reiter „Netzwerk“: Verbindungen von Claude Code, nach Zielen zusammengefasst](assets/ki-monitor-network.png)

**Datenmengen** je Verbindung zählen ab dem Start des Monitors. Unter Linux sind sie für alle lesbaren Verbindungen des
Rechners in der Regel auch ohne root-Rechte da, für Container nicht. Windows gibt sie nur frei, wenn der KI-Monitor als Administrator gestartet
wurde. Dann schaltet er je Verbindung die Datenzählung des Systems ein; gezählt wird ab diesem Moment. Vorher die Prüfsumme vergleichen. Den Browser
öffnet er in diesem Fall nicht selbst, damit der keine Administratorrechte erbt: Die Adresse steht im Programmfenster. Den **Inhalt**
der Verbindungen liest der KI-Monitor nicht.

## Grenzen

- CPU je Prozess: 100 % heißt ein voll ausgelasteter Kern, 400 % sind vier. Der Task-Manager teilt dagegen durch
  alle Kerne. Je Programm steht die Summe seiner Prozesse in Kernen. „CPU gesamt“ in der Konsole ist der Anteil aller Kerne.
- Arbeitsspeicher ist der private Anteil. Gemeinsam genutzter Speicher, etwa der Puffer von PostgreSQL, ist nicht enthalten.
- Er beobachtet nur: Er blockiert nichts und schlägt keinen Alarm.
- Netzwerk umfasst TCP, nicht UDP. HTTP/3 und DNS fehlen also, ebenso Verbindungen, die kürzer leben als der Messabstand. Eine leere
  Liste beweist nicht, dass nichts übertragen wurde.
- Der Dienst einer fremden Gegenstelle ergibt sich aus dem Port, der Betreiber aus einer Liste großer Adressbereiche
  (`net.go`). Genannt wird, wem das Netz gehört; bei Google oder Microsoft kann dahinter der Dienst eines anderen laufen. Welcher Server hinter einem Verteilnetz wie Cloudflare steht, ist nicht erkennbar.
- Datenbanken ohne eigenen Prozess (SQLite, DuckDB) sind nicht erkennbar.
- Windows sieht nicht in WSL und Docker hinein; dort das Linux-Programm starten.
- Kommandozeilen fremder Benutzer (Windows) und Verbindungen fremder Benutzer (Linux) sind ohne Admin- oder root-Rechte
  nicht lesbar und werden so gekennzeichnet. Bei geschützten Prozessen hilft unter Windows auch das Adminrecht nicht.
- Prozesse, die kürzer leben als der Messabstand, fehlen in der Aktivitätsliste.
- Endete eine Shell zwischen KI und Skript schon vor dem Start des Monitors, ist die Herkunft nicht mehr feststellbar.
  Das Skript steht dann unter den zunächst ausgeblendeten „Skripten ohne KI“, ein anderes Programm fehlt.

## Sicherheit

Die Browser-Ansicht ist nur vom eigenen Rechner erreichbar und verlangt den Schlüssel aus der Adresse, der bei jedem Start
neu entsteht. Kommandozeilen werden angezeigt, ohne Geheimnisse zu schwärzen: Vor einer Bildschirmfreigabe daran denken, dass
dort Passwörter oder Prompts stehen können, unter Linux und als Administrator unter Windows auch die anderer Benutzer. Der Monitor greift nicht in
Prozesse oder Verbindungen ein und schreibt nichts auf die Festplatte; der Verlauf liegt nur im Arbeitsspeicher und ist nach dem Beenden weg. Nach außen geht nur eines: Beim Öffnen der Details eines Prozesses oder Ziels fragt er den eingestellten DNS-Server nach den Namen der
Gegenstellen.

## Bauen und erweitern

`.\build.ps1` prüft, testet und baut nach `dist\`. Nötig ist nur Go ab 1.26; fremde Pakete werden nicht verwendet. Neue
KI-Programme, Sprachen und Datenbanken kommen in die Tabellen in `classify.go`.

## Lizenz

MIT, siehe `LICENSE`. Die Programmdateien enthalten Laufzeit und Standardbibliothek von Go (`LICENSE-GO.txt` beim Release).
Der KI-Monitor stammt nicht von den Herstellern der angezeigten Programme; die Produktnamen gehören ihren jeweiligen Inhabern.

## Verwandte Projekte und Schulungen

- **[Produktseite KI-Monitor](https://dozent.net/produkte/ki-monitor)**
- **[ollama-top](https://github.com/glueck-it/ollama-top)** — Token-Raten, Grafikkarte und mehrere Ollama-Instanzen im Terminal.
- **[Seminar: PHP-Entwicklung mit KI-Agenten](https://dozent.net/seminare/ki/coding-agenten/professionelle-softwareentwicklung-mit-ki-agenten)** und
  **[Programmieren mit lokaler KI](https://dozent.net/seminare/ki/lokale-ki/lokale-ki-programmieren)**

## Über den Autor

Entwickelt und gepflegt von **Frank Glück** ([Glück IT](https://dozent.net)) — Berater, Entwickler und Dozent für Datenbanken,
Programmiersprachen und Entwicklung mit KI. Außerdem entsteht [Inside Filings](https://inside-filings.com/news).

[Impressum](https://dozent.net/informationen/impressum)
