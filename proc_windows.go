package main

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	ntdll    = syscall.NewLazyDLL("ntdll.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	iphlpapi = syscall.NewLazyDLL("iphlpapi.dll")

	procNtQuerySystemInformation  = ntdll.NewProc("NtQuerySystemInformation")
	procNtQueryInformationProcess = ntdll.NewProc("NtQueryInformationProcess")
	procGetSystemTimes            = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx      = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetExtendedTcpTable       = iphlpapi.NewProc("GetExtendedTcpTable")
	procGetTCPStats               = iphlpapi.NewProc("GetPerTcpConnectionEStats")
	procSetTCPStats               = iphlpapi.NewProc("SetPerTcpConnectionEStats")
	procGetTCP6Stats              = iphlpapi.NewProc("GetPerTcp6ConnectionEStats")
	procSetTCP6Stats              = iphlpapi.NewProc("SetPerTcp6ConnectionEStats")
)

const (
	statusInfoLengthMismatch  = 0xC0000004
	processQueryLimited       = 0x1000
	systemProcessInformation  = 5
	processCommandLineInfo    = 60
	tcpTableOwnerPIDAll       = 5
	errorInsufficientBuffer   = 122
	tcpStateListen            = 2
	tcpStateEstablished       = 5
	tcpStatsData              = 1
	tokenElevation            = 20
	windowsToUnixEpoch100nsec = 116444736000000000
)

type unicodeString struct {
	Length, MaximumLength uint16
	Buffer                *uint16
}

// Anfang von SYSTEM_PROCESS_INFORMATION; die Felder dahinter werden nicht gebraucht.
type systemProcess struct {
	NextEntryOffset       uint32
	NumberOfThreads       uint32
	WorkingSetPrivateSize int64
	HardFaultCount        uint32
	ThreadsHighWatermark  uint32
	CycleTime             uint64
	CreateTime            int64
	UserTime              int64
	KernelTime            int64
	ImageName             unicodeString
	BasePriority          int32
	UniqueProcessID       uintptr
	InheritedFromPID      uintptr
}

// readProcs liest alle Prozesse mit einem einzigen Aufruf, auch fremde und ohne Adminrechte.
func readProcs() ([]rawProc, error) {
	// uint64 statt byte, damit der Puffer für die Struktur ausgerichtet ist.
	buf := make([]uint64, 1<<17)
	for {
		var need uint32
		st, _, _ := procNtQuerySystemInformation.Call(systemProcessInformation,
			uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*8), uintptr(unsafe.Pointer(&need)))
		if st == statusInfoLengthMismatch {
			buf = make([]uint64, max(len(buf)*2, int(need)/8+1<<13))
			continue
		}
		if st != 0 {
			return nil, fmt.Errorf("Prozessliste nicht lesbar (NTSTATUS %#x)", st)
		}
		break
	}
	var procs []rawProc
	base := unsafe.Pointer(&buf[0])
	for off := uintptr(0); ; {
		p := (*systemProcess)(unsafe.Add(base, off))
		if p.UniqueProcessID != 0 { // 0 ist der Leerlaufprozess
			procs = append(procs, rawProc{
				PID: int(p.UniqueProcessID), PPID: int(p.InheritedFromPID), Name: p.ImageName.String(),
				CPU: time.Duration((p.UserTime + p.KernelTime) * 100), Mem: uint64(p.WorkingSetPrivateSize),
				Start: (p.CreateTime - windowsToUnixEpoch100nsec) / 10000,
			})
		}
		if p.NextEntryOffset == 0 {
			return procs, nil
		}
		off += uintptr(p.NextEntryOffset)
	}
}

func (u unicodeString) String() string {
	if u.Buffer == nil {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice(u.Buffer, u.Length/2))
}

// readCmd liefert die Kommandozeile ("" = ohne Rechte nicht lesbar) und die möglichen Namen.
func readCmd(r rawProc) (string, []string) {
	names := []string{r.Name}
	h, err := syscall.OpenProcess(processQueryLimited, false, uint32(r.PID))
	if err != nil {
		return "", names
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint64, 512)
	for range 2 {
		var need uint32
		st, _, _ := procNtQueryInformationProcess.Call(uintptr(h), processCommandLineInfo,
			uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*8), uintptr(unsafe.Pointer(&need)))
		if st == 0 {
			return strings.TrimSpace((*unicodeString)(unsafe.Pointer(&buf[0])).String()), names
		}
		if st != statusInfoLengthMismatch {
			break
		}
		buf = make([]uint64, need/8+1)
	}
	return "", names
}

