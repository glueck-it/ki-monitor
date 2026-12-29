package main

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Linux gibt CPU-Zeiten in /proc auf allen üblichen Architekturen in 1/100 Sekunde an (USER_HZ).
const tick = 10 * time.Millisecond

const (
	netlinkSockDiag  = 4
	sockDiagByFamily = 20
	inetDiagInfo     = 2
	tcpEstablished   = 1
)

var bootMillis = readBootTime()

func readBootTime() int64 {
	data, _ := os.ReadFile("/proc/stat")
	for line := range strings.Lines(string(data)) {
		if v, ok := strings.CutPrefix(line, "btime "); ok {
			sec, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			return sec * 1000
		}
	}
	return 0
}

func readProcs() ([]rawProc, error) {
	dir, err := os.Open("/proc")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	var procs []rawProc
	for _, n := range names {
		pid, err := strconv.Atoi(n)
		if err != nil {
			continue
		}
		stat, err := os.ReadFile("/proc/" + n + "/stat")
		if err != nil {
			continue // inzwischen beendet
		}
		r, ok := parseStat(string(stat))
		if !ok {
			continue
		}
		r.PID = pid
		statm, _ := os.ReadFile("/proc/" + n + "/statm")
		r.Mem = parseStatm(string(statm)) * uint64(os.Getpagesize())
		procs = append(procs, r)
	}
	return procs, nil
}

// parseStat liest /proc/<pid>/stat. Der Name steht in Klammern und darf selbst Klammern und Leerzeichen enthalten.
func parseStat(s string) (rawProc, bool) {
	open, end := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if open < 0 || end < open {
		return rawProc{}, false
	}
	f := strings.Fields(s[end+1:]) // f[0] ist Feld 3 (Zustand)
	if len(f) < 20 {
		return rawProc{}, false
	}
	num := func(i int) int64 { v, _ := strconv.ParseInt(f[i], 10, 64); return v }
	return rawProc{
		Name: s[open+1 : end], PPID: int(num(1)),
		CPU:   time.Duration(num(11)+num(12)) * tick,
		Start: bootMillis + num(19)*tick.Milliseconds(),
	}, true
}

// parseStatm liefert die privaten Seiten: belegte abzüglich der mit anderen Prozessen geteilten.
func parseStatm(s string) uint64 {
	f := strings.Fields(s)
	if len(f) < 3 {
		return 0
	}
	resident, _ := strconv.ParseUint(f[1], 10, 64)
	shared, _ := strconv.ParseUint(f[2], 10, 64)
	return resident - min(shared, resident)
}

// readCmd liefert die Kommandozeile und die möglichen Namen, den anzuzeigenden zuerst.
func readCmd(r rawProc) (string, []string) {
	dir := "/proc/" + strconv.Itoa(r.PID)
	names := []string{r.Name}
	if exe, err := os.Readlink(dir + "/exe"); err == nil {
		names = append(names, filepath.Base(strings.TrimSuffix(exe, " (deleted)")))
	}
	data, _ := os.ReadFile(dir + "/cmdline")
	args := strings.Split(strings.TrimRight(string(data), "\x00"), "\x00")
	if args[0] != "" {
		names = append(names, filepath.Base(strings.TrimPrefix(args[0], "-")))
	}
	// Node benennt seinen Hauptthread um; dann ist die Programmdatei der bessere Name.
	if strings.HasSuffix(r.Name, "MainThread") && len(names) > 1 {
		names = slices.Delete(names, 0, 1)
	}
	for i, a := range args {
		if strings.ContainsAny(a, " \t") && len(args) > 1 {
			args[i] = `"` + a + `"`
		}
	}
	return strings.Join(args, " "), names
}

func readSystem() (sysInfo, error) {
	stat, err := os.ReadFile("/proc/stat")
	if err != nil {
		return sysInfo{}, err
	}
	meminfo, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return sysInfo{}, err
	}
	var s sysInfo
	line, _, _ := strings.Cut(string(stat), "\n")
	f := strings.Fields(line)
	if len(f) < 9 {
		return sysInfo{}, fmt.Errorf("/proc/stat hat ein unbekanntes Format")
	}
	for i, v := range f[1:9] { // user nice system idle iowait irq softirq steal
		n, _ := strconv.ParseUint(v, 10, 64)
		s.Total += n
		if i != 3 && i != 4 {
			s.Busy += n
		}
	}
	mem := map[string]uint64{}
	for l := range strings.Lines(string(meminfo)) {
		if f := strings.Fields(l); len(f) >= 2 {
			mem[f[0]], _ = strconv.ParseUint(f[1], 10, 64)
		}
	}
	s.MemTotal = mem["MemTotal:"] * 1024
	s.MemUsed = s.MemTotal - mem["MemAvailable:"]*1024
	return s, nil
}

