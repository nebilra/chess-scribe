package tui

import (
	"io"
	"os"

	"golang.org/x/term"
)

// PixelEnabled reports whether the caller should render the graphics board.
func PixelEnabled(noPixel bool) bool {
	return !noPixel && pixelCapable()
}

// Available reports whether both streams are real terminals.
func Available(stdin io.Reader, stdout io.Writer) bool {
	in, ok := stdin.(*os.File)
	if !ok || !term.IsTerminal(int(in.Fd())) {
		return false
	}
	out, ok := stdout.(*os.File)
	if !ok || !term.IsTerminal(int(out.Fd())) {
		return false
	}
	return true
}
