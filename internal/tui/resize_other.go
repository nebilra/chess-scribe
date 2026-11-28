//go:build !unix

package tui

import "os"

// Non-Unix terminals do not deliver a resize signal; the screen is redrawn on
// the next key press instead.
func watchResize(ch chan os.Signal) {}

func stopResize(ch chan os.Signal) {}
