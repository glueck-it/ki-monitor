package main

import (
	"syscall"
	"unsafe"
)

func ioctl(fd int, req uintptr, arg unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(arg)); e != 0 {
		return e
	}
	return nil
}

// openTerminal schaltet auf Einzeltasten um; restore stellt den alten Zustand her.
// Ein Fehler heißt: Ein- oder Ausgabe ist kein Terminal.
func openTerminal() (restore func(), err error) {
	var old, out syscall.Termios
	if err := ioctl(syscall.Stdin, syscall.TCGETS, unsafe.Pointer(&old)); err != nil {
		return nil, err
	}
	if err := ioctl(syscall.Stdout, syscall.TCGETS, unsafe.Pointer(&out)); err != nil {
		return nil, err
	}
	raw := old
	raw.Lflag &^= syscall.ICANON | syscall.ECHO | syscall.ISIG
	raw.Cc[syscall.VMIN], raw.Cc[syscall.VTIME] = 1, 0
	if err := ioctl(syscall.Stdin, syscall.TCSETS, unsafe.Pointer(&raw)); err != nil {
		return nil, err
	}
	return func() { ioctl(syscall.Stdin, syscall.TCSETS, unsafe.Pointer(&old)) }, nil
}

func terminalSize() (width, height int) {
	var ws struct{ Row, Col, X, Y uint16 }
	if ioctl(syscall.Stdout, syscall.TIOCGWINSZ, unsafe.Pointer(&ws)) != nil || ws.Col == 0 {
		return 100, 30
	}
	return int(ws.Col), int(ws.Row)
}
