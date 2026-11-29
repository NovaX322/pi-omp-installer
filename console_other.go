//go:build !windows

package main

import (
	"errors"
	"runtime"
)

func platformArch() string        { return runtime.GOARCH }
func openConsole() (func(), bool) { return nil, false }
func consoleKey() (uint16, error) { return 0, errors.New("no Windows console") }
func resetConsoleInput()          {}
