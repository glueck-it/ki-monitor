package main

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

type rawConn struct {
	Local, Remote netip.AddrPort
	Listen        bool
	Counted       bool   // Rx und Tx sind bekannt
	Rx, Tx        uint64 // empfangene und gesendete Bytes
}

// netTable ist, was die Plattformdateien über TCP liefern.
type netTable struct {
	byPID     map[int][]rawConn // fehlt ein Prozess, sind seine Verbindungen nicht lesbar
	listening map[uint16]bool   // alle lauschenden Ports, auch die nicht zuordenbaren
}

// Conn beschreibt gleichartige Verbindungen eines Prozesses.
type Conn struct {
	Count int    `json:"count"`
	Text  string `json:"text"`
	target

	label string // Kurzform für die Prozessliste
}

// target ist die Gegenstelle einer Verbindung.
type target struct {
	In      bool   `json:"in,omitempty"` // die Gegenstelle hat die Verbindung aufgebaut
	Scope   string `json:"scope"`
	Service string `json:"service"`
	DB      bool   `json:"db,omitempty"`
	Who     string `json:"who,omitempty"` // Betreiber oder Prozess auf diesem Rechner
	Addr    string `json:"addr"`
	IP      string `json:"ip,omitempty"` // nur bei fremden Rechnern, für die Namensabfrage
}

const (
	scopeInternet = "Internet"
	scopeNetwork  = "eigenes Netz"
	scopeHost     = "dieser Rechner"
)

// Link ist eine einzelne Verbindung über ihre Lebenszeit. Datenmengen zählen ab dem Start des Monitors.
type Link struct {
	ID        int64  `json:"id"`
	PID       int    `json:"pid"`
	ProcStart int64  `json:"procStart"`
	Name      string `json:"name"`
	Group     string `json:"group"`
	Port      uint16 `json:"port"` // eigener Port
	target
	Start   int64     `json:"start"`         // zuerst gesehen, Unix-Millisekunden
	Older   bool      `json:"older"`         // bestand schon beim Start des Monitors
	End     int64     `json:"end,omitempty"` // 0 = offen
	Counted bool      `json:"counted"`
	Rx      uint64    `json:"rx"`
	Tx      uint64    `json:"tx"`
	RxRate  float64   `json:"rxRate"` // Byte je Sekunde
	TxRate  float64   `json:"txRate"`
	Hist    []float64 `json:"hist,omitempty"` // Rx und Tx zusammen, Byte je Sekunde

	lastRx, lastTx uint64
}

type linkKey struct {
	proc          procKey
	local, remote netip.AddrPort
}

// linkTracker verfolgt die Verbindungen der angezeigten Prozesse von Messung zu Messung.
type linkTracker struct {
	open   map[linkKey]Link
	ended  []Link // neueste zuerst
	lastID int64
}

// update übernimmt eine Messung; first ist die erste, ihre Zählerstände sind der Nullpunkt.
func (t *linkTracker) update(procs []Proc, now int64, seconds float64, first bool) {
	open := make(map[linkKey]Link, len(t.open))
	for _, p := range procs {
		for _, d := range p.links {
			c := d.raw
			k := linkKey{p.key, c.Local, c.Remote}
			l, known := t.open[k]
			if !known {
				t.lastID++
				l = Link{ID: t.lastID, PID: p.PID, ProcStart: p.Start, Name: p.Name, Port: c.Local.Port(), Start: now, Older: first}
				if first {
					l.lastRx, l.lastTx = c.Rx, c.Tx
				}
			}
			l.Group, l.target, l.Counted = p.Group, d.target, c.Counted
			if c.Counted {
				rx, tx := grown(l.lastRx, c.Rx), grown(l.lastTx, c.Tx)
				l.Rx, l.Tx, l.lastRx, l.lastTx = l.Rx+rx, l.Tx+tx, c.Rx, c.Tx
				if !first {
					l.RxRate, l.TxRate = float64(rx)/seconds, float64(tx)/seconds
					l.Hist = appendHist(l.Hist, l.RxRate+l.TxRate)
				}
			}
			open[k] = l
		}
	}
	var gone []Link
	for k, l := range t.open {
		if _, still := open[k]; !still {
			l.End, l.RxRate, l.TxRate = now, 0, 0
			gone = append(gone, l)
		}
	}
	slices.SortFunc(gone, func(a, b Link) int { return cmp.Compare(b.ID, a.ID) })
	t.open, t.ended = open, append(gone, t.ended...)
	t.ended = t.ended[:min(len(t.ended), maxEnded)]
}

// load summiert die offenen Verbindungen: Datenrate je Gruppe, dazu Anzahl und Datenrate aller KI-Programme nach außen.
func (t *linkTracker) load() (rates map[string]float64, aiConns int, aiRate float64) {
	rates = map[string]float64{}
	for _, l := range t.open {
		rate := math.Round(l.RxRate + l.TxRate)
		if l.Counted {
			rates[l.Group] += rate
		}
		if isAIGroup(l.Group) && l.Scope != scopeHost {
			aiConns++
			aiRate += rate
		}
	}
	return rates, aiConns, aiRate
}

