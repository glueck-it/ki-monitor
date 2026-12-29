package main

import (
	"syscall"
	"unsafe"
)

var (
	procSetConsoleMode             = kernel32.NewProc("SetConsoleMode")
	procGetConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
)

// openTerminal schaltet auf Einzeltasten und Steuerzeichen um; restore stellt den alten Zustand her.
// Ein Fehler heißt: Ein- oder Ausgabe ist kein Terminal.
func openTerminal() (restore func(), err error) {
	var in, out uint32
	if err := syscall.GetConsoleMode(syscall.Stdin, &in); err != nil {
		return nil, err
	}
	if err := syscall.GetConsoleMode(syscall.Stdout, &out); err != nil {
		return nil, err
	}
	const lineEchoProcessed, vtInput, vtOutput = 0x7, 0x200, 0x4
	set := func(h syscall.Handle, mode uint32) error {
		if ok, _, err := procSetConsoleMode.Call(uintptr(h), uintptr(mode)); ok == 0 {
			return err
		}
		return nil
	}
	restore = func() { set(syscall.Stdin, in); set(syscall.Stdout, out) }
	if err := set(syscall.Stdin, in&^lineEchoProcessed|vtInput); err != nil {
		return nil, err
	}
	if err := set(syscall.Stdout, out|vtOutput); err != nil {
		restore()
		return nil, err
	}
	return restore, nil
}

func terminalSize() (width, height int) {
	var info struct {
		SizeX, SizeY, CursorX, CursorY int16
		Attributes                     uint16
		Left, Top, Right, Bottom       int16
		MaxX, MaxY                     int16
	}
	if ok, _, _ := procGetConsoleScreenBufferInfo.Call(uintptr(syscall.Stdout), uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 100, 30
	}
	return int(info.Right-info.Left) + 1, int(info.Bottom-info.Top) + 1
}
