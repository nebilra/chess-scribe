package tui

import (
	"bufio"
	"io"
	"time"
)

// KeyCode identifies a non-text key. Text keys carry their rune instead.
type KeyCode int

const (
	KeyRune KeyCode = iota
	KeyEnter
	KeyBackspace
	KeyTab
	KeyEsc
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyPageUp
	KeyPageDown
	KeyHome
	KeyEnd
	KeyCtrlC
	KeyCtrlD
	KeyCtrlU
)

// Key is one decoded key press. Code is KeyRune for printable input.
type Key struct {
	Code KeyCode
	Rune rune
}

// escapeTimeout is how long a lone Escape waits for a follow-up byte. Terminal
// sequences and Alt+key chords start with Escape, so a bare Escape cannot be
// reported until the next byte fails to arrive.
const escapeTimeout = 30 * time.Millisecond

// decodeKeys turns raw terminal bytes into keys. Reading happens on a separate
// goroutine so a lone Escape can time out without a read deadline.
func decodeKeys(r io.Reader, ch chan<- Key) {
	defer close(ch)
	reader := bufio.NewReader(r)
	bytes := make(chan byte, 64)
	go func() {
		defer close(bytes)
		for {
			b, err := reader.ReadByte()
			if err != nil {
				return
			}
			bytes <- b
		}
	}()

	emit := func(k Key) { ch <- k }

	process := func(b byte) {
		switch b {
		case 3:
			emit(Key{Code: KeyCtrlC})
		case 4:
			emit(Key{Code: KeyCtrlD})
		case 21:
			emit(Key{Code: KeyCtrlU})
		case 9:
			emit(Key{Code: KeyTab})
		case 10, 13:
			emit(Key{Code: KeyEnter})
		case 8, 127:
			emit(Key{Code: KeyBackspace})
		default:
			if b >= 32 && b <= 126 {
				emit(Key{Code: KeyRune, Rune: rune(b)})
			}
		}
	}

	for b := range bytes {
		if b != 27 {
			process(b)
			continue
		}

		select {
		case next, ok := <-bytes:
			if !ok {
				emit(Key{Code: KeyEsc})
				return
			}
			if next != '[' && next != 'O' {
				emit(Key{Code: KeyEsc})
				process(next)
				continue
			}
			seq := []byte{next}
			for {
				b, ok := <-bytes
				if !ok {
					return
				}
				seq = append(seq, b)
				if b < 0x40 || b > 0x7e {
					continue
				}
				if seq[0] == 'O' {
					// SS3 sequences (e.g. \x1bOB) carry the final byte directly.
					if len(seq) == 2 {
						if k, ok := sequenceKey(string(seq[1:])); ok {
							emit(k)
						}
					}
				} else if len(seq) > 1 {
					if k, ok := sequenceKey(string(seq[1:])); ok {
						emit(k)
					}
				}
				break
			}
		case <-time.After(escapeTimeout):
			emit(Key{Code: KeyEsc})
		}
	}
}

func sequenceKey(seq string) (Key, bool) {
	switch seq {
	case "A":
		return Key{Code: KeyUp}, true
	case "B":
		return Key{Code: KeyDown}, true
	case "C":
		return Key{Code: KeyRight}, true
	case "D":
		return Key{Code: KeyLeft}, true
	case "H", "1~", "7~":
		return Key{Code: KeyHome}, true
	case "F", "4~", "8~":
		return Key{Code: KeyEnd}, true
	case "5~":
		return Key{Code: KeyPageUp}, true
	case "6~":
		return Key{Code: KeyPageDown}, true
	}
	return Key{}, false
}