// grown ist der Zuwachs eines Zählers. Ist er kleiner geworden, hat eine neue Verbindung dieselben Ports.
func grown(last, now uint64) uint64 {
	if now < last {
		return now
	}
	return now - last
}

// links liefert offene Verbindungen und die zuletzt beendeten.
func (t *linkTracker) links() []Link {
	out := slices.AppendSeq([]Link{}, maps.Values(t.open))
	slices.SortFunc(out, func(a, b Link) int { return cmp.Compare(a.ID, b.ID) })
	return append(out, t.ended...)
}

// Übliche Dienste je Port. Datenbanken stehen in dbPorts.
var portNames = map[uint16]string{
	20: "FTP", 21: "FTP", 22: "SSH", 25: "SMTP", 53: "DNS", 80: "HTTP", 143: "IMAP", 443: "HTTPS", 445: "SMB",
	465: "SMTP", 587: "SMTP", 853: "DNS", 990: "FTPS", 993: "IMAP", 3389: "RDP", 5672: "RabbitMQ", 11434: "Ollama",
}

// Betreiber großer Adressbereiche, denn deren Adressen haben meist keinen auflösbaren Namen.
// Quelle: Register von ARIN und RIPE, abgefragt am 29.12.2026.
var operators = func() map[netip.Prefix]string {
	m := map[netip.Prefix]string{}
	for name, list := range map[string]string{
		"Anthropic": "160.79.104.0/21 2607:6bc0::/32",
		"Google": "142.250.0.0/15 172.217.0.0/16 216.58.192.0/19 34.64.0.0/10 35.184.0.0/13 2001:4860::/32 " +
			"2600:1900::/28 2a00:1450:4000::/37",
		"Cloudflare": "104.16.0.0/12 172.64.0.0/13 162.158.0.0/15 188.114.96.0/22 2606:4700::/32 2a06:98c1::/32",
		"Microsoft": "4.144.0.0/12 4.224.0.0/12 13.64.0.0/11 13.96.0.0/13 13.104.0.0/14 20.33.0.0/16 20.34.0.0/15 20.36.0.0/14 " +
			"20.40.0.0/13 20.48.0.0/12 20.64.0.0/10 20.128.0.0/16 40.74.0.0/15 40.76.0.0/14 40.80.0.0/12 40.96.0.0/12 " +
			"40.112.0.0/13 40.120.0.0/14 40.124.0.0/16 40.125.0.0/17 52.224.0.0/11 74.144.0.0/12 2603:1000::/24 2620:1ec::/36",
		"GitHub": "140.82.112.0/20 185.199.108.0/22",
		"Fastly": "151.101.0.0/16 2a04:4e42::/32",
	} {
		for _, p := range strings.Fields(list) {
			m[netip.MustParsePrefix(p)] = name
		}
	}
	return m
}()

func operatorOf(a netip.Addr) string {
	for p, name := range operators {
		if p.Contains(a) {
			return name
		}
	}
	return ""
}

// peerInfo beschreibt den Prozess am anderen Ende einer Verbindung innerhalb dieses Rechners.
type peerInfo struct {
	pid      int
	name, db string
}

// liveConn ist eine einzelne beschriebene Verbindung samt Messwerten.
type liveConn struct {
	Conn
	raw rawConn
}

func describeConns(list []rawConn, listening map[uint16]bool, peerOf func(rawConn) (peerInfo, bool)) []liveConn {
	var out []liveConn
	for _, c := range list {
		if !c.Listen {
			out = append(out, liveConn{describeConn(c, listening[c.Local.Port()], peerOf), c})
		}
	}
	return out
}

// mergeConns fasst gleichartige Verbindungen zusammen, Datenbanken zuerst.
func mergeConns(list []liveConn) []Conn {
	out := []Conn{}
	for _, l := range list {
		d := l.Conn
		if i := slices.IndexFunc(out, func(o Conn) bool { return o.Text == d.Text }); i >= 0 {
			out[i].Count++
		} else {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b Conn) int {
		if a.DB != b.DB {
			if a.DB {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Text, b.Text))
	})
	return out
}