func readSystem() (sysInfo, error) {
	var idle, kernel, user uint64 // FILETIME; kernel enthält idle
	if ok, _, err := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); ok == 0 {
		return sysInfo{}, fmt.Errorf("GetSystemTimes: %w", err)
	}
	var mem struct {
		Length, Load         uint32
		TotalPhys, AvailPhys uint64
		_                    [5]uint64
	}
	mem.Length = uint32(unsafe.Sizeof(mem))
	if ok, _, err := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&mem))); ok == 0 {
		return sysInfo{}, fmt.Errorf("GlobalMemoryStatusEx: %w", err)
	}
	return sysInfo{Busy: kernel + user - idle, Total: kernel + user,
		MemUsed: mem.TotalPhys - mem.AvailPhys, MemTotal: mem.TotalPhys}, nil
}

// readConns liefert lauschende und bestehende TCP-Verbindungen je Prozess. Unter Windows sind sie immer lesbar.
func readConns(procs []rawProc) (netTable, error) {
	out := netTable{make(map[int][]rawConn, len(procs)), map[uint16]bool{}}
	for _, p := range procs {
		out.byPID[p.PID] = nil
	}
	add := func(state, pid uint32, local, remote netip.AddrPort, count func(*rawConn)) {
		c := rawConn{Local: local, Remote: remote, Listen: state == tcpStateListen}
		switch state {
		case tcpStateListen:
			out.listening[local.Port()] = true
		case tcpStateEstablished:
			count(&c)
		default:
			return
		}
		out.byPID[int(pid)] = append(out.byPID[int(pid)], c)
	}
	u32 := binary.LittleEndian.Uint32
	// Adresse und Port liegen in Netzwerk-Bytefolge vor.
	addr := func(ip, port []byte) netip.AddrPort {
		a, _ := netip.AddrFromSlice(ip)
		return netip.AddrPortFrom(a.Unmap(), binary.BigEndian.Uint16(port))
	}
	rows, err := tcpTable(syscall.AF_INET, 24)
	if err != nil {
		return netTable{}, err
	}
	for _, r := range rows { // MIB_TCPROW_OWNER_PID
		add(u32(r), u32(r[20:]), addr(r[4:8], r[8:]), addr(r[12:16], r[16:]), func(c *rawConn) {
			countBytes(c, r, procGetTCPStats, procSetTCPStats) // beginnt wie MIB_TCPROW
		})
	}
	rows, err = tcpTable(syscall.AF_INET6, 56)
	if err != nil {
		return netTable{}, err
	}
	for _, r := range rows { // MIB_TCP6ROW_OWNER_PID
		add(u32(r[48:]), u32(r[52:]), addr(r[0:16], r[20:]), addr(r[24:40], r[44:]), func(c *rawConn) {
			row := append(slices.Clone(r[48:52]), r[:48]...) // MIB_TCP6ROW hat den Zustand vorn
			countBytes(c, row, procGetTCP6Stats, procSetTCP6Stats)
		})
	}
	return out, nil
}

// countBytes liest die Datenmenge einer Verbindung. Windows zählt sie erst nach dem Einschalten, und das darf nur
// ein Administrator; sonst bleibt Counted false.
func countBytes(c *rawConn, row []byte, get, set *syscall.LazyProc) {
	var enabled byte
	var data [12]uint64 // TCP_ESTATS_DATA_ROD_v0
	at := uintptr(unsafe.Pointer(&row[0]))
	code, _, _ := get.Call(at, tcpStatsData, uintptr(unsafe.Pointer(&enabled)), 0, 1, 0, 0, 0,
		uintptr(unsafe.Pointer(&data[0])), 0, unsafe.Sizeof(data))
	if code != 0 {
		return
	}
	if enabled == 0 {
		enabled = 1
		code, _, _ = set.Call(at, tcpStatsData, uintptr(unsafe.Pointer(&enabled)), 0, 1, 0)
		c.Counted = code == 0
		return
	}
	c.Counted, c.Tx, c.Rx = true, data[9], data[11] // ThruBytesAcked, ThruBytesReceived
}

func tcpTable(family, rowSize int) ([][]byte, error) {
	size := uint32(1 << 16)
	for {
		buf := make([]byte, size)
		code, _, _ := procGetExtendedTcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)),
			0, uintptr(family), tcpTableOwnerPIDAll, 0)
		if code == errorInsufficientBuffer {
			size += 1 << 14 // Reserve, falls bis zum nächsten Aufruf Verbindungen dazukommen
			continue
		}
		if code != 0 {
			return nil, fmt.Errorf("TCP-Verbindungen nicht lesbar: %w", syscall.Errno(code))
		}
		rows := make([][]byte, binary.LittleEndian.Uint32(buf))
		for i := range rows {
			rows[i] = buf[4+i*rowSize : 4+(i+1)*rowSize]
		}
		return rows, nil
	}
}

// elevated meldet, ob das Programm mit Administratorrechten läuft.
func elevated() bool {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return false
	}
	defer token.Close()
	var on, size uint32
	err = syscall.GetTokenInformation(token, tokenElevation, (*byte)(unsafe.Pointer(&on)), 4, &size)
	return err == nil && on != 0
}

func openBrowser(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