// readConns ordnet TCP-Verbindungen über die Socket-Nummern der offenen Dateien zu. Fremde Prozesse sind ohne
// root nicht lesbar und fehlen im Ergebnis. Container haben eigene Netzwerk-Namensräume, deshalb wird die
// Verbindungstabelle je Namensraum gelesen.
func readConns(procs []rawProc) (netTable, error) {
	out := netTable{map[int][]rawConn{}, map[uint16]bool{}}
	tables := map[string]map[string]rawConn{}
	for _, p := range procs {
		dir := "/proc/" + strconv.Itoa(p.PID)
		fds, err := os.Open(dir + "/fd")
		if err != nil {
			continue
		}
		names, err := fds.Readdirnames(-1)
		fds.Close()
		ns, nsErr := os.Readlink(dir + "/ns/net")
		if err != nil || nsErr != nil {
			continue
		}
		table, ok := tables[ns]
		if !ok {
			table = readTCP(dir + "/net/")
			if own, err := os.Readlink("/proc/self/ns/net"); err == nil && own == ns {
				countBytes(table)
			}
			tables[ns] = table
			for _, c := range table {
				if c.Listen {
					out.listening[c.Local.Port()] = true
				}
			}
		}
		out.byPID[p.PID] = nil
		seen := map[string]bool{} // ein Socket kann mehrfach geöffnet sein
		for _, n := range names {
			target, _ := os.Readlink(dir + "/fd/" + n)
			inode, isSocket := strings.CutPrefix(target, "socket:[")
			inode = strings.TrimSuffix(inode, "]")
			if c, found := table[inode]; isSocket && found && !seen[inode] {
				seen[inode] = true
				out.byPID[p.PID] = append(out.byPID[p.PID], c)
			}
		}
	}
	return out, nil
}

func readTCP(dir string) map[string]rawConn {
	table := map[string]rawConn{}
	for _, name := range []string{"tcp", "tcp6"} {
		f, err := os.Open(dir + name)
		if err != nil {
			continue // z. B. IPv6 abgeschaltet
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if inode, c, ok := parseTCPLine(sc.Text()); ok {
				table[inode] = c
			}
		}
		f.Close()
	}
	return table
}

// countBytes ergänzt die Datenmengen. Der Kernel nennt sie nur für den eigenen Namensraum, nicht für Container.
func countBytes(table map[string]rawConn) {
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, netlinkSockDiag)
	if err != nil {
		return
	}
	defer syscall.Close(fd)
	syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &syscall.Timeval{Sec: 1})
	for _, family := range []byte{syscall.AF_INET, syscall.AF_INET6} {
		// nlmsghdr und inet_diag_req_v2: alle bestehenden Verbindungen mit tcp_info
		req := make([]byte, 16+56)
		ne := binary.NativeEndian
		ne.PutUint32(req, uint32(len(req)))
		ne.PutUint16(req[4:], sockDiagByFamily)
		ne.PutUint16(req[6:], syscall.NLM_F_REQUEST|syscall.NLM_F_DUMP)
		req[16], req[17], req[18] = family, syscall.IPPROTO_TCP, 1<<(inetDiagInfo-1)
		ne.PutUint32(req[20:], 1<<tcpEstablished)
		if syscall.Sendto(fd, req, 0, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}) != nil {
			return
		}
		buf := make([]byte, 1<<16)
		for done := false; !done; {
			n, _, err := syscall.Recvfrom(fd, buf, 0)
			if err != nil {
				return
			}
			msgs, err := syscall.ParseNetlinkMessage(buf[:n])
			if err != nil {
				return
			}
			for _, m := range msgs {
				if m.Header.Type != sockDiagByFamily { // Ende oder Fehler
					done = true
					break
				}
				inode, rx, tx, ok := parseDiag(m.Data)
				if c, found := table[inode]; ok && found {
					c.Counted, c.Rx, c.Tx = true, rx, tx
					table[inode] = c
				}
			}
		}
	}
}

// parseDiag liest inet_diag_msg (72 Byte) und das angehängte tcp_info.
func parseDiag(b []byte) (inode string, rx, tx uint64, ok bool) {
	if len(b) < 72 {
		return "", 0, 0, false
	}
	ne := binary.NativeEndian
	inode = strconv.FormatUint(uint64(ne.Uint32(b[68:])), 10)
	for a := b[72:]; len(a) >= 4; {
		size := int(ne.Uint16(a))
		if size < 4 || size > len(a) {
			break
		}
		if info := a[4:size]; ne.Uint16(a[2:]) == inetDiagInfo && len(info) >= 136 {
			return inode, ne.Uint64(info[128:]), ne.Uint64(info[120:]), true // tcpi_bytes_received, tcpi_bytes_acked
		}
		a = a[min(len(a), (size+3)&^3):]
	}
	return inode, 0, 0, false
}

func parseTCPLine(line string) (string, rawConn, bool) {
	f := strings.Fields(line)
	if len(f) < 10 || (f[3] != "0A" && f[3] != "01") { // nur LISTEN und ESTABLISHED
		return "", rawConn{}, false
	}
	local, ok1 := parseHexAddr(f[1])
	remote, ok2 := parseHexAddr(f[2])
	return f[9], rawConn{Local: local, Remote: remote, Listen: f[3] == "0A"}, ok1 && ok2
}

// parseHexAddr liest "0100007F:1538". Die Adresse steht in 32-Bit-Wörtern mit umgekehrter Bytefolge.
func parseHexAddr(s string) (netip.AddrPort, bool) {
	ipHex, portHex, _ := strings.Cut(s, ":")
	ip, err := hex.DecodeString(ipHex)
	port, err2 := strconv.ParseUint(portHex, 16, 16)
	if err != nil || err2 != nil || len(ip)%4 != 0 {
		return netip.AddrPort{}, false
	}
	for i := 0; i < len(ip); i += 4 {
		slices.Reverse(ip[i : i+4])
	}
	a, ok := netip.AddrFromSlice(ip)
	return netip.AddrPortFrom(a.Unmap(), uint16(port)), ok
}

func elevated() bool { return os.Geteuid() == 0 }

func openBrowser(url string) error {
	return exec.Command("xdg-open", url).Start()
}