// in heißt: Der eigene Port ist ein lauschender, die Gegenstelle hat die Verbindung also aufgebaut.
func describeConn(c rawConn, in bool, peerOf func(rawConn) (peerInfo, bool)) Conn {
	d := Conn{Count: 1, target: target{In: in, Scope: scopeInternet, Addr: c.Remote.String()}}
	port := c.Remote.Port()
	if in {
		port = c.Local.Port()
	}
	peer, local := peerOf(c)
	service := portNames[port]
	what := service
	if db := dbPorts[port]; db != "" {
		service, what, d.DB = db+"?", "Datenbank "+db+" (am Port erkannt)", true
	}
	if !in && peer.db != "" { // Das Gegenüber ist sicher erkannt, gleich auf welchem Port.
		service, what, d.DB = peer.db, "Datenbank "+peer.db, true
	}

	remote := c.Remote.Addr()
	switch {
	case local:
		d.Who, d.Scope = fmt.Sprintf("%s (PID %d)", peer.name, peer.pid), scopeHost
	case remote.IsLoopback() || remote == c.Local.Addr():
		d.Who, d.Scope = scopeHost, scopeHost
	default:
		d.Who, d.IP = operatorOf(remote), remote.String()
		if remote.IsPrivate() || remote.IsLinkLocalUnicast() {
			d.Scope = scopeNetwork
		}
	}
	d.Service = cmp.Or(what, fmt.Sprintf("Port %d", port))
	if in {
		// Der Port der Gegenstelle ist zufällig und sagt nichts.
		d.Addr = remote.String()
		d.Text = fmt.Sprintf("← eingehend auf Port %d", port)
	} else {
		d.Text = "→"
	}
	var parts []string
	for _, s := range []string{what, d.Who, d.Addr} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	d.Text += " " + strings.Join(parts, " · ")

	switch {
	case d.DB && !in:
		d.label = service
	case local:
		d.label = peer.name
	case d.IP != "" && d.Who != "":
		d.label = d.Who
	default:
		d.label = cmp.Or(service, fmt.Sprintf("Port %d", port))
	}
	return d
}

// describeListen liefert je lauschendem Port die Kurzform und die ausführliche Beschreibung.
func describeListen(list []rawConn) (short, long []string) {
	open := map[uint16]bool{}
	for _, c := range list {
		if c.Listen {
			open[c.Local.Port()] = open[c.Local.Port()] || !c.Local.Addr().IsLoopback()
		}
	}
	ports := make([]uint16, 0, len(open))
	for p := range open {
		ports = append(ports, p)
	}
	slices.Sort(ports)
	long = []string{}
	for _, p := range ports {
		text := fmt.Sprintf("%d", p)
		if s := cmp.Or(dbPorts[p], portNames[p]); s != "" {
			text += " " + s
		}
		short = append(short, text)
		if open[p] {
			text += " · auch von anderen Rechnern erreichbar, wenn die Firewall es zulässt"
		} else {
			text += " · nur von diesem Rechner erreichbar"
		}
		long = append(long, "Port "+text)
	}
	return short, long
}

// netSummary ist die Netzwerkspalte der Prozessliste, z. B. "→ PostgreSQL, 14× Anthropic  lauscht 11434 Ollama".
// Ein Fragezeichen heißt: nur am üblichen Port erkannt.
func netSummary(conns []Conn, listen []string) string {
	var out, in []string
	add := func(dst *[]string, want bool) {
		var labels []string
		count := map[string]int{}
		for _, c := range conns {
			if c.In == want {
				if count[c.label] == 0 {
					labels = append(labels, c.label)
				}
				count[c.label] += c.Count
			}
		}
		for _, l := range labels {
			if n := count[l]; n > 1 {
				l = fmt.Sprintf("%d× %s", n, l)
			}
			*dst = append(*dst, l)
		}
	}
	add(&out, false)
	add(&in, true)
	var parts []string
	if out != nil {
		parts = append(parts, "→ "+strings.Join(out, ", "))
	}
	if in != nil {
		parts = append(parts, "← "+strings.Join(in, ", "))
	}
	if listen != nil {
		parts = append(parts, "lauscht "+strings.Join(listen, ", "))
	}
	if parts == nil {
		return "–"
	}
	return strings.Join(parts, "  ")
}

// resolver fragt Namen zu Adressen beim eingestellten DNS-Server ab, aber erst, wenn jemand die Details eines
// Prozesses öffnet. Das ist die einzige Abfrage, mit der der Monitor den Rechner verlässt.
type resolver struct {
	mu    sync.Mutex
	names map[string]string // "" = angefragt, noch ohne Ergebnis oder ohne Namen
}

func (r *resolver) lookup(ip string) string {
	r.mu.Lock()
	name, known := r.names[ip]
	r.mu.Unlock()
	if known {
		return name
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if found, err := net.DefaultResolver.LookupAddr(ctx, ip); err == nil && len(found) > 0 {
		name = printable(strings.TrimSuffix(found[0], "."))
	}
	r.set(ip, name)
	return name
}

func (r *resolver) set(ip, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.names == nil {
		r.names = map[string]string{}
	}
	r.names[ip] = name
}

// cached wartet nicht: Die erste Frage stößt die Abfrage an, spätere liefern das Ergebnis.
func (r *resolver) cached(ip string) string {
	r.mu.Lock()
	name, known := r.names[ip]
	r.mu.Unlock()
	if !known {
		go r.lookup(ip)
	}
	return name
}
