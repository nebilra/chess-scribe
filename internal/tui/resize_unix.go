//go:build unix

package tui

import (
	"os"
	"os/signal"
	"syscall"
)

func watchResize(ch chan os.Signal) {
	signal.Notify(ch, syscall.SIGWINCH)
}

func stopResize(ch chan os.Signal) {
	signal.Stop(ch)
}
