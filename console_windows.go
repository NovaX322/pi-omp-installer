package main

import (
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var kernel32 = syscall.NewLazyDLL("kernel32.dll")
var getConsoleMode = kernel32.NewProc("GetConsoleMode")
var setConsoleMode = kernel32.NewProc("SetConsoleMode")
var readConsoleInput = kernel32.NewProc("ReadConsoleInputW")
var getConsoleOutputCP = kernel32.NewProc("GetConsoleOutputCP")
var setConsoleOutputCP = kernel32.NewProc("SetConsoleOutputCP")
var flushConsoleInput = kernel32.NewProc("FlushConsoleInputBuffer")

func platformArch() string {
	arch := os.Getenv("PROCESSOR_ARCHITEW6432")
	if arch == "" {
		arch = os.Getenv("PROCESSOR_ARCHITECTURE")
	}
	return strings.ToLower(arch)
}

// Enable VT rendering only for an actual console. Return a cleanup for the original mode.
func openConsole() (func(), bool) {
	if _, plain := os.LookupEnv("NO_COLOR"); plain || os.Getenv("TERM") == "dumb" {
		return nil, false
	}
	var inputMode, outputMode uint32
	input, output := os.Stdin.Fd(), os.Stdout.Fd()
	ok, _, _ := getConsoleMode.Call(input, uintptr(unsafe.Pointer(&inputMode)))
	if ok == 0 {
		return nil, false
	}
	ok, _, _ = getConsoleMode.Call(output, uintptr(unsafe.Pointer(&outputMode)))
	if ok == 0 {
		return nil, false
	}
	ok, _, _ = setConsoleMode.Call(output, uintptr(outputMode|0x0005))
	if ok == 0 {
		return nil, false
	}
	cp, _, _ := getConsoleOutputCP.Call()
	setConsoleOutputCP.Call(65001)
	return func() {
		setConsoleOutputCP.Call(cp)
		setConsoleMode.Call(output, uintptr(outputMode))
	}, true
}

// INPUT_RECORD has four bytes before its union, which is sixteen bytes wide.
func consoleKey() (uint16, error) {
	type keyRecord struct {
		kind, padding uint16
		down          uint32
		repeat, key   uint16
		scan, char    uint16
		control       uint32
	}
	for {
		var rec keyRecord
		var count uint32
		ok, _, err := readConsoleInput.Call(os.Stdin.Fd(), uintptr(unsafe.Pointer(&rec)), 1, uintptr(unsafe.Pointer(&count)))
		if ok == 0 {
			return 0, err
		}
		if count == 1 && rec.kind == 1 && rec.down != 0 && rec.key != 0 {
			return rec.key, nil
		}
	}
}

func resetConsoleInput() { flushConsoleInput.Call(os.Stdin.Fd()) }
